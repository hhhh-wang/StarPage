package database

import (
	"context"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestAdminMFACommandsLimitedStatusUsesActualRequirementAndOriginalCompletion(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	if err := store.RequireAdminMFA(ctx); err != nil {
		t.Fatal(err)
	}
	input := identity.AdminAuthenticationInput{Username: "identity-admin", Password: password, RequestKey: "status-required-login", RequestID: "http-required-login"}
	limited, err := store.AuthenticateAdmin(ctx, input, runtime)
	if err != nil || limited.Enrollment == nil || limited.Access != nil {
		t.Fatal("账号真实绑定要求未使用受限身份", err)
	}
	status, err := store.LoadAdminMFAEnrollmentStatus(ctx, *limited.Enrollment, runtime)
	if err != nil || status.Enabled || !status.Required || !status.NeedsMigration || status.EnrolledAt != nil {
		t.Fatal("受限状态错误依赖runtime策略或提前报告完成", err)
	}
	enrollment, _, err := store.LoadAdminMFAEnrollment(ctx, *limited.Enrollment, runtime)
	if err != nil {
		t.Fatal(err)
	}
	secret := adminMFASecret(t, *enrollment, runtime)
	confirmation := identity.AdminMFAConfirmInput{Code: adminMFACode(t, secret, -30*time.Second), RequestKey: "status-required-confirm", RequestID: "http-required-confirm"}
	if _, err := store.ConfirmAdminMFA(ctx, *limited.Enrollment, confirmation, runtime); err != nil {
		t.Fatal(err)
	}
	status, err = store.LoadAdminMFAEnrollmentStatus(ctx, *limited.Enrollment, runtime)
	if err != nil || !status.Enabled || !status.Required || status.EnrolledAt == nil || status.EnrollmentStatus != "consumed" {
		t.Fatal("原完成状态缺少真实策略或原完成时间", err)
	}
	terminal, _, err := store.LoadAdminMFAEnrollment(ctx, *limited.Enrollment, runtime)
	if err != nil || terminal.CompletedAt == nil || !terminal.CompletedAt.Equal(*status.EnrolledAt) {
		t.Fatal("受限核对未保留本次原完成时间", err)
	}
	for _, entry := range []struct{ action, requestID string }{{"admin.mfa_login_enrollment", input.RequestID}, {"admin.mfa_confirm", confirmation.RequestID}} {
		var actual string
		if err := connection.QueryRow(ctx, `SELECT request_id FROM audit_logs WHERE resource_id='admin' AND action=$1 ORDER BY created_at DESC,id DESC LIMIT 1`, entry.action).Scan(&actual); err != nil || actual != entry.requestID {
			t.Fatal("身份审计未关联HTTP真实请求追踪ID", err)
		}
	}
	login := adminMFALogin(t, store, password, adminMFACode(t, secret, 0), "status-current-login", runtime)
	rotate, claims, err := store.BeginAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: login.Access.JTI}, identity.AdminMFABeginInput{Password: password, Code: adminMFACode(t, secret, 30*time.Second), RequestKey: "status-pending-rotation"}, runtime)
	if err != nil || rotate.Purpose != "rotate" {
		t.Fatal(err)
	}
	status, err = store.LoadAdminMFAEnrollmentStatus(ctx, *claims, runtime)
	if err != nil || status.Enabled || !status.Required || status.EnrollmentStatus != "pending" || status.EnrolledAt != nil {
		t.Fatal("旧设备的已启用状态被当作本次轮换已完成", err)
	}
}
