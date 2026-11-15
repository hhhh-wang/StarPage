package app

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func identityRepositoryTestUser(t *testing.T, s *Service) (*AuthSession, string) {
	t.Helper()
	password := orgTestSecret(t)
	var session *AuthSession
	err := s.runStateStep(context.Background(), func() error {
		var err error
		session, err = s.Register(RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "7", Password: password, Nickname: "会话测试作者", AgreeTerms: true, AgreePrivacy: true, Device: "测试浏览器"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return session, password
}

func identityRepositorySuperActor(t *testing.T, s *Service) identity.Actor {
	t.Helper()
	for _, admin := range s.admins {
		if admin.Role == "super_admin" && admin.Status == identity.StatusActive {
			return identity.Actor{AdminID: admin.ID, Role: admin.Role, DisplayName: admin.DisplayName}
		}
	}
	t.Fatal("missing super administrator fixture")
	return identity.Actor{}
}

func TestPostgresIdentitySessionRotationRevocationAndRollback(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	first, password := identityRepositoryTestUser(t, s)
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if _, err := replica.VerifyUserToken(first.AccessToken); err != nil {
		t.Fatal("新会话未跨实例生效", err)
	}
	var second *AuthSession
	if err := replica.runStateStep(ctx, func() error {
		var err error
		second, err = replica.Login(LoginInput{Account: first.User.Phone, Password: password, Device: "第二设备"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var rotated *AuthSession
	if err := s.runStateStep(ctx, func() error { var err error; rotated, err = s.Refresh(first.RefreshToken); return err }); err != nil {
		t.Fatal(err)
	}
	if _, err := replica.VerifyUserToken(first.AccessToken); err == nil {
		t.Fatal("刷新后原访问会话仍跨实例有效")
	}
	if err := replica.runStateStep(ctx, func() error { _, err := replica.Refresh(first.RefreshToken); return err }); err == nil {
		t.Fatal("旧刷新令牌被第二实例重放")
	}
	if _, err := replica.VerifyUserToken(rotated.AccessToken); err != nil {
		t.Fatal("轮换会话未生效", err)
	}
	rotatedClaims, err := s.userTokens.Parse(rotated.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { s.RevokeUser(rotatedClaims.JTI); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := replica.VerifyUserToken(rotated.AccessToken); err == nil {
		t.Fatal("退出后访问令牌未跨实例撤销")
	}
	if err := replica.runStateStep(ctx, func() error { _, err := replica.Refresh(rotated.RefreshToken); return err }); err == nil {
		t.Fatal("退出后的配对刷新令牌仍可使用")
	}
	items, err := s.UserSessionsContext(ctx, first.User.ID, "")
	if err != nil || len(items) != 1 {
		t.Fatal("会话列表未读取已提交的活跃设备", err)
	}
	if _, err := replica.VerifyUserToken(second.AccessToken); err != nil {
		t.Fatal("另一设备被误撤销", err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_identity_revocation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test revocation rollback'; END $$;
 CREATE TRIGGER fail_identity_revocation BEFORE UPDATE OF revoked_at ON sessions FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL) EXECUTE FUNCTION fail_identity_revocation()`); err != nil {
		t.Fatal(err)
	}
	secondClaims, err := s.userTokens.Parse(second.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { s.RevokeUser(secondClaims.JTI); return nil }); err == nil {
		t.Fatal("注入的会话撤销失败未返回")
	}
	if _, err := replica.VerifyUserToken(second.AccessToken); err != nil {
		t.Fatal("回滚仍撤销了已提交会话", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_identity_revocation ON sessions`); err != nil {
		t.Fatal(err)
	}
	if err := s.RefreshCommittedState(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { s.RevokeUser(secondClaims.JTI); return nil }); err != nil {
		t.Fatal("确认回滚后无法显式撤销", err)
	}
	if _, err := replica.VerifyUserToken(second.AccessToken); err == nil {
		t.Fatal("显式重试未撤销原会话")
	}
}

func TestPostgresIdentitySensitiveChangesDoNotReviveOldSessions(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, password := identityRepositoryTestUser(t, s)
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	for _, status := range []string{identity.StatusDisabled, identity.StatusActive} {
		if err := s.runStateStep(ctx, func() error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.users[session.User.ID].Status = status
			s.users[session.User.ID].UpdatedAt = time.Now().UTC()
			s.markDirtyLocked()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := replica.VerifyUserToken(session.AccessToken); err == nil {
		t.Fatal("停用后恢复激活复活了旧访问会话")
	}
	if err := replica.runStateStep(ctx, func() error { _, err := replica.Refresh(session.RefreshToken); return err }); err == nil {
		t.Fatal("停用后恢复激活复活了旧刷新会话")
	}
	var next *AuthSession
	if err := s.runStateStep(ctx, func() error {
		var err error
		next, err = s.Login(LoginInput{Account: session.User.Phone, Password: password})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.users[session.User.ID].Role = identity.RoleMember
		s.markDirtyLocked()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if actor, err := replica.VerifyUserToken(next.AccessToken); err != nil || actor.Role != identity.RoleMember {
		t.Fatal("会员升级中断会话或未读取当前会员角色", err)
	}
	actor := identityRepositorySuperActor(t, s)
	adminPassword := orgTestSecret(t)
	var admin *identity.Admin
	if err := s.runStateStep(ctx, func() error {
		var err error
		admin, err = s.CreateAdminAccount(actor, AdminAccountInput{Username: "identity-repository-admin", DisplayName: "测试操作员", Role: "operator", Password: adminPassword, TwoFactor: false, Reason: "隔离身份验证"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var adminSession *AdminSession
	if err := s.runStateStep(ctx, func() error {
		var err error
		adminSession, err = s.AdminLogin(AdminLoginInput{Username: admin.Username, Password: adminPassword})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := replica.VerifyAdminToken(adminSession.AccessToken); err != nil {
		t.Fatal("独立管理员会话未生效", err)
	}
	if _, err := replica.VerifyUserToken(adminSession.AccessToken); err == nil {
		t.Fatal("管理员令牌进入了用户边界")
	}
	for _, status := range []string{identity.StatusDisabled, identity.StatusActive} {
		if _, err := connection.Exec(ctx, `UPDATE admin_users SET status=$2 WHERE id=$1`, admin.ID, status); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := replica.VerifyAdminToken(adminSession.AccessToken); err == nil {
		t.Fatal("SQL 当前安全版本未阻止管理员旧会话复活")
	}
	legacy, _, err := s.adminTokens.IssueVersioned(admin.ID, "admin", admin.Role, "", time.Hour, admin.SessionVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replica.VerifyAdminToken(legacy); err == nil {
		t.Fatal("未登记的历史管理员令牌被补造为有效会话")
	}
}

func TestPostgresIdentityTeacherSessionsRemainIndependentAndTenantScoped(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	super := identityRepositorySuperActor(t, s)
	ownerPassword := orgTestSecret(t)
	var org *identity.Organization
	if err := s.runStateStep(ctx, func() error {
		var err error
		org, err = s.CreateAdminOrganization(super, AdminOrganizationInput{Name: "会话验证机构", Code: "IDENTITY-TEST", AdminUsername: "identity-owner", AdminPassword: ownerPassword})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var ownerSession *OrgSession
	if err := s.runStateStep(ctx, func() error {
		var err error
		ownerSession, err = s.OrgLogin(OrgLoginInput{OrganizationCode: org.Code, Username: "identity-owner", Password: ownerPassword})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	owner, err := s.VerifyOrgToken(ownerSession.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	var inside, outside *education.ClassGroup
	for _, item := range []struct {
		name   string
		target **education.ClassGroup
	}{{"负责班级", &inside}, {"其他班级", &outside}} {
		if err := s.runStateStep(ctx, func() error {
			var err error
			*item.target, err = s.CreateOrgClass(owner, CreateClassInput{Name: item.name})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	password := orgTestSecret(t)
	var teacher, student, foreign *OrgMemberView
	for _, item := range []struct {
		phone, role, classID string
		target               **OrgMemberView
	}{{"1" + strings.Repeat("0", 9) + "1", identity.RoleTeacher, inside.ID, &teacher}, {"1" + strings.Repeat("0", 9) + "2", identity.RoleStudent, inside.ID, &student}, {"1" + strings.Repeat("0", 9) + "3", identity.RoleStudent, outside.ID, &foreign}} {
		if err := s.runStateStep(ctx, func() error {
			var err error
			*item.target, err = s.CreateOrgMember(owner, CreateOrgMemberInput{Role: item.role, Name: "隔离测试成员", Phone: item.phone, Password: password, ClassIDs: []string{item.classID}})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	var teacherSession *OrgSession
	if err := s.runStateStep(ctx, func() error {
		var err error
		teacherSession, err = s.OrgLogin(OrgLoginInput{OrganizationCode: org.Code, Username: teacher.User.Phone, Password: password})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var userSession *AuthSession
	if err := s.runStateStep(ctx, func() error {
		var err error
		userSession, err = s.Login(LoginInput{Account: teacher.User.Phone, Password: password})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	teacherActor, err := replica.VerifyOrgToken(teacherSession.AccessToken)
	if err != nil || teacherActor.UserID != teacher.User.ID || teacherActor.AdminID != "" {
		t.Fatal("教师被误作为独立机构管理员", err)
	}
	items, err := replica.OrgMembersContext(ctx, teacherActor, "", "")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, item := range items {
		seen[item.User.ID] = true
	}
	if !seen[teacher.User.ID] || !seen[student.User.ID] || seen[foreign.User.ID] {
		t.Fatal("SQL 成员查询越过教师班级范围")
	}
	sessions, err := replica.UserSessionsContext(ctx, teacher.User.ID, "")
	if err != nil || len(sessions) != 1 {
		t.Fatal("机构会话混入普通用户设备列表", err)
	}
	claims, err := s.userTokens.Parse(userSession.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { s.RevokeUser(claims.JTI); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := replica.VerifyOrgToken(teacherSession.AccessToken); err != nil {
		t.Fatal("用户退出误撤销机构教师会话", err)
	}
	for _, status := range []string{identity.StatusDisabled, identity.StatusActive} {
		if _, err := connection.Exec(ctx, `UPDATE org_members SET status=$2 WHERE id=$1 AND organization_id=$3`, teacher.Member.ID, status, org.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := replica.VerifyOrgToken(teacherSession.AccessToken); err == nil {
		t.Fatal("机构成员停用后恢复复活了旧教师会话")
	}
	if _, err := replica.VerifyUserToken(teacherSession.AccessToken); err == nil {
		t.Fatal("教师机构令牌进入普通用户边界")
	}
}
