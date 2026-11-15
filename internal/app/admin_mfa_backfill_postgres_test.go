package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func adminMFABackfillDatabase(t *testing.T, snapshot persistedState, payload []byte) (*database.StateStore, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("STARPAGE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("STARPAGE_TEST_DATABASE_URL not set; administrator MFA backfill integration not executed")
	}
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("隔离动态验证回填数据库连接失败")
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		_ = connection.Close(ctx)
		t.Fatal(err)
	}
	schema := "starpage_test_app_mfa_backfill_" + hex.EncodeToString(random)
	quoted := pgx.Identifier{schema}.Sanitize()
	t.Cleanup(func() {
		defer connection.Close(context.Background())
		if !strings.HasPrefix(schema, "starpage_test_app_mfa_backfill_") {
			t.Error("拒绝清理非本次隔离回填schema")
			return
		}
		if _, err := connection.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+quoted+" CASCADE"); err != nil {
			t.Error("隔离动态验证回填schema清理失败")
		}
	})
	runner, err := database.Open(ctx, url, schema)
	if err != nil {
		t.Fatal("隔离动态验证回填迁移连接失败")
	}
	defer runner.Close(ctx)
	if _, err := runner.ApplyDirectory(ctx, "../../db/migrations"); err != nil {
		t.Fatal("隔离动态验证回填迁移失败", err)
	}
	if _, err := connection.Exec(ctx, "SET search_path TO "+quoted+",public"); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO application_state(id,schema_version,payload,state_revision) VALUES('default',$1,$2::jsonb,1)`, snapshot.SchemaVersion, string(payload)); err != nil {
		t.Fatal("无法准备原内存兼容快照", err)
	}
	store, err := database.OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal("无法连接原快照的SQL领域仓储")
	}
	t.Cleanup(store.Close)
	version, loaded, err := store.Load(ctx)
	if err != nil {
		t.Fatal("无法读取原内存快照", err)
	}
	if err := store.InitializeEditorProjection(ctx, version, loaded); err != nil {
		t.Fatal("原内存动态验证状态不能经实际启动回填入口恢复", err)
	}
	return store, connection
}

func adminMFABackfillRows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"application_state", "application_state_commits", "admin_users", "admin_mfa_factors", "admin_mfa_enrollments", "admin_mfa_command_receipts", "admin_authentication_receipts", "sessions", "identity_login_failures", "audit_logs"} {
		var body string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&body); err != nil {
			t.Fatal("无法核对回填后的当前SQL身份记录", err)
		}
		result[table] = body
	}
	return result
}

func TestPostgresAdminMFAMemoryBackfillPreservesOriginalRequestsAndSourceTimes(t *testing.T) {
	ctx := context.Background()
	cfg := config.Config{Environment: "test", UploadDir: t.TempDir(), SessionSecret: adminTestSecret(t), AdminSessionSecret: adminTestSecret(t), OrgSessionSecret: adminTestSecret(t), AdminMFAEncryptionKey: adminTestSecret(t)}
	memory := newService(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(memory.Close)
	now := time.Now().UTC().Truncate(time.Microsecond)
	root := identity.Actor{AdminID: "mfa-backfill-root", Role: "super_admin", DisplayName: "内存回填测试管理员"}
	rootHash, err := identity.HashPassword(adminTestSecret(t))
	if err != nil {
		t.Fatal(err)
	}
	memory.admins[root.AdminID] = &identity.Admin{ID: root.AdminID, Username: "mfa-backfill-root", DisplayName: root.DisplayName, Role: root.Role, Status: identity.StatusActive, AllowDataScope: "all", TwoFactorMode: "off", CreatedAt: now, UpdatedAt: now}
	memory.adminCredentials[root.AdminID] = credential{Hash: rootHash}
	memory.adminMFAFactors[root.AdminID] = identity.AdminMFAFactor{AdminID: root.AdminID, LastCounter: -1, UpdatedAt: now}
	password := adminTestSecret(t)
	account, err := memory.CreateAdminAccount(root, AdminAccountInput{Username: "mfa-backfill-account", DisplayName: "内存回填测试账号", Role: "operator", Password: password, Reason: "隔离原请求回填"})
	if err != nil {
		t.Fatal("无法创建内存回填测试账号", err)
	}
	for i := 0; i < 2; i++ {
		account, err = memory.UpdateAdminAccount(root, account.ID, AdminAccountPatch{Password: &password, Reason: "隔离敏感会话版本回归"})
		if err != nil {
			t.Fatal("无法用实际身份命令推进内存会话版本", err)
		}
	}
	initialInput := AdminLoginInput{Username: account.Username, Password: password, RequestKey: "backfill-initial-login", RequestID: "backfill-original-login-trace"}
	initial, err := memory.AdminLoginContext(ctx, initialInput)
	if err != nil {
		t.Fatal("内存初始普通登录失败", err)
	}
	setup, err := memory.BeginAdminMFAContext(ctx, adminMFATestActor(t, memory, initial), identity.AdminMFABeginInput{Password: password, RequestKey: "backfill-enable"})
	if err != nil {
		t.Fatal("内存初始动态验证绑定失败", err)
	}
	confirmation := identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: "backfill-original-confirm", RequestID: "backfill-original-confirm-trace"}
	confirmed, err := memory.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, confirmation)
	if err != nil {
		t.Fatal("内存原动态码确认失败", err)
	}
	ordinaryInput := AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: adminMFAMemoryCode(t, memory, account.ID, setup.Secret), RequestKey: "backfill-original-bound-login", RequestID: "backfill-original-bound-trace"}
	ordinary, err := memory.AdminLoginContext(ctx, ordinaryInput)
	if err != nil {
		t.Fatal("内存原动态登录失败", err)
	}
	// 保留当前内存授权纪元，pending回填不得静默获得SQL当前版本的确认权限。
	pending, err := memory.BeginAdminMFAContext(ctx, adminMFATestActor(t, memory, ordinary), identity.AdminMFABeginInput{Password: password, Code: adminMFAMemoryCode(t, memory, account.ID, setup.Secret), RequestKey: "backfill-pending-rotation"})
	if err != nil {
		t.Fatal("内存待完成轮换创建失败", err)
	}
	memory.mu.RLock()
	snapshot, _, _ := memory.snapshotLocked()
	payload, err := json.Marshal(snapshot)
	originalLogin := copyValue(memory.adminAuthReceipts[account.Username+":"+ordinaryInput.RequestKey].AdminAuthenticationResult)
	originalConfirmation := copyValue(memory.adminMFACommands[account.ID+":"+confirmation.RequestKey].Result)
	pendingRecord := copyValue(memory.adminMFAEnrollments[pending.EnrollmentID])
	memory.mu.RUnlock()
	if err != nil {
		t.Fatal("内存原快照序列化失败", err)
	}
	adminMFATestNoSecrets(t, snapshot, cfg.AdminMFAEncryptionKey, password, setup.Secret, setup.Token, confirmation.Code, ordinaryInput.TwoFactorCode, pending.Secret, pending.Token)
	store, connection := adminMFABackfillDatabase(t, snapshot, payload)
	var unchanged bool
	if err := connection.QueryRow(ctx, `SELECT payload=$1::jsonb FROM application_state WHERE id='default'`, string(payload)).Scan(&unchanged); err != nil || !unchanged {
		t.Fatal("启动回填改写了原兼容payload或原时间", err)
	}
	var sourceCreated string
	if err := connection.QueryRow(ctx, `SELECT source_timestamps->'values'->>'created_at' FROM admin_users WHERE id=$1`, account.ID).Scan(&sourceCreated); err != nil || sourceCreated != snapshot.Admins[account.ID].CreatedAt.Format(time.RFC3339Nano) {
		t.Fatal("身份回填未保留原创建时间精度", err)
	}
	runtime, err := memory.adminAuthenticationRuntime()
	if err != nil {
		t.Fatal(err)
	}
	before := adminMFABackfillRows(t, connection)
	ordinaryInput.RequestID = "backfill-retry-bound-trace"
	replayedLogin, err := store.AuthenticateAdmin(ctx, ordinaryInput, runtime)
	if err != nil || !reflect.DeepEqual(replayedLogin, &originalLogin) {
		t.Fatal("SQL没有还原内存原登录结果", err)
	}
	claims, err := memory.adminTokens.Parse(setup.Token)
	if err != nil {
		t.Fatal(err)
	}
	confirmation.RequestID = "backfill-retry-confirm-trace"
	replayedConfirmation, err := store.ConfirmAdminMFA(ctx, claims, confirmation, runtime)
	if err != nil || !reflect.DeepEqual(replayedConfirmation, &originalConfirmation) || !reflect.DeepEqual(replayedConfirmation, confirmed) {
		t.Fatal("SQL没有还原内存已消费的原确认结果", err)
	}
	if !reflect.DeepEqual(before, adminMFABackfillRows(t, connection)) {
		t.Fatal("内存原请求回填后重放又消费验证码、会话或审计")
	}
	var nativeVersion int64
	if err := connection.QueryRow(ctx, `SELECT auth_version FROM admin_users WHERE id=$1`, account.ID).Scan(&nativeVersion); err != nil || nativeVersion == pendingRecord.AuthVersion {
		t.Fatal("测试未覆盖内存和SQL授权版本不同的回填边界", err)
	}
	pendingClaims, err := memory.adminTokens.Parse(pending.Token)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = store.LoadAdminMFAEnrollment(ctx, pendingClaims, runtime)
	var rejected *apperr.Error
	if !errors.As(err, &rejected) || rejected.Status != 401 {
		t.Fatal("待完成绑定被静默提升为SQL当前授权纪元", err)
	}
	if !reflect.DeepEqual(before, adminMFABackfillRows(t, connection)) {
		t.Fatal("拒绝旧授权纪元时修改了原绑定或payload")
	}
}
