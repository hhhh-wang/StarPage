package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

type contentHTTPCreateBody struct {
	content.CreateWorkInput
	RequestKey string `json:"requestKey"`
}

func contentHTTPCommitCounts(t *testing.T, connection *pgx.Conn) (int64, int64) {
	t.Helper()
	var revision, commits int64
	if err := connection.QueryRow(context.Background(), `SELECT state_revision,(SELECT count(*) FROM application_state_commits) FROM application_state`).Scan(&revision, &commits); err != nil {
		t.Fatal("HTTP内容提交证据不可读")
	}
	return revision, commits
}

func contentHTTPEvidence(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"application_state", "application_state_commits", "users", "sessions", "works", "books", "book_characters", "book_shots", "editor_documents", "editor_revisions", "content_command_receipts", "media_access_resources", "media_access_references", "asset_references", "generated_file_intents", "audit_logs", "user_activity_events"} {
		var digest string
		if err := connection.QueryRow(context.Background(), `SELECT encode(sha256(convert_to(COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text,'UTF8')),'hex') FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&digest); err != nil {
			t.Fatal("HTTP内容事务证据不可读")
		}
		result[table] = digest
	}
	return result
}

func contentHTTPSeedLegacyArtworkOwner(t *testing.T, connection *pgx.Conn, artworkID, ownerID string) {
	t.Helper()
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_http_") {
		t.Fatal("旧文件意图故障注入仅允许已确认隔离HTTP schema")
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal("旧文件意图故障注入事务不可用")
	}
	defer tx.Rollback(ctx)
	table := pgx.Identifier{schema, "generated_file_intents"}.Sanitize()
	if _, err := tx.Exec(ctx, `ALTER TABLE `+table+` DISABLE TRIGGER generated_file_intents_immutable`); err != nil {
		t.Fatal("无法准备精确文件意图故障注入")
	}
	changed, err := tx.Exec(ctx, `UPDATE `+table+` SET owner_id='' WHERE kind='artwork' AND resource_id=$1 AND owner_id=$2 AND status='committed'`, artworkID, ownerID)
	if err != nil || changed.RowsAffected() != 1 {
		t.Fatal("旧文件意图故障注入目标不准确")
	}
	if _, err := tx.Exec(ctx, `ALTER TABLE `+table+` ENABLE TRIGGER generated_file_intents_immutable`); err != nil {
		t.Fatal("无法恢复文件意图不可变保护")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("旧文件意图故障注入没有提交")
	}
}

func TestPostgresHTTPContentCommandsArtworkOriginalCopyAndPurge(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "2")
	other := editorCommandHTTPAuthor(t, fixture, "3")
	currentName := "HTTP当前关系表作者"
	if _, err := connection.Exec(ctx, `UPDATE users SET nickname=$2 WHERE id=$1`, author.User.ID, currentName); err != nil {
		t.Fatal(err)
	}
	input := contentHTTPCreateBody{CreateWorkInput: content.CreateWorkInput{Type: content.WorkTypeBook, Title: "HTTP真实文件星页", Ratio: "4:3"}, RequestKey: "http-content-created-original"}
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	created := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, input, http.StatusCreated))
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if created.Work.OwnerID != author.User.ID || created.Work.OwnerName != currentName || created.Document == nil || created.Document.Meta.Author != currentName || created.Book == nil || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("HTTP创建没有真实作者/文档，或中间件另存了全站快照")
	}
	coverURL, err := url.Parse(created.Work.CoverURL)
	if err != nil {
		t.Fatal("HTTP真实封面地址不可解析")
	}
	filename := filepath.Base(coverURL.Path)
	artworkID := strings.TrimSuffix(filename, ".svg")
	privatePath := "/api/v1/media/artworks/" + filename
	cover := fixture.request(t, http.MethodGet, privatePath, author.AccessToken, nil, http.StatusOK)
	if !bytes.Contains(cover.Body.Bytes(), []byte(`<svg xmlns="http://www.w3.org/2000/svg"`)) || cover.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("HTTP封面不是实际SVG文件或使用了公开缓存")
	}
	fixture.request(t, http.MethodGet, privatePath, other.AccessToken, nil, http.StatusNotFound)
	fixture.request(t, http.MethodGet, privatePath, "", nil, http.StatusUnauthorized)
	fixture.request(t, http.MethodGet, coverURL.Path, "", nil, http.StatusNotFound)
	var metadata []byte
	var status string
	if err := connection.QueryRow(ctx, `SELECT r.metadata,i.status FROM media_access_resources r JOIN generated_file_intents i ON i.resource_id=r.id AND i.kind=r.kind WHERE r.kind='artwork' AND r.id=$1`, artworkID).Scan(&metadata, &status); err != nil {
		t.Fatal(err)
	}
	var asset media.Asset
	hash := sha256.Sum256(cover.Body.Bytes())
	if err := json.Unmarshal(metadata, &asset); err != nil || asset.OwnerID != author.User.ID || asset.Hash != hex.EncodeToString(hash[:]) || asset.Size != int64(cover.Body.Len()) || status != "committed" {
		t.Fatal("HTTP下载字节与真实事务所有权/hash/文件登记不一致", err)
	}
	originalPath := "/api/v1/content-commands/" + input.RequestKey
	before := contentHTTPEvidence(t, connection)
	response := fixture.request(t, http.MethodGet, originalPath, author.AccessToken, nil, http.StatusOK)
	original := cmsHTTPData[content.CommandResult](t, response)
	if response.Header().Get("Cache-Control") != "private, no-store" || original.WorkID != created.Work.ID || original.Document == nil || original.Book == nil || original.Document.Revision != created.Document.Revision {
		t.Fatal("GET原创建回执未返回受保护的冻结文档")
	}
	foreign := cmsHTTPData[*content.CommandResult](t, fixture.request(t, http.MethodGet, originalPath, other.AccessToken, nil, http.StatusOK))
	if foreign != nil {
		t.Fatal("其他作者读取了本人的原创建回执")
	}
	replay := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, input, http.StatusCreated))
	if !reflect.DeepEqual(replay, created) || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("HTTP原创建请求生成第二份文件、文档、回执或aggregate提交")
	}
	for _, kind := range []string{content.WorkTypeVideo, content.WorkTypeCard, content.WorkTypeAudio} {
		value := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, contentHTTPCreateBody{CreateWorkInput: content.CreateWorkInput{Type: kind}, RequestKey: "http-content-type-" + kind}, http.StatusCreated))
		if value.Work.Type != kind || value.Book != nil || value.Document != nil || kind == content.WorkTypeCard && value.CardSet != nil || kind == content.WorkTypeVideo && (value.Video == nil || value.Video.SubtitleFontSize != 42) {
			t.Fatal("HTTP通用作品类型偏离原创建字段或凭空产生内容", kind)
		}
	}
	workPath := "/api/v1/works/" + created.Work.ID
	contentHTTPSeedLegacyArtworkOwner(t, connection, artworkID, author.User.ID)
	for _, denied := range []struct {
		name, owner string
		marked      bool
	}{{"no_backfill_scope", author.User.ID, false}, {"foreign_metadata_owner", other.User.ID, true}} {
		t.Run(denied.name, func(t *testing.T) {
			before := contentHTTPEvidence(t, connection)
			tx, err := connection.Begin(ctx)
			if err != nil {
				t.Fatal("文件归属保护验证事务不可用")
			}
			defer tx.Rollback(ctx)
			if _, err := tx.Exec(ctx, `SELECT set_config('app.file_worker','1',true),set_config('app.repository_projection','1',true)`); err != nil {
				t.Fatal(err)
			}
			if denied.marked {
				if _, err := tx.Exec(ctx, `SELECT set_config('app.generated_file_owner_backfill','1',true)`); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE generated_file_intents SET owner_id=$2 WHERE kind='artwork' AND resource_id=$1`, artworkID, denied.owner); err == nil || !strings.Contains(err.Error(), "immutable") {
				t.Fatal("无显式scope或与真实元数据不符的owner回填被接受", err)
			}
			if err := tx.Rollback(ctx); err != nil || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
				t.Fatal("被拒绝的文件owner回填留下了变化", err)
			}
		})
	}
	ownAsset := editorCommandHTTPUpload(t, fixture, author)
	var restoredOwner string
	if err := connection.QueryRow(ctx, `SELECT owner_id FROM generated_file_intents WHERE kind='artwork' AND resource_id=$1`, artworkID).Scan(&restoredOwner); err != nil || restoredOwner != author.User.ID {
		t.Fatal("真实旧封面意图未按当前SQL元数据回填归属", err)
	}
	store, err := database.OpenStateStore(ctx, cfg.DatabaseURL, cfg.DatabaseSchema)
	if err != nil {
		t.Fatal("封面归属验证仓储不可用")
	}
	t.Cleanup(store.Close)
	file := media.GeneratedFile{StorageKey: "state/artworks/" + filename, Kind: "artwork", ResourceID: artworkID, URL: created.Work.CoverURL, Hash: asset.Hash, Size: asset.Size}
	before = contentHTTPEvidence(t, connection)
	if _, err := store.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err == nil || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("已确认封面归属被空owner降级", err)
	}
	foreignAsset := editorCommandHTTPUpload(t, fixture, other)
	fixture.request(t, http.MethodGet, "/api/v1/media/assets/"+ownAsset.ID+"/content", author.AccessToken, nil, http.StatusOK)
	fixture.request(t, http.MethodGet, "/api/v1/media/assets/"+ownAsset.ID+"/content", other.AccessToken, nil, http.StatusNotFound)
	before = contentHTTPEvidence(t, connection)
	fixture.request(t, http.MethodPatch, workPath, author.AccessToken, map[string]any{"coverUrl": foreignAsset.URL, "requestKey": "http-content-foreign-cover"}, http.StatusForbidden)
	if !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("HTTP跨作者私有素材拒绝留下作品或引用变化")
	}
	fixture.request(t, http.MethodPatch, workPath, author.AccessToken, map[string]any{"coverUrl": ownAsset.URL, "requestKey": "http-content-own-cover"}, http.StatusOK)
	character := cmsHTTPData[app.CreatedCharacter](t, fixture.request(t, http.MethodPost, workPath+"/characters", author.AccessToken, map[string]any{"name": "HTTP原角色", "requestKey": "http-content-character"}, http.StatusCreated))
	document := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, workPath+"/editor", author.AccessToken, nil, http.StatusOK))
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "http-content-source-text", Type: "text", Width: 300, Height: 100, Visible: true, Props: map[string]any{"text": "HTTP作者字体正文", "fontFamily": "KaiTi", "characterId": character.ID}}}
	fixture.request(t, http.MethodPut, workPath+"/editor", author.AccessToken, document, http.StatusOK)
	fixture.request(t, http.MethodPatch, workPath+"/book", author.AccessToken, map[string]any{"shots": []content.Shot{{ID: "http-content-source-shot", PageID: document.Pages[0].ID}}, "requestKey": "http-content-book-source"}, http.StatusOK)
	copy := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, workPath+"/duplicate", author.AccessToken, map[string]any{"requestKey": "http-content-duplicate-original"}, http.StatusCreated))
	if copy.Work.ID == created.Work.ID || copy.Book.Characters[0].ID == character.ID || copy.Book.Shots[0].PageID != copy.Document.Pages[0].ID || copy.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || copy.Document.Pages[0].Objects[0].Props["characterId"] != copy.Book.Characters[0].ID {
		t.Fatal("HTTP复制没有保存当前SQL来源字体、角色和分镜页映射")
	}
	original = cmsHTTPData[content.CommandResult](t, fixture.request(t, http.MethodGet, originalPath, author.AccessToken, nil, http.StatusOK))
	if original.Document.Revision != 1 || len(original.Book.Characters) != 0 {
		t.Fatal("后续设定和文档编辑覆盖了原创建结果")
	}
	deleted := cmsHTTPData[map[string]bool](t, fixture.request(t, http.MethodDelete, workPath, author.AccessToken, map[string]any{"requestKey": "http-content-delete-original"}, http.StatusOK))
	var isDeleted bool
	if err := connection.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM works WHERE id=$1`, created.Work.ID).Scan(&isDeleted); err != nil || !deleted["deleted"] || !isDeleted {
		t.Fatal("删除标记未对应真实软删除", err)
	}
	purged := cmsHTTPData[map[string]bool](t, fixture.request(t, http.MethodDelete, workPath+"/purge", author.AccessToken, map[string]any{"requestKey": "http-content-purge-original"}, http.StatusOK))
	if !purged["purged"] {
		t.Fatal("HTTP未返回实际purge终态")
	}
	var privateRows, receipts int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM works WHERE id=$1)+(SELECT count(*) FROM books WHERE work_id=$1)+(SELECT count(*) FROM editor_documents WHERE work_id=$1)+(SELECT count(*) FROM editor_revisions WHERE work_id=$1),(SELECT count(*) FROM content_command_receipts WHERE $1=ANY(work_ids))`, created.Work.ID).Scan(&privateRows, &receipts); err != nil || privateRows != 0 || receipts != 1 {
		t.Fatal("HTTPpurge遗留私有正文/原历史或未保留唯一原终态", err)
	}
	if old := cmsHTTPData[*content.CommandResult](t, fixture.request(t, http.MethodGet, originalPath, author.AccessToken, nil, http.StatusOK)); old != nil {
		t.Fatal("HTTPpurge后旧创建回执仍暴露已删除原稿")
	}
	before = contentHTTPEvidence(t, connection)
	terminal := cmsHTTPData[content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/v1/content-commands/http-content-purge-original", author.AccessToken, nil, http.StatusOK))
	fixture.request(t, http.MethodDelete, workPath+"/purge", author.AccessToken, map[string]any{"requestKey": "http-content-purge-original"}, http.StatusOK)
	if !terminal.Purged || terminal.Book != nil || terminal.Document != nil || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("原purge查询/重放暴露正文或产生额外删除提交")
	}
}

// The proxy drops only a committed content transaction's reply, after PostgreSQL commits.
func contentHTTPCommitReplyProxy(t *testing.T, databaseURL string) (string, *atomic.Bool) {
	t.Helper()
	parsed, err := pgx.ParseConfig(databaseURL)
	if err != nil || parsed.Port != 25432 || parsed.Host != "127.0.0.1" && parsed.Host != "localhost" {
		t.Fatal("COMMIT协议测试仅允许现存隔离PostgreSQL25432")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("无法准备随机本机测试协议端口")
	}
	armed := &atomic.Bool{}
	var group sync.WaitGroup
	var mutex sync.Mutex
	connections := map[net.Conn]bool{}
	group.Add(1)
	go func() {
		defer group.Done()
		for {
			downstream, err := listener.Accept()
			if err != nil {
				return
			}
			upstream, err := net.Dial("tcp", net.JoinHostPort(parsed.Host, strconv.Itoa(int(parsed.Port))))
			if err != nil {
				downstream.Close()
				continue
			}
			mutex.Lock()
			connections[downstream], connections[upstream] = true, true
			mutex.Unlock()
			var finish sync.Once
			closePair := func() {
				finish.Do(func() {
					downstream.Close()
					upstream.Close()
					mutex.Lock()
					delete(connections, downstream)
					delete(connections, upstream)
					mutex.Unlock()
				})
			}
			contentWrite := &atomic.Bool{}
			group.Add(2)
			go func() {
				defer group.Done()
				defer closePair()
				startup := make([]byte, 4)
				if _, err := io.ReadFull(downstream, startup); err != nil {
					return
				}
				length := int(binary.BigEndian.Uint32(startup))
				if length < 8 || length > 1<<20 {
					return
				}
				body := make([]byte, length-4)
				if _, err := io.ReadFull(downstream, body); err != nil {
					return
				}
				if _, err := upstream.Write(append(startup, body...)); err != nil {
					return
				}
				for {
					frame, err := contentHTTPProtocolFrame(downstream)
					if err != nil {
						return
					}
					if (frame[0] == 'P' || frame[0] == 'Q') && bytes.Contains(bytes.ToLower(frame[5:]), []byte("insert into content_command_receipts")) {
						contentWrite.Store(true)
					}
					if _, err := upstream.Write(frame); err != nil {
						return
					}
				}
			}()
			go func() {
				defer group.Done()
				defer closePair()
				for {
					frame, err := contentHTTPProtocolFrame(upstream)
					if err != nil {
						return
					}
					if frame[0] == 'C' && bytes.Equal(frame[5:], []byte("COMMIT\x00")) {
						if contentWrite.Load() && armed.CompareAndSwap(true, false) {
							return
						}
						contentWrite.Store(false)
					} else if frame[0] == 'C' && bytes.Equal(frame[5:], []byte("ROLLBACK\x00")) {
						contentWrite.Store(false)
					}
					if _, err := downstream.Write(frame); err != nil {
						return
					}
				}
			}()
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		mutex.Lock()
		for connection := range connections {
			connection.Close()
		}
		mutex.Unlock()
		group.Wait()
	})
	credentials := url.User(parsed.User)
	if parsed.Password != "" {
		credentials = url.UserPassword(parsed.User, parsed.Password)
	}
	proxy := url.URL{Scheme: "postgres", User: credentials, Host: listener.Addr().String(), Path: "/" + parsed.Database}
	query := url.Values{"sslmode": {"disable"}}
	proxy.RawQuery = query.Encode()
	return proxy.String(), armed
}

func contentHTTPProtocolFrame(reader io.Reader) ([]byte, error) {
	header := make([]byte, 5)
	if _, err := io.ReadFull(reader, header); err != nil {
		return nil, err
	}
	length := int(binary.BigEndian.Uint32(header[1:]))
	if length < 4 || length > 64<<20 {
		return nil, io.ErrUnexpectedEOF
	}
	body := make([]byte, length-4)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, err
	}
	return append(header, body...), nil
}

func TestPostgresHTTPContentCommandsRollbackAndActualLostCommitReply(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "2")
	created := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, contentHTTPCreateBody{CreateWorkInput: content.CreateWorkInput{Title: "HTTP提交协议原作品"}, RequestKey: "http-content-wire-source"}, http.StatusCreated))
	path := "/api/v1/works/" + created.Work.ID
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_http_content_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated HTTP content receipt failure';END $$;CREATE TRIGGER reject_http_content_receipt BEFORE INSERT ON content_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_http_content_receipt()`); err != nil {
		t.Fatal(err)
	}
	before := contentHTTPEvidence(t, connection)
	failed := fixture.request(t, http.MethodPatch, path, author.AccessToken, map[string]any{"subtitle": "明确失败不得留下候选", "requestKey": "http-content-wire-failed"}, http.StatusServiceUnavailable)
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code == 1504 || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("HTTP明确回滚被当成未知提交或留下部分作品/历史", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_http_content_receipt ON content_command_receipts;DROP FUNCTION reject_http_content_receipt()`); err != nil {
		t.Fatal(err)
	}
	proxyURL, armed := contentHTTPCommitReplyProxy(t, cfg.DatabaseURL)
	proxyConfig := cfg
	proxyConfig.DatabaseURL = proxyURL
	service, err := app.Open(ctx, proxyConfig, commitTestLogger())
	if err != nil {
		t.Fatal("协议故障测试应用无法连接隔离数据库")
	}
	t.Cleanup(service.Close)
	proxyFixture := &cmsHTTPFixture{service: service, handler: NewRouterWithService(proxyConfig, commitTestLogger(), service)}
	input := map[string]any{"subtitle": "实际COMMIT已提交但回复丢失", "requestKey": "http-content-lost-reply-original"}
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	armed.Store(true)
	unknown := proxyFixture.request(t, http.MethodPatch, path, author.AccessToken, input, http.StatusServiceUnavailable)
	if err := json.Unmarshal(unknown.Body.Bytes(), &envelope); err != nil || envelope.Code != 1504 || armed.Load() {
		t.Fatal("HTTP真实COMMIT回复丢失没有返回未确认错误", err)
	}
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("被丢弃回复的内容事务没有真实且只提交一次")
	}
	before = contentHTTPEvidence(t, connection)
	original := cmsHTTPData[content.CommandResult](t, proxyFixture.request(t, http.MethodGet, "/api/v1/content-commands/http-content-lost-reply-original", author.AccessToken, nil, http.StatusOK))
	if original.Work == nil || original.Work.Subtitle != input["subtitle"] || original.Operation != "patch_work" {
		t.Fatal("真实回复丢失后无法只读核对原成功结果")
	}
	replay := cmsHTTPData[content.Work](t, proxyFixture.request(t, http.MethodPatch, path, author.AccessToken, input, http.StatusOK))
	if !reflect.DeepEqual(replay, *original.Work) || !reflect.DeepEqual(before, contentHTTPEvidence(t, connection)) {
		t.Fatal("核对后重放原输入又写入文档、回执或整站快照")
	}
}
