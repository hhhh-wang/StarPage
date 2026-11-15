package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func adminMFAHTTPFixtureCode(t *testing.T) string {
	t.Helper()
	value, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		t.Fatal("无法准备随机测试迁移码")
	}
	return fmt.Sprintf("%06d", value.Int64())
}

func adminMFAHTTPFixtureRequestKey(t *testing.T) string {
	t.Helper()
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal("无法准备测试原请求标识")
	}
	return hex.EncodeToString(value[:])
}

func bindHTTPFixtureAdmin(t *testing.T, service *app.Service, cfg config.Config) identity.Actor {
	t.Helper()
	ctx := context.Background()
	var account identity.Admin
	for _, row := range service.AdminAccounts() {
		if row.Admin.Role == "super_admin" && row.Admin.Status == identity.StatusActive {
			account = row.Admin
			break
		}
	}
	if account.ID == "" || cfg.BootstrapAdminPassword == "" {
		t.Fatal("缺少显式随机超管测试预置")
	}
	login, err := service.AdminLoginContext(ctx, app.AdminLoginInput{Username: account.Username, Password: cfg.BootstrapAdminPassword, TwoFactorCode: cfg.AdminTwoFactorCode, RequestKey: adminMFAHTTPFixtureRequestKey(t)})
	if err != nil || login == nil || login.MFASetup == nil || login.AccessToken != "" || login.RefreshToken != "" {
		t.Fatal("测试超管没有进入受限设备绑定")
	}
	setup := login.MFASetup
	code, err := identity.TOTPCode(setup.Secret, time.Now().UTC(), 6)
	if err != nil {
		t.Fatal("无法准备测试超管动态验证码")
	}
	status, err := service.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: code, RequestKey: adminMFAHTTPFixtureRequestKey(t)})
	if err != nil || status == nil || !status.Enabled || status.EnrollmentStatus != "consumed" {
		t.Fatal("测试超管设备绑定失败")
	}
	actor := identity.Actor{AdminID: account.ID, Role: account.Role, DisplayName: account.DisplayName}
	profile, err := service.AdminProfileContext(ctx, actor)
	if err != nil || profile == nil || (profile.LastLoginAt == nil) != (account.LastLoginAt == nil) || profile.LastLoginAt != nil && !profile.LastLoginAt.Equal(*account.LastLoginAt) {
		t.Fatal("绑定预置改变了测试超管最后登录口径")
	}
	return actor
}
