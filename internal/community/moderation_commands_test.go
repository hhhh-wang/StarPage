package community

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
)

func TestModerationCommandNormalizationPreservesTargetOrderAndRejectsMixedScope(t *testing.T) {
	input, err := NormalizeModerationCommand(ModerationCommand{Operation: "batch_report", IDs: []string{" b ", "a", "b"}, Reason: " 核验后处理 ", RequestKey: "original-batch-request"})
	if err != nil || input.Action != "resolve" || input.Reason != "核验后处理" || !reflect.DeepEqual(input.IDs, []string{"b", "a"}) {
		t.Fatal("批量规范化改变了原对象或默认动作", input, err)
	}
	for _, invalid := range []ModerationCommand{
		{Operation: "unknown", WorkID: "work", Reason: "核验"},
		{Operation: "takedown", WorkID: "work", ReportID: "report", Reason: "核验"},
		{Operation: "report", WorkID: "work", ReportID: "report", Action: "resolve", Reason: "核验"},
		{Operation: "report", ReportID: "report", Action: "unexpected", Reason: "核验"},
		{Operation: "batch_restore", IDs: []string{"work"}, PublicationID: "snapshot", Reason: "核验"},
		{Operation: "batch_report", IDs: []string{" "}, Reason: "核验"},
		{Operation: "batch_takedown", IDs: make([]string, 51), Reason: "核验"},
		{Operation: "restore", WorkID: "work", Reason: strings.Repeat("长", 201)},
		{Operation: "restore", WorkID: "work", Reason: "核验", RequestKey: "invalid/key"},
	} {
		if _, err := NormalizeModerationCommand(invalid); err == nil {
			t.Fatal("无效处置参数被接受", invalid.Operation)
		}
	}
}

func TestModerationWorkRestoreUsesReviewedSnapshotAndNeverChangesContent(t *testing.T) {
	now := time.Now().UTC()
	work := content.Work{ID: "work", OwnerID: "owner", Status: content.StatusDraft, UpdatedAt: now.Add(-time.Hour)}
	publications := []editor.Publication{
		{ID: "a", WorkID: "work", AuthorID: "owner", Status: "unpublished", CreatedAt: now.Add(-time.Hour), PublishedAt: &now, Pages: []editor.Page{{ID: "page", Narration: "作者原正文", Objects: []editor.CanvasObject{{ID: "text", Props: map[string]any{"fontFamily": "KaiTi", "text": "原字体与数字0123"}}}}}},
		{ID: "b", WorkID: "work", AuthorID: "owner", Status: "unpublished", CreatedAt: now.Add(-time.Hour), PublishedAt: &now},
		{ID: "never-approved", WorkID: "work", AuthorID: "owner", Status: "unpublished", CreatedAt: now},
	}
	before := append([]editor.Publication{}, publications...)
	result, updates, id, err := PrepareWorkModeration(work, publications, ModerationCommand{Operation: "restore", Reason: "复核后恢复"}, now)
	if err != nil || id != "b" || result.Status != content.StatusPublished || len(updates) != 1 || !reflect.DeepEqual(publications, before) {
		t.Fatal("恢复了未公开快照、选择不稳定或改变原输入", err)
	}
	if _, _, _, err := PrepareWorkModeration(work, publications, ModerationCommand{Operation: "restore", PublicationID: "a", Reason: "复核"}, now); err == nil {
		t.Fatal("旧预览快照替代了准确恢复对象")
	}
	publications = append(publications, editor.Publication{ID: "pending", WorkID: "work", AuthorID: "owner", Status: content.StatusPending})
	if _, _, _, err := PrepareWorkModeration(work, publications, ModerationCommand{Operation: "restore"}, now); err == nil {
		t.Fatal("仍有待审版本时恢复旧公开内容")
	}
}

func TestModerationWorkTakeDownRetiresAllVersionsAndPreservesDraftAndOriginalContent(t *testing.T) {
	now := time.Now().UTC()
	work := content.Work{ID: "work", OwnerID: "owner", Title: "作者标题", Status: content.StatusPending, UpdatedAt: now, PublishedAt: &now}
	publications := []editor.Publication{{ID: "old", WorkID: "work", AuthorID: "owner", Status: content.StatusPublished, PublishedAt: &now, Pages: []editor.Page{{ID: "page", Narration: "原正文"}}}, {ID: "new", WorkID: "work", AuthorID: "owner", Status: content.StatusPending}}
	result, updates, _, err := PrepareWorkModeration(work, publications, ModerationCommand{Operation: "report_takedown", PublicationID: "old", Reason: "举报核实"}, now)
	if err != nil || result.Status != content.StatusRejected || result.PublishedAt != nil || result.Title != work.Title || !result.UpdatedAt.After(work.UpdatedAt) || len(updates) != 2 {
		t.Fatal("举报处置没有完整停止公开和待审版本", err)
	}
	if updates[0].Pages[0].Narration != "原正文" || updates[0].PublishedAt == nil || publications[0].Status != content.StatusPublished {
		t.Fatal("下架改变了原快照正文、既往公开证据或输入")
	}
}

func TestModerationReportStateMachineKeepsOriginalEvidenceAndRequiresCurrentVersion(t *testing.T) {
	now := time.Now().UTC()
	report := Report{ID: "report", PublicationID: "snapshot", Status: ReportPending, Detail: "原证据说明", Evidence: []string{"原证据"}, UpdatedAt: now}
	input := ModerationCommand{Action: "processing", Reason: "受理调查", ExpectedUpdatedAt: &now, PublicationID: "snapshot"}
	processing, err := PrepareReportResolution(report, input, now)
	if err != nil || processing.ResolvedAt != nil || processing.Status != ReportProcessing || processing.Detail != report.Detail || !reflect.DeepEqual(processing.Evidence, report.Evidence) || report.Status != ReportPending {
		t.Fatal("受理改变了原证据或状态时间错误", err)
	}
	if _, err := PrepareReportResolution(*processing, input, now); err == nil {
		t.Fatal("旧条件版本被重复受理")
	}
	input.Action, input.ExpectedUpdatedAt = "reject", nil
	rejected, err := PrepareReportResolution(*processing, input, now)
	if err != nil || rejected.Status != ReportRejected || rejected.ResolvedAt == nil {
		t.Fatal(err)
	}
	if _, err := PrepareReportResolution(*rejected, input, now); err == nil {
		t.Fatal("终态举报再次产生处置")
	}
}
