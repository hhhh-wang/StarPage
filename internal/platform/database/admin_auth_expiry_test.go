package database

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestAdminMFACommandsExpiredOriginalAccessCannotBeReplayedWithLiveRefreshSession(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	runtime.Tokens = identity.NewTokenManager(identityFixturePassword(t), time.Second, time.Hour)
	ctx := context.Background()
	input := identity.AdminAuthenticationInput{Username: "identity-admin", Password: password, RequestKey: "expiry-original-login"}
	login, err := store.AuthenticateAdmin(ctx, input, runtime)
	if err != nil || login.Status != 200 || login.Access == nil || login.Refresh == nil {
		t.Fatal("隔离短期访问凭据未签发", err)
	}
	remaining := time.Until(time.Unix(login.Access.ExpiresAt, 0).Add(10 * time.Millisecond))
	if remaining > 0 {
		timer := time.NewTimer(remaining)
		defer timer.Stop()
		<-timer.C
	}
	before := adminMFARows(t, connection)
	_, err = store.AuthenticateAdmin(ctx, input, runtime)
	requireCommandBusinessError(t, err, 401)
	if !reflect.DeepEqual(before, adminMFARows(t, connection)) {
		t.Fatal("过期原登录重放改变动态验证、会话或失败计数")
	}
	if _, err := store.RefreshAdminAuthentication(ctx, *login.Refresh, runtime); err != nil {
		t.Fatal("过期访问凭据连带误撤销了独立有效的刷新会话", err)
	}
}
