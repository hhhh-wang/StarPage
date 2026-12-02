package database

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
)

func openMediaAccessFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn, map[string]any) {
	return openMediaAccessFixtureWith(t, nil)
}

func openMediaAccessFixtureWith(t *testing.T, mutate func(map[string]any)) (*StateStore, *StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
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
	at := time.Now().UTC()
	assets := map[string]storedMediaAsset{}
	for _, input := range []struct{ id, owner, org, status string }{{"public-image", "owner", "", "ready"}, {"pending-image", "owner", "", "pending"}, {"foreign-image", "foreign", "org-b", "ready"}, {"student-image", "student", "org-a", "ready"}, {"teacher-image", "teacher", "org-a", "ready"}} {
		asset := media.Asset{ID: input.id, OwnerID: input.owner, OrganizationID: input.org, Name: input.id, Kind: media.KindImage, MimeType: "image/png", URL: "https://media.invalid/api/public/v1/assets/" + input.id + "/content", ThumbURL: "https://media.invalid/api/public/v1/assets/" + input.id + "/thumb", Status: input.status, Size: 12, CreatedAt: at}
		assets[input.id] = storedMediaAsset{Asset: asset, StorageKey: input.id + ".png"}
	}
	body["assets"] = assets
	publication := body["publications"].(map[string]*editor.Publication)["first-work-publication"]
	publication.Pages[0].Background = assets["public-image"].URL
	body["artworks"] = map[string]any{"private-art": map[string]any{"id": "private-art", "ownerId": "owner", "url": "https://media.invalid/api/public/v1/artworks/private-art.svg", "mimeType": "image/svg+xml", "size": 12, "createdAt": at}}
	if mutate != nil {
		mutate(body)
	}
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	if _, _, err := reader.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return writer, reader, connection, body
}

func TestMediaAccessRepositorySeparatesOwnersPublicReferencesAndCurrentPlatformPermissions(t *testing.T) {
	_, reader, connection, _ := openMediaAccessFixture(t)
	ctx := context.Background()
	public := media.AccessPrincipal{Kind: media.AccessPublic}
	owner := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "owner"}}
	foreign := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "foreign"}}
	for _, id := range []string{"pending-image", "foreign-image"} {
		if _, err := reader.LoadMediaResource(ctx, public, media.ResourceAsset, id); err == nil {
			t.Fatal("未公开素材允许匿名读取", id)
		}
	}
	if value, err := reader.LoadMediaResource(ctx, public, media.ResourceAsset, "public-image"); err != nil || !value.Public {
		t.Fatal("当前公开快照的图片不可匿名读取", err)
	}
	if _, err := reader.LoadMediaResource(ctx, owner, media.ResourceAsset, "pending-image"); err != nil {
		t.Fatal("原作者不能查看待审核素材", err)
	}
	if _, err := reader.LoadMediaResource(ctx, foreign, media.ResourceAsset, "pending-image"); err == nil {
		t.Fatal("其他作者读取了待审核素材")
	}
	if _, err := reader.LoadMediaResource(ctx, public, media.ResourceArtwork, "private-art"); err == nil {
		t.Fatal("未发布生成图片提前公开")
	}
	if _, err := reader.LoadMediaResource(ctx, owner, media.ResourceArtwork, "private-art"); err != nil {
		t.Fatal("未附作品的原生成图片不可读取", err)
	}
	admin := media.AccessPrincipal{Kind: media.AccessAdmin, Actor: identity.Actor{AdminID: "admin", Role: "finance"}}
	if _, err := reader.LoadMediaResource(ctx, admin, media.ResourceAsset, "pending-image"); err != nil {
		t.Fatal("当前 SQL 预览权限不能查看待审素材", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='auditor' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadMediaResource(ctx, admin, media.ResourceAsset, "pending-image"); err == nil {
		t.Fatal("旧或伪造平台角色继续预览私有素材")
	}
	if _, err := connection.Exec(ctx, `UPDATE publications SET status='unpublished' WHERE id='first-work-publication'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadMediaResource(ctx, public, media.ResourceAsset, "public-image"); err == nil {
		t.Fatal("SQL 中已撤回的快照仍授权公开图片")
	}
}

func TestMediaAccessReferenceFailureRollsBackAndPrivatePublicationCannotGrantItselfAccess(t *testing.T) {
	writer, reader, connection, body := openMediaAccessFixture(t)
	ctx := context.Background()
	original := encodeIdentityFixture(t, body)
	var publication editor.Publication
	source, err := json.Marshal(body["publications"].(map[string]*editor.Publication)["private-publication"])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(source, &publication); err != nil {
		t.Fatal(err)
	}
	publication.ID, publication.Status = "forged-new-publication", "published"
	publication.Pages[0].Background = body["assets"].(map[string]storedMediaAsset)["foreign-image"].URL
	body["publications"].(map[string]*editor.Publication)[publication.ID] = &publication
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil || !strings.Contains(err.Error(), "私有媒体") {
		t.Fatal("作者通过公开自己快照取得了另一作者的私有图片", err)
	}
	if _, err := reader.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, media.ResourceAsset, "foreign-image"); err == nil {
		t.Fatal("失败操作仍公开了另一作者的图片")
	}
	if err := json.Unmarshal(original, &body); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_media_access() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated media reference failure'; END $$;CREATE TRIGGER fail_media_access BEFORE INSERT ON media_access_references FOR EACH ROW EXECUTE FUNCTION fail_media_access()`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil || !strings.Contains(err.Error(), "isolated media reference failure") {
		t.Fatal("媒体权限写入故障没有传播", err)
	}
	if _, err := reader.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "owner"}}, media.ResourceAsset, "pending-image"); err != nil {
		t.Fatal("媒体权限失败回滚丢失原读取范围", err)
	}
}

func TestMediaAccessRLSKeepsPrivateMetadataAndWritesOutOfAnonymousScope(t *testing.T) {
	_, _, connection, _ := openMediaAccessFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_media"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`;GRANT SELECT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`;DROP ROLE `+role); err != nil {
			t.Error("media role cleanup failed")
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
	if err := setOwnerContext(ctx, tx, "", ""); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM media_access_resources`).Scan(&count); err != nil || count != 1 {
		t.Fatal("匿名读取暴露私有媒体元信息", count, err)
	}
	if command, err := tx.Exec(ctx, `UPDATE media_access_resources SET status='ready' WHERE id='pending-image'`); err != nil || command.RowsAffected() != 0 {
		t.Fatal("匿名获得媒体写权限", err)
	}
	if err := setOwnerContext(ctx, tx, "owner", ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM media_access_resources WHERE id='pending-image'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("作者 SQL 范围不包含待审素材", err)
	}
	if command, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE scope='public'`); err != nil || command.RowsAffected() != 0 {
		t.Fatal("只读作者获得公开权限修改权", err)
	}
}

func TestMediaAccessMigrationEmptyDowngradeAndUpgrade(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	var migration string
	body, err := os.ReadFile("../../../db/migrations/000056_media_access.sql")
	if err != nil {
		t.Fatal(err)
	}
	migration = string(body)
	parts := strings.Split(migration, "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
}

func TestMediaAccessTeacherMigrationBackfillsCurrentCourseMembers(t *testing.T) {
	ctx := context.Background()
	_, _, connection, _ := openMediaAccessFixtureWith(t, func(body map[string]any) {
		at := time.Now().UTC()
		body["classes"] = map[string]*education.ClassGroup{"class-a": {
			ID: "class-a", OrganizationID: "org-a", TeacherID: "teacher", Name: "教师课程班", CourseIDs: []string{"teacher-course"}, CreatedAt: at,
		}}
		members := body["orgMembers"].(map[string]*identity.OrgMember)
		members["teacher-member"].ClassIDs = []string{}
		members["student-member"].ClassIDs = []string{"class-a"}
		assets := body["assets"].(map[string]storedMediaAsset)
		body["courses"] = map[string]*education.Course{"teacher-course": {
			ID: "teacher-course", SchoolID: "org-a", Title: "教师课程", Status: "published", CreatedAt: at, UpdatedAt: at,
			Lessons: []education.Lesson{{ID: "teacher-lesson", Title: "教师课时", VideoURL: assets["teacher-image"].URL, Sort: 1}},
		}}
	})
	if _, err := connection.Exec(ctx, `DELETE FROM media_access_references
	 WHERE resource_kind='asset' AND resource_id='teacher-image' AND scope='user'
	   AND source_type='courses' AND source_id='teacher-course'`); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("../../../db/migrations/000079_org_course_teacher_media.sql")
	if err != nil {
		t.Fatal(err)
	}
	up := strings.Split(string(body), "-- +goose Down")[0]
	if _, err := connection.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	for _, userID := range []string{"teacher", "student"} {
		var count int
		if err := connection.QueryRow(ctx, `SELECT count(*) FROM media_access_references
		 WHERE resource_kind='asset' AND resource_id='teacher-image' AND scope='user'
		   AND subject_id=$1 AND organization_id='org-a' AND source_type='courses' AND source_id='teacher-course'`,
			userID).Scan(&count); err != nil || count != 1 {
			t.Fatalf("课程教师迁移没有为当前%s回填唯一媒体引用: count=%d err=%v", userID, count, err)
		}
	}
}

func TestMediaAccessOrganizationUsesCurrentMembershipAndTeacherClasses(t *testing.T) {
	ctx := context.Background()
	_, reader, connection, _ := openMediaAccessFixtureWith(t, func(body map[string]any) {
		at := time.Now().UTC()
		body["classes"] = map[string]*education.ClassGroup{"class-a": {ID: "class-a", OrganizationID: "org-a", TeacherID: "teacher", Name: "已分配班级", CourseIDs: []string{"private-course"}, CreatedAt: at}, "class-b": {ID: "class-b", OrganizationID: "org-a", Name: "未分配班级", CourseIDs: []string{}, CreatedAt: at}}
		members := body["orgMembers"].(map[string]*identity.OrgMember)
		members["teacher-member"].ClassIDs = []string{"class-a"}
		members["student-member"].ClassIDs = []string{"class-a"}
		assets := body["assets"].(map[string]storedMediaAsset)
		body["courses"] = map[string]*education.Course{"private-course": {ID: "private-course", SchoolID: "org-a", Title: "私有校本课程", Status: "published", CreatedAt: at, UpdatedAt: at, Lessons: []education.Lesson{{ID: "private-lesson", Title: "校本课时", VideoURL: assets["teacher-image"].URL, Sort: 1}}}}
	})
	principal := media.AccessPrincipal{Kind: media.AccessOrg, Actor: identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", Role: "finance"}}
	if _, err := reader.LoadMediaResource(ctx, principal, media.ResourceAsset, "student-image"); err != nil {
		t.Fatal("机构管理员无法读取当前成员素材", err)
	}
	if _, err := reader.LoadMediaResource(ctx, principal, media.ResourceAsset, "foreign-image"); err == nil {
		t.Fatal("机构越过租户读取另一机构素材")
	}
	teacher := media.AccessPrincipal{Kind: media.AccessOrg, Actor: identity.Actor{UserID: "teacher", OrganizationID: "org-a", Role: "owner"}}
	if _, err := reader.LoadMediaResource(ctx, teacher, media.ResourceAsset, "student-image"); err != nil {
		t.Fatal("教师不能读取已分配班级成员素材", err)
	}
	student := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "student"}}
	if _, err := reader.LoadMediaResource(ctx, student, media.ResourceAsset, "teacher-image"); err != nil {
		t.Fatal("已分配学生不能读取校本课时引用的私有媒体", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_member_classes SET class_id='class-b' WHERE member_id='student-member'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadMediaResource(ctx, teacher, media.ResourceAsset, "student-image"); err == nil {
		t.Fatal("班级移出后旧教师范围继续读取素材")
	}
	if _, err := reader.LoadMediaResource(ctx, student, media.ResourceAsset, "teacher-image"); err == nil {
		t.Fatal("移出已分配课程后仍可读取私有课时媒体")
	}
	if _, err := connection.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id='student-member'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadMediaResource(ctx, principal, media.ResourceAsset, "student-image"); err == nil {
		t.Fatal("失效成员素材仍进入机构权限范围")
	}
}

func TestMediaAccessRechecksRegisteredSessionAfterRevocation(t *testing.T) {
	_, reader, connection, _ := openMediaAccessFixture(t)
	ctx := context.Background()
	owner := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "owner", TokenID: "user-session-access"}}
	if _, err := reader.LoadMediaResource(ctx, owner, media.ResourceAsset, "pending-image"); err != nil {
		t.Fatal("登记会话不能读取原作者素材", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.LoadMediaResource(ctx, owner, media.ResourceAsset, "pending-image"); err == nil {
		t.Fatal("已撤销登记会话仍能读取私有媒体")
	}
}
