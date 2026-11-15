package app

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestDirectoryInMemoryViewsPreserveAccountsAndRestrictDraftBeforeReturning(t *testing.T) {
	s := profileServiceFixture()
	ctx := context.Background()
	s.admins = map[string]*identity.Admin{"operator": {ID: "operator", Role: "operator", Status: "active"}, "auditor": {ID: "auditor", Role: "auditor", Status: "active"}}
	s.works = map[string]*content.Work{"directory-work": {ID: "directory-work", OwnerID: "owner-test", Type: "book", Status: "draft"}}
	s.books = map[string]*content.Book{"directory-work": {WorkID: "directory-work", Story: "private-directory-story"}}
	s.documents = map[string]*editor.Document{"directory-work": {WorkID: "directory-work", Pages: []editor.Page{{ID: "page", Objects: []editor.CanvasObject{{ID: "text", Type: "text", Props: map[string]any{"text": "private-directory-text", "fontFamily": "KaiTi"}}}}}}}
	s.publications = map[string]*editor.Publication{"directory-publication": {ID: "directory-publication", WorkID: "directory-work", AuthorID: "owner-test", Status: "published", Summary: "private-directory-summary", Pages: s.documents["directory-work"].Pages}}
	actor := identity.Actor{AdminID: "operator", Role: "auditor"}
	rows, err := s.AdminUsersContext(ctx, actor, "", "")
	if err != nil || len(rows) != 1 || rows[0].Published != 1 || len(s.accounts) != 0 {
		t.Fatal("目录查询创建了积分账户或把草稿状态误当公开状态", rows, err)
	}
	expires := time.Now().Add(time.Hour)
	s.accounts["owner-test"] = &billing.Account{UserID: "owner-test", Balance: 30, Lots: []billing.PointLot{{ID: "exhausted"}, {ID: "remaining", Remaining: 20, ExpiresAt: &expires}}}
	row, err := s.AdminUserContext(ctx, actor, "owner-test")
	if err != nil || row.Account.ExpiringSoon != 20 || len(row.Account.Lots) != 1 || len(s.accounts["owner-test"].Lots) != 2 || s.accounts["owner-test"].Lots[0].ID != "exhausted" || s.accounts["owner-test"].ExpiringSoon != 0 {
		t.Fatal("目录读取修改了原积分批次或到期摘要", err)
	}
	reader := identity.Actor{AdminID: "auditor", Role: "super_admin"}
	state, err := s.AdminWorkContext(ctx, reader, "directory-work")
	if err != nil || state.Book != nil || state.Document != nil || state.Publication == nil || state.Publication.Summary != "" || len(state.Publication.Pages) != 0 || state.PublicPublicationID != "directory-publication" {
		t.Fatal("返回给无预览权限角色的对象包含正文", state, err)
	}
	s.admins[reader.AdminID].Role = "reviewer"
	state, err = s.AdminWorkContext(ctx, reader, "directory-work")
	if err != nil || state.Book.Story != "private-directory-story" || state.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("原角色声明遮蔽了当前合法预览权限", err)
	}
	state.Document.Pages[0].Objects[0].Props["text"] = "caller mutation"
	if s.documents["directory-work"].Pages[0].Objects[0].Props["text"] != "private-directory-text" {
		t.Fatal("预览返回对象共享原稿")
	}
	s.admins[reader.AdminID].Status = "disabled"
	_, err = s.AdminWorkContext(ctx, reader, "directory-work")
	requireOrgError(t, err, http.StatusForbidden)
}

func TestDirectoryOrganizationPermissionCannotBeReplacedByArbitraryScope(t *testing.T) {
	s := profileServiceFixture()
	s.admins = map[string]*identity.Admin{"admin": {ID: "admin", Role: "super_admin", Status: "active"}}
	_, err := s.AdminOrganizationsContext(context.Background(), identity.Actor{AdminID: "admin"}, "")
	requireOrgError(t, err, http.StatusForbidden)
	if strings.Contains(err.Error(), "super_admin") {
		t.Fatal("权限拒绝暴露私有角色配置")
	}
}
