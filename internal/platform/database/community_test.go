package database

import (
	"context"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func communityFixtureBody(t *testing.T) map[string]any {
	t.Helper()
	body, _ := identityFixtureBody(t)
	now := time.Now().UTC()
	works, documents := map[string]*content.Work{}, map[string]*editor.Document{}
	revisions := map[string][]*editor.Revision{}
	publications := map[string]*editor.Publication{}
	for index, owner := range []string{"owner", "foreign", "owner"} {
		id := []string{"first-work", "second-work", "private-work"}[index]
		created := now.Add(-time.Duration(3-index) * time.Hour)
		work := &content.Work{ID: id, OwnerID: owner, Type: "book", Title: "原星页内容 " + id, Ratio: "4:3", Status: "draft", Tags: []string{"成长", "自然", "自然"}, CreatedAt: created, UpdatedAt: created}
		if owner == "owner" {
			work.SeriesID = "public-series"
		}
		works[id] = work
		document := &editor.Document{SchemaVersion: 1, WorkID: id, Revision: 1, Meta: editor.Meta{Title: work.Title, Author: "原作者", Ratio: "4:3"}, UpdatedAt: created,
			Pages: []editor.Page{{ID: id + "-page", Index: 0, Kind: "page", Ratio: "4:3", BackgroundColor: "#fff", Narration: "校园中观察小树成长",
				Objects: []editor.CanvasObject{{ID: id + "-text", Type: "text", Width: 400, Height: 100, Visible: true, Props: map[string]any{"text": "校园观察 0123456789", "fontFamily": "KaiTi"}}}}}}
		documents[id] = document
		revision := &editor.Revision{ID: id + "-original", WorkID: id, Revision: 1, Document: *document, Label: "原发布文档", CreatedAt: created}
		revisions[id] = []*editor.Revision{revision}
		if index == 2 {
			continue
		}
		publication := &editor.Publication{ID: id + "-publication", WorkID: id, Kind: "book", RevisionID: revision.ID, Revision: 1, Title: work.Title, AuthorID: owner, AuthorName: "原公开作者名",
			Ratio: "4:3", SeriesID: work.SeriesID, Tags: append([]string{}, work.Tags...), Pages: document.Pages, Status: "published", AIGCLabel: "AI 创作", CreatedAt: created, PublishedAt: &created}
		publications[publication.ID] = publication
	}
	private := documents["private-work"]
	publications["private-publication"] = &editor.Publication{ID: "private-publication", WorkID: "private-work", Kind: "book", RevisionID: "private-work-original", Revision: 1,
		Title: "待审私有正文", AuthorID: "owner", AuthorName: "原作者", Ratio: "4:3", Pages: private.Pages, Status: "pending", CreatedAt: now}
	publications["second-work-publication"].Tags = nil
	body["works"], body["documents"], body["revisions"], body["publications"] = works, documents, revisions, publications
	body["series"] = map[string]*content.Series{"public-series": {ID: "public-series", OwnerID: "owner", Title: "只返回公开编排", Status: "published", Tags: []string{}, WorkOrder: []string{"private-work", "first-work", "first-work"}, CreatedAt: now, UpdatedAt: now}}
	body["comments"] = map[string][]*community.Comment{"first-work-publication": {
		{ID: "visible-comment", PublicationID: "first-work-publication", UserID: "foreign", UserName: "可见留言作者", Content: "公开留言正文", Status: "visible", CreatedAt: now},
		{ID: "pending-comment", PublicationID: "first-work-publication", UserID: "owner", UserName: "待审留言作者", Content: "本人待审留言正文", Status: "pending", CreatedAt: now},
	}}
	body["likes"] = map[string]map[string]time.Time{"first-work-publication": {"owner": now}}
	body["favorites"] = map[string]map[string]time.Time{"first-work-publication": {"owner": now}}
	body["reports"] = map[string]*community.Report{"report": {ID: "report", ReporterID: "owner", ReporterName: "原举报人", PublicationID: "first-work-publication", PublicationTitle: "原标题", WorkID: "first-work", Reason: "需要核验", Detail: "原举报说明", Evidence: []string{}, Status: "pending", CreatedAt: now, UpdatedAt: now}}
	body["reviews"] = map[string]*admin.ReviewItem{"legacy-key": {ID: "original-review", PublicationID: "private-publication", WorkID: "private-work", Title: "待审作品", AuthorName: "原公开作者名", Status: "pending", Risk: "low", SubmittedAt: now}}
	body["readingProgress"] = map[string]map[string]*community.ReadingProgress{"owner": {"first-work-publication": {UserID: "owner", PublicationID: "first-work-publication", PageID: "first-work-page", TotalPages: 1, ProgressPercent: 100, UpdatedAt: now}}}
	return body
}

func openCommunityFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	first, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(first.Close)
	if _, _, err := first.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body := communityFixtureBody(t)
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	second, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)
	if _, _, err := second.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return first, second, connection, body
}

func TestCommunityRepositoryCatalogSnapshotOwnerAndPendingIsolation(t *testing.T) {
	_, reader, _, body := openCommunityFixture(t)
	ctx := context.Background()
	for _, order := range []string{"latest", "hot", "views", "recommended"} {
		list, err := reader.LoadPublications(ctx, "", community.PublicationFilter{Sort: order, Page: math.MaxInt, PageSize: 1})
		if err != nil || list.Total != 2 || list.Page != 2 || len(list.Items) != 1 || len(list.Series) != 1 {
			t.Fatal("公开目录排序、分页或系列错误", order, list, err)
		}
		if !reflect.DeepEqual(list.Series[0].WorkOrder, []string{"first-work"}) || list.Series[0].WorkCount != 1 {
			t.Fatal("公开系列暴露了私有作品或重复编排", list.Series[0])
		}
	}
	list, err := reader.LoadPublications(ctx, "", community.PublicationFilter{Query: "校园观察", Topic: "自然"})
	if err != nil || list.Total != 1 || list.Items[0].PageCount != 1 || list.Topics[1].Count != 1 {
		t.Fatal("中文正文检索或标签去重失败", list, err)
	}
	for _, viewer := range []string{"", "foreign", "owner"} {
		detail, err := reader.LoadPublication(ctx, viewer, "first-work-publication")
		if err != nil || detail.Publication.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || detail.Publication.AuthorName != "原公开作者名" {
			t.Fatal("原作者字体、正文或公开作者名未保留", err)
		}
		want := 1
		if viewer == "owner" {
			want = 2
			if !detail.Liked || !detail.Favorited {
				t.Fatal("本人互动未从关系表恢复")
			}
		}
		if len(detail.Comments) != want {
			t.Fatal("待审留言越过账号边界", viewer, detail.Comments)
		}
		if _, err := reader.LoadPublication(ctx, viewer, "private-publication"); err == nil {
			t.Fatal("公共详情暴露了未发布正文", viewer)
		}
	}
	progress, err := reader.LoadReadingProgress(ctx, "owner", "first-work-publication")
	expected := body["readingProgress"].(map[string]map[string]*community.ReadingProgress)["owner"]["first-work-publication"]
	if err != nil || !progress.UpdatedAt.Equal(expected.UpdatedAt) || progress.PageID != expected.PageID {
		t.Fatal("阅读位置或原时间精度丢失", progress, err)
	}
	if _, err := reader.LoadReadingProgress(ctx, "foreign", "first-work-publication"); err == nil {
		t.Fatal("读取了其他用户的阅读位置")
	}
	if reports, err := reader.LoadMyReports(ctx, "foreign", "first-work-publication"); err != nil || len(reports) != 0 {
		t.Fatal("举报内容越过当前用户", reports, err)
	}
	actor := identity.Actor{AdminID: "admin", Role: "finance"}
	if publication, err := reader.LoadAdminPublication(ctx, actor, "private-publication"); err != nil || publication.Status != "pending" {
		t.Fatal("当前 SQL 管理员权限没有覆盖待审预览", err)
	}
	if reviews, err := reader.LoadAdminReviews(ctx, actor, "pending"); err != nil || len(reviews) != 1 || reviews[0].ID != "original-review" {
		t.Fatal("原审核标识未保留", reviews, err)
	}
}

func TestCommunityProjectionStatusUpdatesContentImmutabilityAndRollback(t *testing.T) {
	writer, reader, connection, body := openCommunityFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `UPDATE publications SET title='overwrite' WHERE id='first-work-publication'`); err == nil {
		t.Fatal("SQL 可以改写已提交的发布正文")
	}
	if _, err := connection.Exec(ctx, `UPDATE publication_pages SET objects='[]' WHERE publication_id='first-work-publication'`); err == nil {
		t.Fatal("SQL 可以改写已提交的发布页面")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_community_comment() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated community rollback'; END $$;CREATE TRIGGER fail_community_comment BEFORE INSERT OR UPDATE ON comments FOR EACH ROW EXECUTE FUNCTION fail_community_comment()`); err != nil {
		t.Fatal(err)
	}
	publications := body["publications"].(map[string]*editor.Publication)
	publications["first-work-publication"].LikeCount = 99
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("留言故障没有回滚发布状态和应用快照")
	}
	if detail, err := reader.LoadPublication(ctx, "", "first-work-publication"); err != nil || detail.Publication.LikeCount != 0 {
		t.Fatal("子记录失败仍确认了发布计数", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_community_comment ON comments`); err != nil {
		t.Fatal(err)
	}
	publications["first-work-publication"].Status = "unpublished"
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("下架不能保留原快照提交", err)
	}
	if _, err := reader.LoadPublication(ctx, "owner", "first-work-publication"); err == nil {
		t.Fatal("另一实例继续公开已下架作品")
	}
	if reports, err := reader.LoadMyReports(ctx, "owner", "first-work-publication"); err != nil || len(reports) != 1 {
		t.Fatal("作品下架后不能读取本人原举报", reports, err)
	}
	publications["first-work-publication"].Status = "published"
	publications["first-work-publication"].Pages[0].Objects[0].Props["text"] = "overwrite saved content"
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("兼容快照可以改写原发布文档")
	}
}

func TestCommunityRLSSeparatesPublicPendingCommentsAndPrivateReports(t *testing.T) {
	_, _, connection, _ := openCommunityFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_community"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`;GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`;DROP ROLE `+role); err != nil {
			t.Error("community role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+role); err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []string{"", "foreign", "owner"} {
		if err := setOwnerContext(ctx, tx, viewer, ""); err != nil {
			t.Fatal(err)
		}
		var publications, comments, reports, likes int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM publications),(SELECT count(*) FROM comments),(SELECT count(*) FROM reports),(SELECT count(*) FROM likes)`).Scan(&publications, &comments, &reports, &likes); err != nil {
			t.Fatal(err)
		}
		if viewer == "owner" {
			if publications != 3 || comments != 2 || reports != 1 || likes != 1 {
				t.Fatal("本人数据库读取范围不完整", publications, comments, reports, likes)
			}
		} else if publications != 2 || comments != 1 || reports != 0 || likes != 0 {
			t.Fatal("匿名或其他账号越过私有数据边界", viewer, publications, comments, reports, likes)
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','community',true)`); err != nil {
		t.Fatal(err)
	}
	var reviews int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM publication_reviews`).Scan(&reviews); err != nil || reviews != 1 {
		t.Fatal("管理端只读范围未包含审核", err)
	}
	if result, err := tx.Exec(ctx, `UPDATE publications SET status='removed' WHERE id='first-work-publication'`); err != nil || result.RowsAffected() != 0 {
		t.Fatal("只读范围取得了发布写权限", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','',true),set_config('app.user_id','',true),set_config('app.file_worker','1',true)`); err != nil {
		t.Fatal(err)
	}
	var privateHistory int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM publications WHERE status='pending'`).Scan(&privateHistory); err != nil || privateHistory != 1 {
		t.Fatal("文件清理进程看不到仅在 SQL 中的未公开发布历史", err)
	}
	if result, err := tx.Exec(ctx, `UPDATE publications SET status='removed' WHERE id='private-publication'`); err != nil || result.RowsAffected() != 0 {
		t.Fatal("文件历史只读权限取得了发布写权限", err)
	}
}

func TestCommunityProjectionRejectsConflictingInitialSnapshotAndDowngrade(t *testing.T) {
	writer, _, connection, body := openCommunityFixture(t)
	ctx := context.Background()
	var saved []byte
	if err := connection.QueryRow(ctx, `SELECT snapshot FROM publications WHERE id='first-work-publication'`).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET publication_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	body["publications"].(map[string]*editor.Publication)["first-work-publication"].AuthorName = "new runtime author"
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("首次回填冲突覆盖了已有作者正文")
	}
	var current []byte
	if err := connection.QueryRow(ctx, `SELECT snapshot FROM publications WHERE id='first-work-publication'`).Scan(&current); err != nil || !jsonEqual(saved, current) {
		t.Fatal("失败回填改变了原 SQL 快照", err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000054_publication_community_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级删除了发布正文、审核或阅读历史")
	}
}

func TestCommunityProjectionPreservesUnknownLegacyInteractionTimes(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	writer, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(writer.Close)
	if _, _, err := writer.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body := communityFixtureBody(t)
	for _, name := range []string{"likes", "favorites"} {
		body[name].(map[string]map[string]time.Time)["first-work-publication"]["owner"] = time.Time{}
	}
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("旧互动缺少时间时不能被丢弃或补造时间", err)
	}
	for _, table := range []string{"likes", "favorites"} {
		var created time.Time
		if err := connection.QueryRow(ctx, `SELECT created_at FROM `+table+` WHERE publication_id='first-work-publication' AND user_id='owner'`).Scan(&created); err != nil || !created.IsZero() {
			t.Fatal("未保留已有互动及原未知时间", table, err)
		}
	}
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("原未知时间不能在后续保存中恢复", err)
	}
	detail, err := writer.LoadPublication(ctx, "owner", "first-work-publication")
	if err != nil || !detail.Liked || !detail.Favorited {
		t.Fatal("原未知时间的互动没有进入本人读取", err)
	}
	delete(body["likes"].(map[string]map[string]time.Time)["first-work-publication"], "owner")
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	detail, err = writer.LoadPublication(ctx, "owner", "first-work-publication")
	if err != nil || detail.Liked || !detail.Favorited {
		t.Fatal("不能区分互动已移除与原时间未知", err)
	}
}

func TestCommunityProjectionWorkRemovalKeepsIndependentReportAndReadingHistory(t *testing.T) {
	writer, reader, connection, body := openCommunityFixture(t)
	ctx := context.Background()
	const workID, publicationID = "first-work", "first-work-publication"
	delete(body["works"].(map[string]*content.Work), workID)
	delete(body["documents"].(map[string]*editor.Document), workID)
	delete(body["revisions"].(map[string][]*editor.Revision), workID)
	delete(body["publications"].(map[string]*editor.Publication), publicationID)
	delete(body["comments"].(map[string][]*community.Comment), publicationID)
	for _, name := range []string{"likes", "favorites"} {
		delete(body[name].(map[string]map[string]time.Time), publicationID)
	}
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("作品与发布内容的删除没有在同一事务完成", err)
	}
	var publications, pages, comments, likes, favorites, works, reports, progress int
	if err := connection.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM publications WHERE id=$1),
		(SELECT count(*) FROM publication_pages WHERE publication_id=$1),
		(SELECT count(*) FROM comments WHERE publication_id=$1),
		(SELECT count(*) FROM likes WHERE publication_id=$1),
		(SELECT count(*) FROM favorites WHERE publication_id=$1),
		(SELECT count(*) FROM works WHERE id=$2),
		(SELECT count(*) FROM reports WHERE publication_id=$1),
		(SELECT count(*) FROM publication_reading_progress WHERE publication_id=$1)`, publicationID, workID).Scan(&publications, &pages, &comments, &likes, &favorites, &works, &reports, &progress); err != nil {
		t.Fatal(err)
	}
	if publications != 0 || pages != 0 || comments != 0 || likes != 0 || favorites != 0 || works != 0 || reports != 1 || progress != 1 {
		t.Fatal("删除残留公开内容或丢失独立历史", publications, pages, comments, likes, favorites, works, reports, progress)
	}
	if _, err := reader.LoadPublication(ctx, "", publicationID); err == nil {
		t.Fatal("已删除作品仍可公开读取")
	}
	if items, err := reader.LoadMyReports(ctx, "owner", publicationID); err != nil || len(items) != 1 {
		t.Fatal("已删除作品的本人举报历史不可读取", err)
	}
}

func TestCommunityMigrationEmptyDowngradeAndUpgrade(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	migration, err := os.ReadFile("../../../db/migrations/000054_publication_community_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal("空数据的发布社区迁移无法降级", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal("空数据降级后无法重新升级", err)
	}
}
