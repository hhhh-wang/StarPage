package database

import (
	"context"
	"testing"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestSchoolLibraryUsesTeacherIDAndCurrentMembersWithoutCreatingAccounts(t *testing.T) {
	store, connection, body := openDirectoryFixture(t)
	ctx := context.Background()
	document := *body["documents"].(map[string]*editor.Document)["student-work"]
	document.Pages = append([]editor.Page(nil), document.Pages...)
	document.Revision++
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "school-original-text", Type: "text", Width: 100, Height: 40, Visible: true, Props: map[string]any{"text": "原机构作者正文", "fontFamily": "KaiTi"}}}
	body["documents"].(map[string]*editor.Document)["student-work"] = &document
	body["orgFeaturedWorks"] = map[string]*education.OrgFeaturedWork{"org-a:student-work": {OrganizationID: "org-a", WorkID: "student-work", Note: "原推荐说明", Sort: 2, FeaturedBy: "原教师", FeaturedAt: document.UpdatedAt}}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	owner := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a", Role: "owner", TokenID: "teacher-session-access"}
	for _, actor := range []identity.Actor{owner, teacher} {
		works, err := store.LoadOrgWorks(ctx, actor)
		if err != nil || len(works) != 1 || works[0].ID != "student-work" {
			t.Fatal("机构目录遗漏有效学生作品或泄露其他租户", works, err)
		}
		state, err := store.LoadOrgWorkState(ctx, actor, "student-work")
		if err != nil || state.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || state.Book == nil {
			t.Fatal("机构预览未读取原稿或作者字体", err)
		}
		if _, err := store.LoadOrgWorkState(ctx, actor, "second-work"); err == nil {
			t.Fatal("机构角色预览其他机构作品")
		}
		featured, err := store.LoadOrgFeaturedWorks(ctx, actor)
		if err != nil || len(featured) != 1 || featured[0].Featured.Note != "原推荐说明" {
			t.Fatal("机构精选未读取原记录和有效归属", featured, err)
		}
	}
	quota, err := store.LoadOrgQuota(ctx, teacher)
	if err != nil || quota.Scope != "teacher" || quota.QuotaPoints != 0 || len(quota.Allocations) != 1 || quota.Allocations[0].UserID != "student" || quota.Allocations[0].Balance != 123 {
		t.Fatal("教师配额范围不符或读取了他人教师账户", quota, err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM point_accounts WHERE user_id='teacher'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("查询教师配额创建了账户", err)
	}
	if _, err := connection.Exec(ctx, `DELETE FROM org_member_classes WHERE member_id='teacher-member'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadOrgWorks(ctx, teacher); err == nil {
		t.Fatal("班级授权变更后旧登记会话仍有效")
	}
	teacher.TokenID = ""
	works, err := store.LoadOrgWorks(ctx, teacher)
	if err != nil || len(works) != 1 {
		t.Fatal("TeacherID 任课关系被空成员班级覆盖", works, err)
	}
	institution, err := store.LoadInstitution(ctx, teacher, "classes.read")
	if err != nil || len(institution.Classes) != 1 || institution.Classes[0].ID != "class-a" {
		t.Fatal("教学读取与作品读取未共用 TeacherID 范围", institution, err)
	}
	members, err := store.ListOrganizationMembers(ctx, teacher, "", "")
	if err != nil || len(members) != 2 {
		t.Fatal("成员读取未遵守当前任课关系", members, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_member_classes SET class_id='class-b' WHERE member_id='student-member'`); err != nil {
		t.Fatal(err)
	}
	if works, err := store.LoadOrgWorks(ctx, teacher); err != nil || len(works) != 0 {
		t.Fatal("学生移出任课班级后仍读取其作品", works, err)
	}
	if featured, err := store.LoadOrgFeaturedWorks(ctx, teacher); err != nil || len(featured) != 0 {
		t.Fatal("学生移班后原精选泄露作品", featured, err)
	}
	if _, err := store.LoadOrgWorkState(ctx, teacher, "student-work"); err == nil {
		t.Fatal("学生移班后仍可预览其原稿")
	}
	quota, err = store.LoadOrgQuota(ctx, teacher)
	if err != nil || len(quota.Allocations) != 0 {
		t.Fatal("教师配额保留已移班学生", quota, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id='student-member'`); err != nil {
		t.Fatal(err)
	}
	if works, err := store.LoadOrgWorks(ctx, owner); err != nil || len(works) != 0 {
		t.Fatal("机构目录包括已停用成员作品", works, err)
	}
}
