package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func postgresHTTPSecret(t *testing.T) string {
	t.Helper()
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value)
}

func postgresHTTPService(t *testing.T) (*cmsHTTPFixture, config.Config, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("STARPAGE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("STARPAGE_TEST_DATABASE_URL not set; PostgreSQL HTTP integration not executed")
	}
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("isolated PostgreSQL HTTP connection unavailable")
	}
	var version string
	if err := connection.QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil || !strings.HasPrefix(version, "16.") {
		t.Fatal("PostgreSQL 16 required for HTTP integration")
	}
	schema := "starpage_test_http_" + postgresHTTPSecret(t)[:16]
	quoted := pgx.Identifier{schema}.Sanitize()
	t.Cleanup(func() {
		defer connection.Close(ctx)
		if !strings.HasPrefix(schema, "starpage_test_http_") {
			t.Error("unsafe HTTP schema cleanup")
			return
		}
		if _, err := connection.Exec(ctx, "DROP SCHEMA IF EXISTS "+quoted+" CASCADE"); err != nil {
			t.Error("isolated HTTP schema cleanup failed")
		}
	})
	runner, err := database.Open(ctx, url, schema)
	if err != nil {
		t.Fatal("isolated HTTP migrations unavailable")
	}
	defer runner.Close(ctx)
	if _, err := runner.ApplyDirectory(ctx, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, "SET search_path TO "+quoted+",public"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Environment: "test", DatabaseURL: url, DatabaseSchema: schema, UploadDir: t.TempDir(), ExternalWorker: true, SessionSecret: postgresHTTPSecret(t), AdminSessionSecret: postgresHTTPSecret(t), OrgSessionSecret: postgresHTTPSecret(t), AdminMFAEncryptionKey: postgresHTTPSecret(t), AdminTwoFactorCode: postgresHTTPSecret(t)[:6]}
	service, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal("isolated HTTP service failed to open", err)
	}
	t.Cleanup(service.Close)
	fixture := &cmsHTTPFixture{service: service, handler: NewRouterWithService(cfg, commitTestLogger(), service)}
	preparePostgresHTTPAdminMFAFixture(t, fixture, cfg, connection)
	return fixture, cfg, connection
}

func TestPostgresHTTPDocumentSaveConflictRollbackAndReplicaRecovery(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	session := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: postgresHTTPSecret(t), Nickname: "HTTP 事务测试作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	work := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/works", session.AccessToken, content.CreateWorkInput{Type: content.WorkTypeBook, Title: "HTTP 事务星页", Ratio: "4:3"}, http.StatusCreated)).Work
	if work.ID == "" {
		t.Fatal("创建响应缺少实际作品标识")
	}
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	path := "/api/v1/works/" + work.ID
	original := cmsHTTPData[editor.Document](t, first.request(t, http.MethodGet, path+"/editor", session.AccessToken, nil, http.StatusOK))
	inputBody, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var input editor.Document
	if err := json.Unmarshal(inputBody, &input); err != nil {
		t.Fatal(err)
	}
	input.Meta.Title = "HTTP 第一实例已保存"
	if len(input.Pages) == 0 {
		t.Fatal("新星页没有真实文档页面")
	}
	input.Pages[0].Objects = append(input.Pages[0].Objects, editor.CanvasObject{ID: "http-author-font", Type: "text", X: 10, Y: 10, Width: 200, Height: 80, Visible: true, Props: map[string]any{"text": "保留作者的字体", "fontFamily": "KaiTi"}})
	result := cmsHTTPData[editor.SaveResult](t, first.request(t, http.MethodPut, path+"/editor", session.AccessToken, input, http.StatusOK))
	if result.Revision != original.Revision+1 {
		t.Fatal("HTTP 保存没有推进真实版本")
	}
	replica.request(t, http.MethodPut, path+"/editor", session.AccessToken, original, http.StatusConflict)
	current := cmsHTTPData[editor.Document](t, replica.request(t, http.MethodGet, path+"/editor", session.AccessToken, nil, http.StatusOK))
	if current.Meta.Title != input.Meta.Title || current.Revision != result.Revision {
		t.Fatal("过期实例的 GET 没有返回已经提交的文档")
	}
	manual := cmsHTTPData[editor.Revision](t, replica.request(t, http.MethodPost, path+"/versions", session.AccessToken, app.CreateVersionInput{Label: "HTTP 手动版本"}, http.StatusCreated))
	if manual.Revision != current.Revision {
		t.Fatal("手动历史没有使用最新已提交版本")
	}
	current.Meta.Title = "HTTP 刷新后继续保存"
	result = cmsHTTPData[editor.SaveResult](t, replica.request(t, http.MethodPut, path+"/editor", session.AccessToken, current, http.StatusOK))
	current = cmsHTTPData[editor.Document](t, first.request(t, http.MethodGet, path+"/editor", session.AccessToken, nil, http.StatusOK))
	if current.Revision != result.Revision || current.Pages[0].Objects[len(current.Pages[0].Objects)-1].Props["fontFamily"] != "KaiTi" {
		t.Fatal("跨实例保存丢失了作者字体或真实版本")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_http_history() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN IF NEW.label='自动保存' THEN RAISE EXCEPTION 'test HTTP history rollback'; END IF; RETURN NEW; END $$;
	CREATE TRIGGER reject_http_history BEFORE INSERT ON editor_revisions FOR EACH ROW EXECUTE FUNCTION reject_http_history()`); err != nil {
		t.Fatal(err)
	}
	current.Meta.Title = "HTTP 必须回滚的候选内容"
	first.request(t, http.MethodPut, path+"/editor", session.AccessToken, current, http.StatusServiceUnavailable)
	actual := cmsHTTPData[editor.Document](t, replica.request(t, http.MethodGet, path+"/editor", session.AccessToken, nil, http.StatusOK))
	if actual.Revision != current.Revision || actual.Meta.Title == current.Meta.Title {
		t.Fatal("失败 HTTP 保存仍推进了文档或作品元信息")
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_http_history ON editor_revisions"); err != nil {
		t.Fatal(err)
	}
	first.request(t, http.MethodPut, path+"/editor", session.AccessToken, current, http.StatusOK)
	var count int
	if err := connection.QueryRow(ctx, "SELECT count(*) FROM editor_revisions WHERE work_id=$1 AND revision=$2", work.ID, manual.Revision).Scan(&count); err != nil || count < 2 {
		t.Fatal("相同文档版本的自动及手动历史没有分别保存", count, err)
	}
	other := cmsHTTPData[app.AuthSession](t, replica.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "1", Password: postgresHTTPSecret(t), Nickname: "另一位 HTTP 测试作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	replica.request(t, http.MethodGet, path+"/editor", other.AccessToken, nil, http.StatusForbidden)
}

func TestPostgresHTTPMaintenanceUsesCurrentReplicaState(t *testing.T) {
	first, cfg, _ := postgresHTTPService(t)
	ctx := context.Background()
	session := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: postgresHTTPSecret(t), Nickname: "维护状态测试作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	var root identity.Actor
	for _, row := range first.service.AdminAccounts() {
		if row.Admin.Role == "super_admin" {
			root = identity.Actor{AdminID: row.Admin.ID, Role: row.Admin.Role}
			break
		}
	}
	setMaintenance := func(enabled bool) {
		release, err := first.service.BeginStateMutation(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		settings := first.service.Settings()
		settings.MaintenanceMode = enabled
		if _, err := first.service.UpdateSettings(root, settings); err != nil {
			t.Fatal(err)
		}
		if err := first.service.Persist(ctx); err != nil {
			t.Fatal(err)
		}
	}
	setMaintenance(true)
	replica.request(t, http.MethodGet, "/api/v1/me", session.AccessToken, nil, http.StatusServiceUnavailable)
	setMaintenance(false)
	replica.request(t, http.MethodGet, "/api/v1/me", session.AccessToken, nil, http.StatusOK)
}

func TestPostgresHTTPCreatorSeriesAndBookVersionContracts(t *testing.T) {
	fixture, _, _ := postgresHTTPService(t)
	session := cmsHTTPData[app.AuthSession](t, fixture.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: postgresHTTPSecret(t), Nickname: "创作接口测试作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	series := cmsHTTPData[content.Series](t, fixture.request(t, http.MethodPost, "/api/v1/series", session.AccessToken, app.CreateSeriesInput{Title: "跨分页系列"}, http.StatusCreated))
	work := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", session.AccessToken, content.CreateWorkInput{Type: content.WorkTypeBook, Title: "第一部星页", SeriesID: series.ID}, http.StatusCreated))
	otherWork := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", session.AccessToken, content.CreateWorkInput{Type: content.WorkTypeBook, Title: "视频作品", Ratio: "16:9", SeriesID: series.ID}, http.StatusCreated))
	seriesPath := "/api/v1/series/" + series.ID
	view := cmsHTTPData[app.SeriesDetail](t, fixture.request(t, http.MethodGet, seriesPath, session.AccessToken, nil, http.StatusOK))
	if len(view.Works) != 2 {
		t.Fatal("完整系列接口受当前作品页分页影响")
	}
	title := "名称与排序统一保存"
	invalid := []string{"unknown-work"}
	fixture.request(t, http.MethodPatch, seriesPath, session.AccessToken, app.SeriesPatch{Title: &title, WorkOrder: &invalid, ExpectedUpdatedAt: &view.Series.UpdatedAt}, http.StatusBadRequest)
	unchanged := cmsHTTPData[app.SeriesDetail](t, fixture.request(t, http.MethodGet, seriesPath, session.AccessToken, nil, http.StatusOK))
	if unchanged.Series.Title != series.Title {
		t.Fatal("无效排序先保存了系列名称")
	}
	order := []string{otherWork.Work.ID, work.Work.ID}
	updated := cmsHTTPData[content.Series](t, fixture.request(t, http.MethodPatch, seriesPath, session.AccessToken, app.SeriesPatch{Title: &title, WorkOrder: &order, ExpectedUpdatedAt: &view.Series.UpdatedAt}, http.StatusOK))
	fixture.request(t, http.MethodPatch, seriesPath, session.AccessToken, app.SeriesPatch{Title: &title, ExpectedUpdatedAt: &view.Series.UpdatedAt}, http.StatusConflict)
	if updated.WorkOrder[0] != otherWork.Work.ID {
		t.Fatal("系列没有保存准确顺序")
	}
	workPath := "/api/v1/works/" + work.Work.ID
	book := cmsHTTPData[content.Book](t, fixture.request(t, http.MethodGet, workPath+"/book", session.AccessToken, nil, http.StatusOK))
	story := "HTTP 原版本故事"
	book = cmsHTTPData[content.Book](t, fixture.request(t, http.MethodPatch, workPath+"/book", session.AccessToken, content.BookPatch{Story: &story, ExpectedUpdatedAt: &book.UpdatedAt}, http.StatusOK))
	character := cmsHTTPData[app.CreatedCharacter](t, fixture.request(t, http.MethodPost, workPath+"/characters", session.AccessToken, content.CreateCharacterInput{Name: "原创角色"}, http.StatusCreated))
	if !character.BookUpdatedAt.After(book.UpdatedAt) {
		t.Fatal("新增角色响应未携带创作版本")
	}
	fixture.request(t, http.MethodPatch, workPath+"/book", session.AccessToken, content.BookPatch{Story: &story, ExpectedUpdatedAt: &book.UpdatedAt}, http.StatusConflict)
	characters := []content.Character{character.Character}
	book = cmsHTTPData[content.Book](t, fixture.request(t, http.MethodPatch, workPath+"/book", session.AccessToken, content.BookPatch{Characters: &characters, ExpectedUpdatedAt: &character.BookUpdatedAt}, http.StatusOK))
	if len(book.Characters) != 1 || book.Characters[0].ID != character.ID {
		t.Fatal("新增角色后更新丢失角色 ID")
	}
}

func TestPostgresHTTPToolRequestReplayAndOriginalQuery(t *testing.T) {
	fixture, _, _ := postgresHTTPService(t)
	session := cmsHTTPData[app.AuthSession](t, fixture.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: postgresHTTPSecret(t), Nickname: "请求去重测试作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	input := map[string]any{"prompt": "测试请求返回原任务", "requestKey": "http-original-generation"}
	original := cmsHTTPData[ai.Job](t, fixture.request(t, http.MethodPost, "/api/v1/tools/chat/runs", session.AccessToken, input, http.StatusAccepted))
	replayed := cmsHTTPData[ai.Job](t, fixture.request(t, http.MethodPost, "/api/v1/tools/chat/runs", session.AccessToken, input, http.StatusAccepted))
	if original.ID == "" || replayed.ID != original.ID || original.RequestKey != "http-original-generation" {
		t.Fatal("工具生成请求没有返回原任务和请求标识")
	}
	jobs := cmsHTTPData[app.JobList](t, fixture.request(t, http.MethodGet, "/api/v1/jobs?requestKey=http-original-generation", session.AccessToken, nil, http.StatusOK))
	if len(jobs.Items) != 1 || jobs.Items[0].ID != original.ID {
		t.Fatal("原请求查询不能定位已保存任务")
	}
	input["prompt"] = "换参数不该重复扣费"
	fixture.request(t, http.MethodPost, "/api/v1/tools/chat/runs", session.AccessToken, input, http.StatusConflict)
}
