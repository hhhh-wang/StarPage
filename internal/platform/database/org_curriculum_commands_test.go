package database

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
)

func TestInstitutionCourseMediaGrantsFollowLaterClassMembership(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", Role: "owner", TokenID: "org-session-access"}
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	asset := media.Asset{
		ID: "later-member-image", OwnerID: "owner", OrganizationID: "org-a",
		Name: "后加入成员私有图片", URL: "https://media.invalid/api/public/v1/assets/later-member-image/content",
		MimeType: "image/png", Size: 12, Kind: media.KindImage, Status: "ready", CreatedAt: createdAt,
	}
	metadata, err := json.Marshal(asset)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO assets(id,owner_id,organization_id,kind,name,storage_key,mime_type,size_bytes,status,metadata,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11)`, asset.ID, asset.OwnerID, asset.OrganizationID, asset.Kind, asset.Name,
		asset.ID+".png", asset.MimeType, asset.Size, asset.Status, string(metadata), asset.CreatedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO media_access_resources(kind,id,owner_id,organization_id,status,metadata,storage_key)
		VALUES('asset',$1,$2,$3,$4,$5::jsonb,$6)`, asset.ID, asset.OwnerID, asset.OrganizationID, asset.Status, string(metadata), asset.ID+".png"); err != nil {
		t.Fatal(err)
	}
	course, err := store.UpsertInstitutionCourse(ctx, actor, "", education.InstitutionCourseInput{
		Title: "后加入成员媒体课程", Summary: "课程媒体授权回归", Grade: "三年级",
		Category: "阅读", Level: "基础", Status: "published",
		Lessons:    []education.Lesson{{Title: "私有媒体课时", Duration: 10, VideoURL: asset.URL, Content: "课时正文"}},
		RequestKey: "later-member-media-course",
	})
	if err != nil {
		t.Fatal(err)
	}
	class, err := store.CreateInstitutionClass(ctx, actor, education.InstitutionClassInput{
		Name:       "后加入成员课程班",
		TeacherID:  "teacher",
		CourseIDs:  []string{course.ID},
		RequestKey: "later-member-media-class",
	})
	if err != nil {
		t.Fatal(err)
	}
	course, err = store.UpsertInstitutionCourse(ctx, actor, course.ID, education.InstitutionCourseInput{
		Title: course.Title + "（班级建立后保存）", Summary: course.Summary, Grade: course.Grade,
		Category: course.Category, Level: course.Level, Status: course.Status, CoverURL: course.CoverURL,
		ExpectedUpdatedAt: &course.UpdatedAt, Lessons: course.Lessons, RequestKey: "later-save-course-media",
	})
	if err != nil {
		t.Fatal(err)
	}
	limited := orgMemberNonSuperuserStore(t, store, connection)
	teacher := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "teacher"}}
	if _, err := limited.LoadMediaResource(ctx, teacher, media.ResourceAsset, asset.ID); err != nil {
		t.Fatalf("仅通过班级教师关系关联当前课程的教师无法读取私有媒体: %v", err)
	}
	var teacherReferences int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM media_access_references
	 WHERE resource_kind='asset' AND resource_id=$1 AND scope='user'
	   AND subject_id='teacher' AND organization_id='org-a' AND source_type='courses' AND source_id=$2`,
		asset.ID, course.ID).Scan(&teacherReferences); err != nil || teacherReferences != 1 {
		t.Fatalf("班级教师没有唯一课程媒体引用: refs=%d err=%v", teacherReferences, err)
	}
	unassignedStudent := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "student"}}
	if _, err := limited.LoadMediaResource(ctx, unassignedStudent, media.ResourceAsset, asset.ID); err == nil {
		t.Fatal("未加入课程班级的学生读取了课程私有媒体")
	}
	account := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: "foreign"}}
	if _, err := limited.LoadMediaResource(ctx, account, media.ResourceAsset, asset.ID); err == nil {
		t.Fatal("未加入课程班级的账号读取了课程私有媒体")
	}

	members := []identity.OrgMemberInput{
		{
			Role: identity.RoleStudent, Name: "后加入学生", Phone: "18800000047",
			Password: identityFixturePassword(t), ClassIDs: []string{class.ID}, RequestKey: "later-student-media",
		},
		{
			Role: identity.RoleTeacher, Name: "后加入教师", Phone: "18800000048",
			Password: identityFixturePassword(t), ClassIDs: []string{class.ID}, RequestKey: "later-teacher-media",
		},
	}
	created := make([]*identity.MemberProfile, 0, len(members))
	for _, input := range members {
		profile, err := limited.CreateOrgMemberCommand(ctx, actor, input)
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, profile)
		principal := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: profile.User.ID}}
		if _, err := limited.LoadMediaResource(ctx, principal, media.ResourceAsset, asset.ID); err != nil {
			t.Fatalf("后加入课程的%s无法读取既有课程媒体: %v", input.Role, err)
		}
		var references int
		if err := connection.QueryRow(ctx, `SELECT count(*) FROM media_access_references
		 WHERE resource_kind='asset' AND resource_id=$3 AND scope='user'
		   AND subject_id=$1 AND organization_id='org-a' AND source_type='courses' AND source_id=$2`,
			profile.User.ID, course.ID, asset.ID).Scan(&references); err != nil || references != 1 {
			t.Fatalf("后加入课程成员缺少唯一 user 媒体引用: role=%s refs=%d err=%v", input.Role, references, err)
		}
	}

	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_later_member_media() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.scope='user' AND NEW.source_type='courses' AND NEW.source_id='`+course.ID+`' THEN
				RAISE EXCEPTION 'isolated later member media failure';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER reject_later_member_media BEFORE INSERT ON media_access_references
		FOR EACH ROW EXECUTE FUNCTION reject_later_member_media()`); err != nil {
		t.Fatal(err)
	}
	failedInput := identity.OrgMemberInput{
		Role: identity.RoleStudent, Name: "媒体失败学生", Phone: "18800000049",
		Password: identityFixturePassword(t), ClassIDs: []string{class.ID}, RequestKey: "later-member-media-failure",
	}
	beforeFailure := orgMemberCommandRowCounts(t, connection)
	if _, err := limited.CreateOrgMemberCommand(ctx, actor, failedInput); err == nil || !strings.Contains(err.Error(), "isolated later member media failure") {
		t.Fatalf("课程媒体引用失败没有阻止成员命令提交: %v", err)
	}
	var failedUsers int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM users WHERE phone=$1`, failedInput.Phone).Scan(&failedUsers); err != nil || failedUsers != 0 || !reflect.DeepEqual(beforeFailure, orgMemberCommandRowCounts(t, connection)) {
		t.Fatalf("媒体引用失败后成员账号未完整回滚: users=%d err=%v", failedUsers, err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_later_member_media ON media_access_references; DROP FUNCTION reject_later_member_media()`); err != nil {
		t.Fatal(err)
	}

	if _, err := connection.Exec(ctx, `DELETE FROM media_access_references
	 WHERE resource_kind='asset' AND resource_id=$1 AND scope='user' AND subject_id=$2
	   AND source_type='courses' AND source_id=$3`, asset.ID, created[0].User.ID, course.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := limited.SetOrgMemberStatusCommand(ctx, actor, created[0].Member.ID, identity.OrgMemberStatusInput{
		Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: "later-student-media-disable",
	}); err != nil {
		t.Fatal(err)
	}
	disabled := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: created[0].User.ID}}
	if _, err := limited.LoadMediaResource(ctx, disabled, media.ResourceAsset, asset.ID); err == nil {
		t.Fatal("成员停用后仍可读取课程私有媒体")
	}
	if _, err := limited.SetOrgMemberStatusCommand(ctx, actor, created[0].Member.ID, identity.OrgMemberStatusInput{
		Status: identity.StatusActive, ExpectedStatus: identity.StatusDisabled, RequestKey: "later-student-media-enable",
	}); err != nil {
		t.Fatal(err)
	}
	restored := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: created[0].User.ID}}
	if _, err := limited.LoadMediaResource(ctx, restored, media.ResourceAsset, asset.ID); err != nil {
		t.Fatalf("成员恢复后没有重建课程媒体 user 引用: %v", err)
	}

	if _, err := connection.Exec(ctx, `DELETE FROM org_member_classes WHERE organization_id='org-a' AND member_id=$1`, created[0].Member.ID); err != nil {
		t.Fatal(err)
	}
	removed := media.AccessPrincipal{Kind: media.AccessUser, Actor: identity.Actor{UserID: created[0].User.ID}}
	if _, err := limited.LoadMediaResource(ctx, removed, media.ResourceAsset, asset.ID); err == nil {
		t.Fatal("移出课程班级后仍凭旧 user 引用读取私有媒体")
	}
	if _, err := limited.SetOrgMemberStatusCommand(ctx, actor, "teacher-member", identity.OrgMemberStatusInput{
		Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: "teacher-class-media-disable",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := limited.LoadMediaResource(ctx, teacher, media.ResourceAsset, asset.ID); err == nil {
		t.Fatal("班级教师停用后仍可读取课程私有媒体")
	}
}

func TestInstitutionCurriculumCourseDirectTransactionReplayAndLearningHistory(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	input := education.InstitutionCourseInput{
		Title: "校本原创课程", Summary: "原课程说明", Grade: "三年级", Category: "阅读",
		Level: "基础", Status: "draft", Lessons: []education.Lesson{
			{Title: "第一课", Summary: "原第一课", Duration: 12, Content: "第一课正文"},
			{Title: "第二课", Summary: "原第二课", Duration: 18, Content: "第二课正文"},
		},
		RequestKey: "original-course-create",
	}
	created, err := store.UpsertInstitutionCourse(ctx, actor, "", input)
	if err != nil || created.ID == "" || created.SchoolID != "org-a" || len(created.Lessons) != 2 || created.Lessons[0].ID == "" || created.Lessons[1].ID == "" || created.Lessons[0].Sort != 1 || created.Lessons[1].Sort != 2 {
		t.Fatal("课程、真实课时或顺序未在直接事务中创建", created, err)
	}
	before := institutionCommandRows(t, connection)
	replayed, err := store.UpsertInstitutionCourse(ctx, actor, "", input)
	if err != nil || !reflect.DeepEqual(created, replayed) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("课程原请求重复创建、改写回执或补造结果", err)
	}

	updatedInput := input
	updatedInput.Title = "校本课程第二版"
	updatedInput.ExpectedUpdatedAt = &created.UpdatedAt
	updatedInput.Lessons = created.Lessons
	updatedInput.RequestKey = "original-course-update"
	updated, err := store.UpsertInstitutionCourse(ctx, actor, created.ID, updatedInput)
	if err != nil || updated.Title != updatedInput.Title || !reflect.DeepEqual(updated.Lessons, created.Lessons) {
		t.Fatal("课程更新丢失原课时标识或顺序", updated, err)
	}
	before = institutionCommandRows(t, connection)
	original, err := store.UpsertInstitutionCourse(ctx, actor, "", input)
	if err != nil || original.Title != created.Title || !reflect.DeepEqual(original.Lessons, created.Lessons) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("课程创建回执没有冻结首次实际结果", original, err)
	}
	recovered, err := store.LoadInstitutionCurriculumCommandResult(ctx, actor, "original-course-update")
	if err != nil || recovered.Kind != education.InstitutionCourseUpdate || recovered.Course == nil || !reflect.DeepEqual(recovered.Course, updated) {
		t.Fatal("课程恢复接口没有返回强类型冻结结果", recovered, err)
	}

	changed := input
	changed.Title = "同键异输入"
	_, err = store.UpsertInstitutionCourse(ctx, actor, "", changed)
	requireCommandBusinessError(t, err, 409)
	conflict := input
	conflict.RequestKey = "foreign-lesson-course"
	conflict.Lessons = append([]education.Lesson(nil), input.Lessons...)
	conflict.Lessons[0].ID = "private-one"
	_, err = store.UpsertInstitutionCourse(ctx, actor, "", conflict)
	requireCommandBusinessError(t, err, 409)

	current, err := loadCourseSQL(t, connection, "private-course")
	if err != nil {
		t.Fatal(err)
	}
	published := education.InstitutionCourseInput{
		Title: current.Title, Summary: current.Summary, Grade: current.Grade,
		Category: current.Category, Level: current.Level, Status: "draft",
		CoverURL: current.CoverURL, ExpectedUpdatedAt: &current.UpdatedAt,
		Lessons: []education.Lesson{current.Lessons[1]}, RequestKey: "protected-progress-course",
	}
	before = institutionCommandRows(t, connection)
	_, err = store.UpsertInstitutionCourse(ctx, actor, current.ID, published)
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("有学习记录的课时删除留下部分课程或课时写入")
	}
}

func TestInstitutionCurriculumTemplateUseOriginalReceiptAndLegacyRecovery(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	input := education.InstitutionTemplateInput{
		Title: "原创阅读任务", Type: "activity", Grade: "三年级", Subject: "语文",
		Summary: "原模板说明", Content: "模板正文原稿", Tags: []string{"阅读", "课堂"},
		Status: "published", RequestKey: "original-template-create",
	}
	created, err := store.UpsertInstitutionTemplate(ctx, actor, "", input)
	if err != nil || created.OrganizationID != "org-a" || created.UsageCount != 0 || created.CreatedBy == "" {
		t.Fatal("教学内容模板未按当前机构和管理员创建", created, err)
	}
	before := institutionCommandRows(t, connection)
	replayed, err := store.UpsertInstitutionTemplate(ctx, actor, "", input)
	if err != nil || !reflect.DeepEqual(created, replayed) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("模板原请求重复创建或改写结果", err)
	}

	updatedInput := input
	updatedInput.Title = "原创阅读任务第二版"
	updatedInput.ExpectedUpdatedAt = &created.UpdatedAt
	updatedInput.RequestKey = "original-template-update"
	updated, err := store.UpsertInstitutionTemplate(ctx, actor, created.ID, updatedInput)
	if err != nil || updated.UsageCount != 0 || updated.CreatedBy != created.CreatedBy || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatal("模板更新没有保留使用次数、创建者或创建时间", updated, err)
	}
	used, err := store.UseInstitutionTemplate(ctx, actor, updated.ID, "original-template-use")
	if err != nil || used.UsageCount != 1 || !used.UpdatedAt.Equal(updated.UpdatedAt) || used.Title != updated.Title {
		t.Fatal("模板使用没有精确增加次数且保持内容版本时间", used, err)
	}
	before = institutionCommandRows(t, connection)
	if replay, err := store.UseInstitutionTemplate(ctx, actor, updated.ID, "original-template-use"); err != nil || !reflect.DeepEqual(used, replay) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("模板使用原请求重复计数或审计", replay, err)
	}
	if teacherResult, err := store.LoadInstitutionCurriculumCommandResult(ctx, identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access"}, "original-template-use"); err != nil || teacherResult != nil {
		t.Fatal("其他操作者读取了模板原请求", teacherResult, err)
	}

	legacyKey := "legacy-template-use"
	if _, err := connection.Exec(ctx, `INSERT INTO org_operation_requests(organization_id,actor_id,request_key,kind,resource_id,digest,created_at) VALUES('org-a','org-admin',$1,'template.use',$2,$3,$4)`, legacyKey, updated.ID, strings.Repeat("a", 64), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	legacy, err := store.LoadInstitutionCurriculumCommandResult(ctx, actor, legacyKey)
	if err != nil || !legacy.Legacy || legacy.Template == nil || legacy.Template.ID != updated.ID || legacy.Template.UsageCount != 1 {
		t.Fatal("旧模板使用回执没有读取当前授权资源并明确标记 legacy", legacy, err)
	}
}

func TestInstitutionCurriculumTenantAndRecoveryPermission(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	input := education.InstitutionCourseInput{
		Title: "跨租户课程", Status: "draft", Lessons: []education.Lesson{{Title: "第一课", Content: "正文"}},
		RequestKey: "cross-tenant-course",
	}
	_, err := store.UpsertInstitutionCourse(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-b", TokenID: "org-session-access"}, "", input)
	requireCommandBusinessError(t, err, 403)
	_ = connection

	// 当前机构教师可读取已发布模板，但不能读取管理员的课程写回执。
	createInput := education.InstitutionCourseInput{Title: "权限回执课程", Status: "draft", RequestKey: "permission-course-write"}
	created, err := store.UpsertInstitutionCourse(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}, "", createInput)
	if err != nil {
		t.Fatal(err)
	}
	read, err := store.LoadInstitutionCurriculumCommandResult(ctx, identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access"}, createInput.RequestKey)
	if err != nil || read != nil || created == nil {
		t.Fatal("教师读取了管理员课程写回执", read, err)
	}
}

func loadCourseSQL(t *testing.T, connection *pgx.Conn, id string) (*education.Course, error) {
	t.Helper()
	var body []byte
	if err := connection.QueryRow(context.Background(), `SELECT to_jsonb(c)||jsonb_build_object('lessons',COALESCE((
 SELECT jsonb_agg(jsonb_build_object('id',l.id,'title',l.title,'summary',l.summary,'durationMinutes',l.duration_minutes,
 'videoUrl',l.video_url,'content',l.content,'sort',l.business_sort) ORDER BY l.sort_order,l.id) FROM lessons l WHERE l.course_id=c.id
),'[]'::jsonb)) FROM courses c WHERE id=$1`, id).Scan(&body); err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.Course](body, educationCourseRenames)
	if err != nil {
		return nil, err
	}
	return &value, nil
}
