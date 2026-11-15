package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func preparePostgresAdminMFAFixture(t *testing.T, s *Service) {
	t.Helper()
	ctx := context.Background()
	root := identityRepositorySuperActor(t, s)
	s.mu.RLock()
	factor := s.adminMFAFactors[root.AdminID]
	if factor.Ciphertext != "" {
		s.mu.RUnlock()
		return
	}
	username := s.admins[root.AdminID].Username
	lastLogin := s.admins[root.AdminID].LastLoginAt
	s.mu.RUnlock()
	password := adminTestSecret(t)
	hash, err := identity.HashPassword(password)
	if err != nil {
		t.Fatal("无法准备随机测试超管凭据")
	}
	if err := s.runStateStep(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.adminCredentials[root.AdminID] = credential{Hash: hash}
		s.markDirtyLocked()
		return nil
	}); err != nil {
		t.Fatal("随机测试超管凭据提交失败")
	}
	login, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: username, Password: password, TwoFactorCode: s.cfg.AdminTwoFactorCode, RequestKey: adminTestSecret(t)})
	if err != nil || login.MFASetup == nil {
		t.Fatal("测试超管未进入真实受限迁移")
	}
	setup := login.MFASetup
	if _, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: adminTestSecret(t)}); err != nil {
		t.Fatal("测试超管动态验证绑定失败")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	currentLogin := s.admins[root.AdminID].LastLoginAt
	if len(s.sessionsByID) != 0 || !reflect.DeepEqual(currentLogin, lastLogin) {
		t.Fatal("绑定预置改变了初始普通会话或最后登录口径")
	}
}

func postgresAdminMFAAccount(t *testing.T, s *Service, required bool) (identity.Admin, string) {
	t.Helper()
	root := identityRepositorySuperActor(t, s)
	password := adminTestSecret(t)
	var account *identity.Admin
	err := s.runStateStep(context.Background(), func() error {
		var err error
		account, err = s.CreateAdminAccount(root, AdminAccountInput{Username: "postgres-mfa-" + adminTestSecret(t)[:12], DisplayName: "数据库动态验证账号", Role: "admin_manager", Password: password, TwoFactor: required, Reason: "隔离动态验证事务回归"})
		return err
	})
	if err != nil || account == nil {
		t.Fatal("数据库动态验证账号创建失败")
	}
	return *account, password
}

func postgresAdminMFAInjectEnrollment(t *testing.T, connection *pgx.Conn, statement string, args ...any) {
	t.Helper()
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_app_") {
		t.Fatal("拒绝在非隔离测试schema注入身份记录损坏")
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal("无法准备身份记录故障事务")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `ALTER TABLE admin_mfa_enrollments DISABLE TRIGGER admin_mfa_enrollment_guard`); err != nil {
		t.Fatal("无法隔离身份不可变保护故障注入")
	}
	if _, err := tx.Exec(ctx, statement, args...); err != nil {
		t.Fatal("身份记录故障注入失败")
	}
	if _, err := tx.Exec(ctx, `ALTER TABLE admin_mfa_enrollments ENABLE TRIGGER admin_mfa_enrollment_guard`); err != nil {
		t.Fatal("身份不可变保护恢复失败")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("身份记录故障事务提交失败")
	}
}

func postgresAdminMFAExpireEnrollment(t *testing.T, s *Service, connection *pgx.Conn, setup *identity.AdminMFASetup) string {
	t.Helper()
	claims, err := s.adminTokens.Parse(setup.Token)
	if err != nil {
		t.Fatal("无法准备SQL过期原绑定凭据")
	}
	var created, expires time.Time
	if err := connection.QueryRow(context.Background(), `SELECT created_at,expires_at FROM admin_mfa_enrollments WHERE id=$1`, setup.EnrollmentID).Scan(&created, &expires); err != nil {
		t.Fatal("无法读取SQL原绑定有效区间")
	}
	created, expires = created.Add(-20*time.Minute), expires.Add(-20*time.Minute)
	claims.IssuedAt, claims.ExpiresAt = created.Unix(), expires.Unix()
	token, err := s.adminTokens.Sign(claims)
	if err != nil {
		t.Fatal("无法准备签名有效的SQL过期绑定凭据")
	}
	hash := sha256.Sum256([]byte(token))
	postgresAdminMFAInjectEnrollment(t, connection, `UPDATE admin_mfa_enrollments SET created_at=$2,expires_at=$3,token_hash=$4 WHERE id=$1`, setup.EnrollmentID, created, expires, hex.EncodeToString(hash[:]))
	return token
}

func postgresAdminMFACode(t *testing.T, connection *pgx.Conn, adminID, secret string) string {
	t.Helper()
	var counter int64
	if err := connection.QueryRow(context.Background(), `SELECT last_counter FROM admin_mfa_factors WHERE admin_id=$1`, adminID).Scan(&counter); err != nil {
		t.Fatal("无法读取测试已消费时间窗口")
	}
	return adminMFATestCode(t, secret, counter)
}

func TestPostgresAdminMFAOriginalBindingLoginRotationAndLogout(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	account, password := postgresAdminMFAAccount(t, s, true)
	input := AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)}
	restricted, err := s.AdminLoginContext(ctx, input)
	if err != nil || restricted == nil || restricted.MFASetup == nil {
		t.Fatal("SQL账号未进入受限绑定")
	}
	setup := restricted.MFASetup
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal("动态验证第二实例启动失败")
	}
	t.Cleanup(replica.Close)
	if replay, err := replica.AdminLoginContext(ctx, input); err != nil || replay.MFASetup == nil || *replay.MFASetup != *setup {
		t.Fatal("第二实例未恢复原受限登录")
	}
	confirm := identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: adminTestSecret(t)}
	confirmed, err := replica.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, confirm)
	if err != nil || confirmed == nil || !confirmed.Enabled || confirmed.EnrollmentStatus != "consumed" {
		t.Fatal("第二实例不能确认原绑定")
	}
	if status, err := s.AdminMFAEnrollmentContext(ctx, setup.Token, setup.EnrollmentID); err != nil || status.EnrollmentStatus != "consumed" || !status.Enabled {
		t.Fatal("成功绑定无法凭原令牌跨实例核对")
	}
	if replay, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, confirm); err != nil || !reflect.DeepEqual(replay, confirmed) {
		t.Fatal("第二次确认没有返回同一原结果")
	}
	var sessions, receipts int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM sessions WHERE principal_kind='admin' AND admin_id=$1),(SELECT count(*) FROM admin_mfa_command_receipts WHERE admin_id=$1 AND operation='confirm')`, account.ID).Scan(&sessions, &receipts); err != nil || sessions != 0 || receipts != 1 {
		t.Fatal("确认绑定创建了普通会话或重复回执")
	}
	if _, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: confirm.Code, RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("绑定已消费的时间窗口又被登录消费")
	}
	input.TwoFactorCode, input.RequestKey = postgresAdminMFACode(t, connection, account.ID, setup.Secret), adminTestSecret(t)
	ordinary, err := s.AdminLoginContext(ctx, input)
	if err != nil {
		t.Fatal("绑定后的SQL动态登录失败")
	}
	if replay, err := replica.AdminLoginContext(ctx, input); err != nil || replay.AccessToken != ordinary.AccessToken || replay.RefreshToken != ordinary.RefreshToken {
		t.Fatal("原登录重放重复签发会话")
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE principal_kind='admin' AND admin_id=$1`, account.ID).Scan(&sessions); err != nil || sessions != 1 {
		t.Fatal("原登录重放产生额外登记设备")
	}
	changed := input
	changed.RequestKey = adminTestSecret(t)
	if _, err := replica.AdminLoginContext(ctx, changed); err == nil {
		t.Fatal("另一个实例重复消费同一动态验证码")
	}
	if _, err := replica.VerifyAdminTokenContext(ctx, ordinary.AccessToken); err != nil {
		t.Fatal("新的SQL会话未跨实例生效")
	}
	rotated, err := replica.RefreshAdminSessionContext(ctx, ordinary.RefreshToken)
	if err != nil {
		t.Fatal("动态验证会话刷新失败")
	}
	if _, err := s.VerifyAdminTokenContext(ctx, ordinary.AccessToken); err == nil {
		t.Fatal("刷新后旧访问会话仍有效")
	}
	if _, err := s.RefreshAdminSessionContext(ctx, ordinary.RefreshToken); err == nil {
		t.Fatal("刷新后旧刷新凭据被再次消费")
	}
	actor := adminMFATestActor(t, s, rotated)
	if err := s.LogoutAdminContext(ctx, actor); err != nil {
		t.Fatal("当前管理员退出失败")
	}
	if _, err := replica.VerifyAdminTokenContext(ctx, rotated.AccessToken); err == nil {
		t.Fatal("退出后第二实例仍接受访问会话")
	}
	if _, err := replica.RefreshAdminSessionContext(ctx, rotated.RefreshToken); err == nil {
		t.Fatal("退出后配对刷新凭据仍有效")
	}
	if _, err := replica.AdminLoginContext(ctx, input); err == nil {
		t.Fatal("原登录回执复活了已撤销会话")
	}
	var payload []byte
	if err := connection.QueryRow(ctx, `SELECT payload FROM application_state`).Scan(&payload); err != nil {
		t.Fatal("无法检查已提交身份状态")
	}
	adminMFATestNoSecrets(t, json.RawMessage(payload), setup.Secret, setup.Token, password, confirm.Code)
}

func TestPostgresAdminMFAConfirmationRollbackKeepsOriginalSession(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	account, password := postgresAdminMFAAccount(t, s, false)
	old, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("绑定前SQL登录失败")
	}
	actor := adminMFATestActor(t, s, old)
	setup, err := s.BeginAdminMFAContext(ctx, actor, identity.AdminMFABeginInput{Password: password, RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("SQL开始绑定失败")
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal("回滚第二实例启动失败")
	}
	t.Cleanup(replica.Close)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION app_mfa_fail_confirm() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated MFA confirmation rollback'; END $$;
 CREATE TRIGGER app_mfa_fail_confirm BEFORE INSERT ON admin_mfa_command_receipts FOR EACH ROW WHEN (NEW.operation='confirm') EXECUTE FUNCTION app_mfa_fail_confirm()`); err != nil {
		t.Fatal("无法注入确认回执失败")
	}
	confirm := identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: adminTestSecret(t)}
	_, err = s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, confirm)
	adminStatus(t, err, http.StatusServiceUnavailable)
	var ciphertext, status string
	var counter int64
	var attempts int
	if err := connection.QueryRow(ctx, `SELECT f.ciphertext,f.last_counter,e.status,e.attempts FROM admin_mfa_factors f JOIN admin_mfa_enrollments e ON e.admin_id=f.admin_id WHERE e.id=$1`, setup.EnrollmentID).Scan(&ciphertext, &counter, &status, &attempts); err != nil || ciphertext != "" || counter != -1 || status != "pending" || attempts != 0 {
		t.Fatal("回执失败没有回滚因子、时间窗口和绑定状态")
	}
	if _, err := replica.VerifyAdminTokenContext(ctx, old.AccessToken); err != nil {
		t.Fatal("确认回滚仍撤销了原普通会话")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER app_mfa_fail_confirm ON admin_mfa_command_receipts`); err != nil {
		t.Fatal("无法恢复确认回执写入")
	}
	if err := s.RefreshCommittedState(ctx); err != nil {
		t.Fatal("确认回滚后无法读取已提交状态")
	}
	if result, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, confirm); err != nil || !result.Enabled {
		t.Fatal("原确认请求无法在已证明回滚后显式重试")
	}
	if _, err := replica.VerifyAdminTokenContext(ctx, old.AccessToken); err == nil {
		t.Fatal("成功重试未撤销原普通会话")
	}
	current, err := replica.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: postgresAdminMFACode(t, connection, account.ID, setup.Secret), RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("确认重试后无法重新登录")
	}
	currentActor := adminMFATestActor(t, replica, current)
	if _, err := connection.Exec(ctx, `ALTER TABLE admin_mfa_factors RENAME TO app_mfa_factors_unavailable`); err != nil {
		t.Fatal("无法注入因子读取失败")
	}
	_, err = s.AdminMFAStatusContext(ctx, currentActor)
	adminStatus(t, err, http.StatusServiceUnavailable)
	if _, err := connection.Exec(ctx, `ALTER TABLE app_mfa_factors_unavailable RENAME TO admin_mfa_factors`); err != nil {
		t.Fatal("无法恢复因子读取")
	}
	if result, err := s.AdminMFAStatusContext(ctx, currentActor); err != nil || !result.Enabled {
		t.Fatal("存储恢复后没有读取实际已提交因子")
	}
}

func TestPostgresAdminMFAOwnershipFailuresAndExpiry(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	firstAccount, firstPassword := postgresAdminMFAAccount(t, s, true)
	secondAccount, secondPassword := postgresAdminMFAAccount(t, s, true)
	first, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: firstAccount.Username, Password: firstPassword, RequestKey: adminTestSecret(t)})
	if err != nil || first.MFASetup == nil {
		t.Fatal("第一SQL绑定失败")
	}
	second, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: secondAccount.Username, Password: secondPassword, RequestKey: adminTestSecret(t)})
	if err != nil || second.MFASetup == nil {
		t.Fatal("第二SQL绑定失败")
	}
	if _, err := s.ConfirmAdminMFAContext(ctx, first.MFASetup.Token, second.MFASetup.EnrollmentID, identity.AdminMFAConfirmInput{Code: "invalid", RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("跨账号绑定确认成功")
	}
	if _, err := s.AdminMFAEnrollmentContext(ctx, first.MFASetup.Token, second.MFASetup.EnrollmentID); err == nil {
		t.Fatal("跨账号绑定查询成功")
	}
	for attempt := 1; attempt <= 5; attempt++ {
		_, err := s.ConfirmAdminMFAContext(ctx, first.MFASetup.Token, first.MFASetup.EnrollmentID, identity.AdminMFAConfirmInput{Code: "invalid", RequestKey: adminTestSecret(t)})
		expected := http.StatusUnauthorized
		if attempt == 5 {
			expected = http.StatusTooManyRequests
		}
		adminStatus(t, err, expected)
	}
	var status, ciphertext string
	var attempts int
	if err := connection.QueryRow(ctx, `SELECT status,attempts,ciphertext FROM admin_mfa_enrollments WHERE id=$1`, first.MFASetup.EnrollmentID).Scan(&status, &attempts, &ciphertext); err != nil || status != "canceled" || attempts != 5 || ciphertext != "" {
		t.Fatal("SQL第五次失败未终止并清理临时密钥")
	}
	expiredToken := postgresAdminMFAExpireEnrollment(t, s, connection, second.MFASetup)
	if _, err := s.AdminMFAEnrollmentContext(ctx, expiredToken, second.MFASetup.EnrollmentID); err == nil {
		t.Fatal("SQL过期绑定仍可查询")
	}
	if _, err := s.ConfirmAdminMFAContext(ctx, expiredToken, second.MFASetup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, second.MFASetup.Secret, -1), RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("SQL过期绑定仍可启用设备")
	}
}

func TestPostgresAdminMFARejectsCorruptedOriginalTokenEvidence(t *testing.T) {
	s, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	account, password := postgresAdminMFAAccount(t, s, true)
	login, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
	if err != nil || login.MFASetup == nil {
		t.Fatal("原凭据完整性回归绑定失败")
	}
	setup := login.MFASetup
	postgresAdminMFAInjectEnrollment(t, connection, `UPDATE admin_mfa_enrollments SET token_hash=$2 WHERE id=$1`, setup.EnrollmentID, adminTestSecret(t)+adminTestSecret(t)[:16])
	if _, err := s.AdminMFAEnrollmentContext(ctx, setup.Token, setup.EnrollmentID); err == nil {
		t.Fatal("原凭据哈希损坏后仍返回绑定状态")
	}
	if _, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("原凭据哈希损坏后仍能确认绑定")
	}
	var status string
	var attempts int
	if err := connection.QueryRow(ctx, `SELECT status,attempts FROM admin_mfa_enrollments WHERE id=$1`, setup.EnrollmentID).Scan(&status, &attempts); err != nil || status != "pending" || attempts != 0 {
		t.Fatal("原凭据损坏拒绝错误地推进绑定或消耗次数")
	}
}
