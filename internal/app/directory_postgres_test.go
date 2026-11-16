package app

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresDirectoryReadsCurrentUsersWorksAndNeverFallsBackOnFailure(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	root := identityRepositorySuperActor(t, s)
	replica, err := Open(ctx, cfg, s.logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	// 保留旧缓存，让后台刷新不能提前消除跨实例读取条件。
	release, err := replica.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var work *WorkDetail
	if err := s.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		work, err = s.CreateWorkContext(mutation, identity.Actor{UserID: session.User.ID}, content.CreateWorkInput{Type: "book", Title: "新平台目录作品", Ratio: "4:3"}, "")
		if err != nil {
			return err
		}
		name := "新关系用户名称"
		_, err = s.UpdateProfile(session.User.ID, PatchMeInput{Nickname: &name})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	replica.mu.RLock()
	oldWork, oldName := replica.works[work.Work.ID] == nil, replica.users[session.User.ID].Nickname
	replica.mu.RUnlock()
	if !oldWork || oldName == "新关系用户名称" {
		t.Fatal("夹具没有保留修改前缓存")
	}
	users, err := replica.AdminUsersContext(ctx, root, "新关系用户", "active")
	if err != nil || len(users) != 1 || users[0].WorkCount != 1 {
		t.Fatal("后台目录没有读取当前用户和完整作品计数", users, err)
	}
	works, err := replica.AdminWorksContext(ctx, root, "新关系用户", "all", "book", false)
	if err != nil || len(works) != 1 || works[0].ID != work.Work.ID || works[0].OwnerName != "新关系用户名称" {
		t.Fatal("作品目录依然使用旧作者资料或旧作品", works, err)
	}
	state, err := replica.AdminWorkContext(ctx, root, work.Work.ID)
	if err != nil || state.Document == nil || len(state.Document.Pages) == 0 {
		t.Fatal("后台详情不能读取已提交结构化文档", err)
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE works RENAME TO directory_works_unavailable`); err != nil {
		t.Fatal(err)
	}
	_, err = replica.AdminWorksContext(ctx, root, "", "", "", false)
	requireOrgError(t, err, http.StatusServiceUnavailable)
	if strings.Contains(err.Error(), "directory_works") || strings.Contains(err.Error(), "SELECT") {
		t.Fatal("目录故障返回 SQL 或内部表名")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE directory_works_unavailable RENAME TO works`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='auditor' WHERE id=$1`, root.AdminID); err != nil {
		t.Fatal(err)
	}
	state, err = replica.AdminWorkContext(ctx, identity.Actor{AdminID: root.AdminID, Role: "super_admin"}, work.Work.ID)
	if err != nil || state.Document != nil || state.Book != nil {
		t.Fatal("旧超级角色仍读取当前无预览权限的草稿", err)
	}
}
