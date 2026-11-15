package database

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestAdminMFACommandsBeginDisableAndRefreshFailuresKeepCurrentFactorAndSession(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	secret, _, _ := enrollAdminMFAFixture(t, store, password, runtime)
	login := adminMFALogin(t, store, password, adminMFACode(t, secret, 0), "atomic-bound-login", runtime)
	actor := identity.Actor{AdminID: "admin", TokenID: login.Access.JTI}
	begin := identity.AdminMFABeginInput{Password: password, RequestKey: "atomic-original-begin"}
	for _, target := range []struct{ table, operation string }{{"admin_mfa_factors", "UPDATE"}, {"admin_mfa_enrollments", "INSERT"}, {"admin_mfa_command_receipts", "INSERT"}, {"audit_logs", "INSERT"}} {
		t.Run("begin_"+target.table, func(t *testing.T) {
			installAdminMFAFailure(t, connection, target.table, target.operation)
			begin.Code = adminMFACode(t, secret, 30*time.Second)
			before := adminMFARows(t, connection)
			_, _, err := store.BeginAdminMFA(ctx, actor, begin, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated MFA rollback") || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
				t.Fatal("开始绑定失败留下动态码消费、临时因子或原回执", err)
			}
		})
	}
	begin.Code = adminMFACode(t, secret, 30*time.Second)
	enrollment, claims, err := store.BeginAdminMFA(ctx, actor, begin, runtime)
	if err != nil {
		t.Fatal(err)
	}
	newSecret := adminMFASecret(t, *enrollment, runtime)
	if _, err := store.ConfirmAdminMFA(ctx, *claims, identity.AdminMFAConfirmInput{Code: adminMFACode(t, newSecret, -30*time.Second), RequestKey: "atomic-original-confirm"}, runtime); err != nil {
		t.Fatal(err)
	}
	current := adminMFALogin(t, store, password, adminMFACode(t, newSecret, 0), "atomic-new-factor-login", runtime)
	actor.TokenID = current.Access.JTI
	disable := identity.AdminMFADisableInput{Password: password, Reason: "隔离原子关闭回归", RequestKey: "atomic-original-disable"}
	for _, target := range []struct{ table, operation string }{{"admin_mfa_factors", "UPDATE"}, {"sessions", "UPDATE"}, {"admin_mfa_command_receipts", "INSERT"}, {"audit_logs", "INSERT"}} {
		t.Run("disable_"+target.table, func(t *testing.T) {
			installAdminMFAFailure(t, connection, target.table, target.operation)
			disable.Code = adminMFACode(t, newSecret, 30*time.Second)
			before := adminMFARows(t, connection)
			_, err := store.DisableAdminMFA(ctx, actor, disable, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated MFA rollback") || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
				t.Fatal("关闭失败留下因子清除、会话撤销或原回执", err)
			}
		})
	}
	for _, target := range []struct{ table, operation string }{{"sessions", "UPDATE"}, {"sessions", "INSERT"}, {"audit_logs", "INSERT"}, {"application_state_commits", "INSERT"}} {
		t.Run("refresh_"+target.table+"_"+target.operation, func(t *testing.T) {
			installAdminMFAFailure(t, connection, target.table, target.operation)
			before := adminMFARows(t, connection)
			_, err := store.RefreshAdminAuthentication(ctx, *current.Refresh, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated MFA rollback") || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
				t.Fatal("刷新失败部分撤销原凭据或生成新会话", err)
			}
		})
	}
	refreshed, err := store.RefreshAdminAuthentication(ctx, *current.Refresh, runtime)
	if err != nil {
		t.Fatal("明确回滚后当前刷新凭据无法使用", err)
	}
	disable.Code = adminMFACode(t, newSecret, 30*time.Second)
	if _, err := store.DisableAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: refreshed.Access.JTI}, disable, runtime); err != nil {
		t.Fatal("明确回滚后当前因子无法由新会话关闭", err)
	}
}
