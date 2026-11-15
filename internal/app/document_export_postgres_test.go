package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type documentRendererFunc func(context.Context, editor.RenderRequest) (*editor.RenderResult, error)

func (f documentRendererFunc) RenderDocument(ctx context.Context, request editor.RenderRequest) (*editor.RenderResult, error) {
	return f(ctx, request)
}

func lifecycleRenderResult(request editor.RenderRequest) (*editor.RenderResult, error) {
	layout, err := editor.RenderHTML(request)
	if err != nil {
		return nil, err
	}
	result := &editor.RenderResult{PDF: []byte("%PDF-fixture-for-transaction-test")}
	for _, page := range layout.Pages {
		canvas := image.NewRGBA(image.Rect(0, 0, page.Width, page.Height))
		draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		var body bytes.Buffer
		if err := png.Encode(&body, canvas); err != nil {
			return nil, err
		}
		result.Pages = append(result.Pages, editor.RenderPage{ID: page.ID, Width: page.Width, Height: page.Height, PNG: body.Bytes()})
	}
	return result, nil
}

func isolatedExportBook(t *testing.T, s *Service) string {
	t.Helper()
	workID, _ := generationBook(t, s)
	document, err := s.GetDocument(s.works[workID].OwnerID, workID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages = document.Pages[:2]
	for index := range document.Pages {
		document.Pages[index].Background = ""
		document.Pages[index].Objects = []editor.CanvasObject{{ID: document.Pages[index].ID + "-export-text", Type: "text", X: 20, Y: 30, Width: 500, Height: 100, Visible: true, Props: map[string]any{"text": "冻结前正文", "fontFamily": "Microsoft YaHei", "fontSize": 40}}}
	}
	if err := s.runStateStep(context.Background(), func() error { _, err := s.SaveDocument(s.works[workID].OwnerID, workID, *document); return err }); err != nil {
		t.Fatal(err)
	}
	return workID
}

func TestPostgresDocumentExportFreezesSourceReleasesWaitAndCommitsArtifact(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	workID := isolatedExportBook(t, s)
	held, release := controlledRelease()
	entered := make(chan struct{}, 1)
	var captured editor.RenderRequest
	s.documentRenderer = documentRendererFunc(func(ctx context.Context, request editor.RenderRequest) (*editor.RenderResult, error) {
		captured = request
		entered <- struct{}{}
		select {
		case <-held:
			return lifecycleRenderResult(request)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	job, lease := queuedGeneration(t, s, ai.CreateJobInput{WorkID: workID, Capability: ai.CapExport, Parameters: map[string]any{"format": "pdf", "resolution": "1080p"}, RequestKey: "frozen-export-request", RequestID: "original-export-request"})
	original := s.exportSources[job.ID]
	if original.Document.Revision == 0 || original.JobID != job.ID {
		t.Fatal("提交没有冻结导出源")
	}
	run := beginGeneration(t, s, job.ID, lease.WorkerID, release)
	awaitProvider(t, entered)
	document, err := s.GetDocument(job.OwnerID, workID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages[0].Objects[0].Props["text"] = "等待期间的后续编辑"
	saved := make(chan error, 1)
	go func() { _, err := s.SaveDocument(job.OwnerID, workID, *document); saved <- err }()
	select {
	case err := <-saved:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		release()
		<-saved
		t.Fatal("正式渲染等待阻塞了文档保存")
	}
	release()
	result := run.await(t)
	if result.err != nil || result.job == nil || result.job.Status != ai.JobSucceeded {
		t.Fatal("导出没有提交成功", result.err, result.job)
	}
	if captured.Document.Revision != original.Document.Revision || captured.Document.Pages[0].Objects[0].Props["text"] != "冻结前正文" || captured.RequestID != job.RequestID {
		t.Fatal("渲染使用了后续文档或重建原请求")
	}
	if result.job.Output["sourceRevision"] != float64(original.Document.Revision) {
		t.Fatal("导出结果没有标明原版本", result.job.Output["sourceRevision"])
	}
	current, err := s.GetDocument(job.OwnerID, workID)
	if err != nil || current.Pages[0].Objects[0].Props["text"] != "等待期间的后续编辑" {
		t.Fatal("完成导出覆盖了后续编辑", err)
	}
	artifactView := result.job.Output["artifact"].(map[string]any)
	id := artifactView["id"].(string)
	meta, body, err := s.ArtifactContext(ctx, job.OwnerID, id)
	if err != nil || meta.JobID != job.ID || !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatal("已提交产物不能通过仓储下载", err)
	}
	if _, _, err := s.ArtifactContext(ctx, "missing-owner", id); err == nil {
		t.Fatal("其他用户读取了私有导出")
	}
	var records int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM document_export_requests WHERE job_id=$1`, job.ID).Scan(&records); err != nil || records != 1 {
		t.Fatal("冻结文档没有同事务持久化", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE document_export_requests SET title='overwrite' WHERE job_id=$1`, job.ID); err == nil {
		t.Fatal("已提交原文档可改写")
	}
	view, err := s.stateStore.(*database.StateStore).LoadAccountLedger(ctx, job.OwnerID)
	if err != nil || countJobLedger(view.Ledger, job.ID, billing.LedgerSettle) != 1 || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 0 {
		t.Fatal("导出没有单次结算", err)
	}
}

func TestPostgresDocumentExportFailureAndArtifactCommitRollback(t *testing.T) {
	for _, failure := range []string{"render", "commit"} {
		t.Run(failure, func(t *testing.T) {
			s, _, connection := postgresServiceFixture(t)
			ctx := context.Background()
			workID := isolatedExportBook(t, s)
			s.documentRenderer = documentRendererFunc(func(_ context.Context, request editor.RenderRequest) (*editor.RenderResult, error) {
				if failure == "render" {
					return nil, apperr.BadRequest("隔离图片损坏，无法渲染")
				}
				return lifecycleRenderResult(request)
			})
			job, lease := queuedGeneration(t, s, ai.CreateJobInput{WorkID: workID, Capability: ai.CapExport, Parameters: map[string]any{"format": "pdf"}})
			if failure == "commit" {
				if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_export_artifact() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated artifact commit failure'; END $$;CREATE TRIGGER fail_export_artifact BEFORE INSERT ON export_artifacts FOR EACH ROW EXECUTE FUNCTION fail_export_artifact()`); err != nil {
					t.Fatal(err)
				}
			}
			result, err := s.ProcessLeasedJob(ctx, job.ID, lease.WorkerID)
			view, readErr := s.stateStore.(*database.StateStore).LoadAccountLedger(ctx, job.OwnerID)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if failure == "render" {
				if err != nil || result.Status != ai.JobFailed || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 1 {
					t.Fatal("正式渲染失败未结束任务并释放原预扣", err)
				}
			} else {
				if err == nil || countJobLedger(view.Ledger, job.ID, billing.LedgerSettle) != 0 {
					t.Fatal("产物提交失败仍结算积分", err)
				}
				for id, artifact := range s.artifacts {
					if artifact.JobID == job.ID {
						_, _, err := s.ArtifactContext(ctx, job.OwnerID, id)
						var business *apperr.Error
						if !errors.As(err, &business) || business.Status != http.StatusNotFound {
							t.Fatal("未提交产物可以下载", err)
						}
					}
				}
			}
			var records int
			if err := connection.QueryRow(ctx, `SELECT count(*) FROM export_artifacts WHERE job_ref=$1`, job.ID).Scan(&records); err != nil || records != 0 {
				t.Fatal("失败留下已确认产物", err)
			}
		})
	}
}

func TestPostgresDocumentExportCancelDuringRendererDoesNotPublishArtifact(t *testing.T) {
	s, _, _ := postgresServiceFixture(t)
	ctx := context.Background()
	workID := isolatedExportBook(t, s)
	held, release := controlledRelease()
	entered := make(chan struct{}, 1)
	s.documentRenderer = documentRendererFunc(func(ctx context.Context, request editor.RenderRequest) (*editor.RenderResult, error) {
		entered <- struct{}{}
		select {
		case <-held:
			return lifecycleRenderResult(request)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	job, lease := queuedGeneration(t, s, ai.CreateJobInput{WorkID: workID, Capability: ai.CapExport, Parameters: map[string]any{"format": "pdf"}})
	run := beginGeneration(t, s, job.ID, lease.WorkerID, release)
	awaitProvider(t, entered)
	if err := s.runStateStep(ctx, func() error { _, err := s.CancelJob(job.OwnerID, job.ID); return err }); err != nil {
		t.Fatal(err)
	}
	release()
	result := run.await(t)
	if result.err != nil || result.job.Status != ai.JobCanceled {
		t.Fatal("取消后渲染覆盖了任务终态", result.err)
	}
	for _, artifact := range s.artifacts {
		if artifact.JobID == job.ID {
			t.Fatal("取消后仍发布正式产物")
		}
	}
	if !strings.Contains(s.exportSources[job.ID].Document.Pages[0].Objects[0].Props["text"].(string), "冻结前") {
		t.Fatal("取消修改了原文档")
	}
}
