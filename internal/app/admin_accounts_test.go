package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func adminTestSecret(t *testing.T) string {
	t.Helper()
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value)
}
func adminAccountsFixture(t *testing.T) (*Service, identity.Actor) {
	t.Helper()
	s := newService(config.Config{AdminSessionSecret: adminTestSecret(t), UploadDir: t.TempDir()}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(s.Close)
	s.admins["super-test"] = &identity.Admin{ID: "super-test", Username: "super-test", DisplayName: "测试超管", Role: "super_admin", Status: identity.StatusActive, AllowDataScope: "all"}
	return s, identity.Actor{AdminID: "super-test", Role: "super_admin", RequestID: "admin-request-test"}
}
func createTestAdmin(t *testing.T, s *Service, actor identity.Actor, username, role string) (*identity.Admin, string) {
	t.Helper()
	password := adminTestSecret(t)
	account, err := s.CreateAdminAccount(actor, AdminAccountInput{Username: username, DisplayName: "测试账号", Role: role, Password: password, Reason: "测试分配"})
	if err != nil {
		t.Fatal("测试账号创建失败", err)
	}
	return account, password
}
func adminStatus(t *testing.T, err error, status int) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Status != status {
		t.Fatalf("预期错误状态 %d，实际 %v", status, err)
	}
}

func TestAdminPatchFailureHasNoPartialChanges(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	target, _ := createTestAdmin(t, s, actor, "reviewer-test", "reviewer")
	before, beforeCredentials, audits := copyValue(*s.admins[target.ID]), s.adminCredentials[target.ID], len(s.audits)
	role, name, status, password := "operator", "", "invalid", "short"
	for _, patch := range []AdminAccountPatch{{Role: &role, DisplayName: &name, Reason: "测试"}, {DisplayName: &role, Status: &status, Reason: "测试"}, {Role: &role, Password: &password, Reason: "测试"}} {
		_, err := s.UpdateAdminAccount(actor, target.ID, patch)
		adminStatus(t, err, http.StatusBadRequest)
		if !reflect.DeepEqual(before, *s.admins[target.ID]) || s.adminCredentials[target.ID] != beforeCredentials || len(s.audits) != audits {
			t.Fatal("失败导致账号、凭据或审计部分修改")
		}
	}
}

func TestAdminAccountAuthorityAndSuperProtection(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	manager, _ := createTestAdmin(t, s, actor, "manager-test", "admin_manager")
	managerActor := identity.Actor{AdminID: manager.ID, Role: "super_admin"}
	newPassword := adminTestSecret(t)
	_, err := s.UpdateAdminAccount(managerActor, actor.AdminID, AdminAccountPatch{Password: &newPassword, Reason: "测试"})
	adminStatus(t, err, http.StatusForbidden)
	_, err = s.CreateAdminAccount(managerActor, AdminAccountInput{Username: "elevated-test", DisplayName: "测试", Role: "super_admin", Password: newPassword, Reason: "测试"})
	adminStatus(t, err, http.StatusForbidden)
	_, err = s.CreateAdminAccount(identity.Actor{AdminID: "missing", Role: "super_admin"}, AdminAccountInput{})
	adminStatus(t, err, http.StatusForbidden)
	role, disabled := "operator", "disabled"
	_, err = s.UpdateAdminAccount(actor, actor.AdminID, AdminAccountPatch{Role: &role, Reason: "测试"})
	adminStatus(t, err, http.StatusForbidden)
	second, _ := createTestAdmin(t, s, actor, "second-super", "super_admin")
	secondActor := identity.Actor{AdminID: second.ID, Role: "super_admin"}
	if _, err = s.UpdateAdminAccount(secondActor, actor.AdminID, AdminAccountPatch{Status: &disabled, Reason: "测试停用"}); err != nil {
		t.Fatal(err)
	}
	// 最后一个启用超管以外的已停用超管可以修改角色，不影响保留数量。
	if _, err = s.UpdateAdminAccount(secondActor, actor.AdminID, AdminAccountPatch{Role: &role, Reason: "测试降级"}); err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateAdminAccount(actor, manager.ID, AdminAccountPatch{Password: &newPassword, Reason: "测试"})
	adminStatus(t, err, http.StatusForbidden)
	if s.activeSuperAdminCountLocked() != 1 {
		t.Fatal("启用超管数量错误")
	}
}

func TestAdminAccountConcurrentVersionRejectsStaleWrite(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	target, _ := createTestAdmin(t, s, actor, "version-test", "reviewer")
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, name := range []string{"名字甲", "名字乙"} {
		group.Add(1)
		go func(name string) {
			defer group.Done()
			_, err := s.UpdateAdminAccount(actor, target.ID, AdminAccountPatch{DisplayName: &name, ExpectedUpdatedAt: &target.UpdatedAt, Reason: "并发测试"})
			results <- err
		}(name)
	}
	group.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else {
			adminStatus(t, err, http.StatusConflict)
		}
	}
	if success != 1 {
		t.Fatal("过期版本覆盖了新修改")
	}
}

func TestAdminSecurityChangesInvalidateAccessAndRefresh(t *testing.T) {
	for _, change := range []string{"password", "status", "role", "twoFactor"} {
		t.Run(change, func(t *testing.T) {
			s, actor := adminAccountsFixture(t)
			target, password := createTestAdmin(t, s, actor, "session-test", "reviewer")
			old, err := s.AdminLogin(AdminLoginInput{Username: target.Username, Password: password})
			if err != nil {
				t.Fatal("测试登录失败")
			}
			patch := AdminAccountPatch{Reason: "安全变更测试"}
			newPassword := adminTestSecret(t)
			disabled, role, enabled := "disabled", "operator", true
			switch change {
			case "password":
				patch.Password = &newPassword
			case "status":
				patch.Status = &disabled
			case "role":
				patch.Role = &role
			case "twoFactor":
				patch.TwoFactor = &enabled
			}
			result, err := s.UpdateAdminAccount(actor, target.ID, patch)
			if err != nil {
				t.Fatal(err)
			}
			audit := s.audits[0]
			if audit.Action != "admin.account.update" || audit.RequestID != actor.RequestID || audit.Before["role"] != "reviewer" || audit.After["sessionsInvalidated"] != true || audit.After["passwordReset"] != (change == "password") {
				t.Fatal("账号审计缺少变更前后值或安全变更信息")
			}
			if change == "status" {
				active := "active"
				if _, err = s.UpdateAdminAccount(actor, target.ID, AdminAccountPatch{Status: &active, Reason: "测试恢复"}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = s.VerifyAdminToken(old.AccessToken); err == nil {
				t.Fatal("旧访问令牌仍然有效")
			}
			if _, err = s.RefreshAdminSession(old.RefreshToken); err == nil {
				t.Fatal("旧刷新令牌仍然有效")
			}
			if result.SessionVersion != 1 {
				t.Fatal("会话版本未递增")
			}
			if change == "password" {
				if _, err = s.AdminLogin(AdminLoginInput{Username: target.Username, Password: password}); err == nil {
					t.Fatal("旧密码仍可登录")
				}
				if _, err = s.AdminLogin(AdminLoginInput{Username: target.Username, Password: newPassword}); err != nil {
					t.Fatal("新密码无法登录")
				}
			}
			auditBytes, _ := json.Marshal(s.audits)
			if strings.Contains(string(auditBytes), newPassword) || strings.Contains(string(auditBytes), s.adminCredentials[target.ID].Hash) {
				t.Fatal("凭据泄露到审计")
			}
		})
	}
}

func TestAdminSessionVersionPersistsAndOldSnapshotsRemainReadable(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	target, password := createTestAdmin(t, s, actor, "persist-test", "reviewer")
	old, err := s.AdminLogin(AdminLoginInput{Username: target.Username, Password: password})
	if err != nil {
		t.Fatal("测试登录失败")
	}
	var snapshot persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, _ int, data []byte) error { return json.Unmarshal(data, &snapshot) }}
	newPassword := adminTestSecret(t)
	if _, err = s.UpdateAdminAccount(actor, target.ID, AdminAccountPatch{Password: &newPassword, Reason: "测试持久化"}); err != nil {
		t.Fatal(err)
	}
	s.MarkDirty()
	if err = s.Persist(context.Background()); err != nil {
		t.Fatal(err)
	}
	restored := newService(s.cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(restored.Close)
	if err = restored.applyPersistedState(snapshot); err != nil {
		t.Fatal(err)
	}
	if restored.admins[target.ID].SessionVersion != 1 {
		t.Fatal("会话版本未进入实际快照")
	}
	if _, err = restored.VerifyAdminToken(old.AccessToken); err == nil {
		t.Fatal("重启后旧会话恢复有效")
	}
	if _, err = restored.AdminLogin(AdminLoginInput{Username: target.Username, Password: newPassword}); err != nil {
		t.Fatal("恢复后新凭据不可用")
	}
	var legacy identity.Admin
	if err = json.Unmarshal([]byte(`{"id":"legacy","role":"reviewer","status":"active"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.SessionVersion != 0 || !legacy.UpdatedAt.Equal(time.Time{}) {
		t.Fatal("旧快照默认版本错误")
	}
}
