package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func institutionMemberPostgresOrganization(t *testing.T, service *Service) (*identity.Organization, identity.Actor, *OrgSession) {
	t.Helper()
	ctx := context.Background()
	password := orgTestSecret(t)
	username := "member_" + orgTestSecret(t)[:12]
	var organization *identity.Organization
	if err := service.runStateStep(ctx, func() error {
		var err error
		organization, err = service.CreateAdminOrganization(identityRepositorySuperActor(t, service), AdminOrganizationInput{Name: "隔离成员命令机构", Code: "MEM_" + strings.ToUpper(orgTestSecret(t)[:12]), AdminUsername: username, AdminPassword: password})
		return err
	}); err != nil {
		t.Fatal("无法准备已提交的隔离成员机构")
	}
	var session *OrgSession
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		session, err = service.OrgLoginContext(mutation, OrgLoginInput{OrganizationCode: organization.Code, Username: username, Password: password})
		return err
	}); err != nil || session == nil {
		t.Fatal("无法准备已登记的机构管理员会话")
	}
	actor, err := service.VerifyOrgTokenContext(ctx, session.AccessToken)
	if err != nil {
		t.Fatal("隔离机构管理员会话尚未生效")
	}
	return organization, actor, session
}

func institutionMemberPostgresEvidence(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	evidence := map[string]string{}
	for _, table := range []string{"users", "point_accounts", "point_ledger", "identity_login_aliases", "org_members", "org_member_classes", "class_members", "classes", "sessions", "audit_logs", "org_operation_requests", "application_state", "application_state_commits"} {
		var digest string
		query := `SELECT encode(sha256(convert_to(COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text,'UTF8')),'hex') FROM ` + pgx.Identifier{table}.Sanitize() + ` r`
		if err := connection.QueryRow(context.Background(), query).Scan(&digest); err != nil {
			t.Fatal("无法读取隔离成员事务证据")
		}
		evidence[table] = digest
	}
	return evidence
}

func institutionMemberPublicResultEqual(t *testing.T, current, original *OrgMemberView) bool {
	t.Helper()
	if current == nil || original == nil {
		return false
	}
	left, leftErr := json.Marshal(current)
	right, rightErr := json.Marshal(original)
	if leftErr != nil || rightErr != nil {
		t.Fatal("成员公开结果无法编码")
	}
	return bytes.Equal(left, right)
}

func TestPostgresInstitutionMemberContextCommitsOnceAndReadsFrozenOriginalAcrossInstances(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	organization, actor, _ := institutionMemberPostgresOrganization(t, service)
	class, err := service.CreateOrgClassContext(ctx, actor, CreateClassInput{Name: "真实成员事务班级", RequestKey: orgTestSecret(t)})
	if err != nil {
		t.Fatal("无法准备真实成员事务班级")
	}
	replica, err := Open(ctx, cfg, service.logger)
	if err != nil {
		t.Fatal("成员命令第二应用实例无法启动")
	}
	t.Cleanup(replica.Close)
	actor.RequestID, actor.IP = orgTestSecret(t), "127.0.0.1"
	input := CreateOrgMemberInput{Role: identity.RoleStudent, Name: "应用原结果学生", Phone: "10000000101", Password: orgTestSecret(t), ClassIDs: []string{class.ID}, RequestKey: orgTestSecret(t)}
	var beforeRevision, beforeCommits int64
	if err := connection.QueryRow(ctx, `SELECT state_revision,(SELECT count(*) FROM application_state_commits) FROM application_state`).Scan(&beforeRevision, &beforeCommits); err != nil {
		t.Fatal("无法读取成员命令前的提交证据")
	}
	var created *OrgMemberView
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		created, err = service.CreateOrgMemberContext(mutation, actor, input)
		return err
	}); err != nil || created == nil || created.Member.OrganizationID != organization.ID || !created.User.PasswordChangeRequired {
		t.Fatal("成员命令没有使用当次请求写入口与真实身份领域")
	}
	var afterRevision, afterCommits int64
	if err := connection.QueryRow(ctx, `SELECT state_revision,(SELECT count(*) FROM application_state_commits) FROM application_state`).Scan(&afterRevision, &afterCommits); err != nil || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("成员命令之后又保存了整站候选快照")
	}
	var requestID, actorID, actorName string
	if err := connection.QueryRow(ctx, `SELECT request_id,actor_id,actor_name FROM audit_logs WHERE action='org.member.create' AND resource_id=$1`, created.User.ID).Scan(&requestID, &actorID, &actorName); err != nil || requestID != actor.RequestID || actorID != actor.AdminID || actorName != actor.DisplayName {
		t.Fatal("成员事务审计没有保留当前请求和真实机构主体")
	}
	principal, err := replica.identityStore.FindLogin(ctx, identity.PrincipalUser, input.Phone, "")
	if err != nil || principal == nil || !identity.VerifyPassword(principal.PasswordHash, input.Password) {
		t.Fatal("第二实例读取不到新成员原凭据")
	}
	replayInput := input
	replayInput.Password = orgTestSecret(t)
	replayed, err := replica.CreateOrgMemberContext(ctx, actor, replayInput)
	if err != nil || replayed == nil || replayed.Member.ID != created.Member.ID {
		t.Fatal("同原创建请求不能跨应用实例恢复原成员")
	}
	principal, err = service.identityStore.FindLogin(ctx, identity.PrincipalUser, input.Phone, "")
	if err != nil || principal == nil || !identity.VerifyPassword(principal.PasswordHash, input.Password) || identity.VerifyPassword(principal.PasswordHash, replayInput.Password) {
		t.Fatal("创建原请求重放更改了成员初始密码")
	}
	status := identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: orgTestSecret(t)}
	originalStatus, err := service.SetOrgMemberStatusContext(ctx, actor, created.Member.ID, status)
	if err != nil {
		t.Fatal("原成员状态事务失败")
	}
	if _, err := replica.SetOrgMemberStatusContext(ctx, actor, created.Member.ID, identity.OrgMemberStatusInput{Status: identity.StatusActive, ExpectedStatus: identity.StatusDisabled, RequestKey: orgTestSecret(t)}); err != nil {
		t.Fatal("后续成员状态事务失败")
	}
	guardian := UpdateOrgGuardianInput{GuardianName: "应用原监护人", GuardianPhone: "10000000102", GuardianRelation: "parent", ExpectedGuardian: &identity.OrgGuardianSnapshot{}, RequestKey: orgTestSecret(t)}
	originalGuardian, err := service.UpdateOrgMemberGuardianContext(ctx, actor, created.Member.ID, guardian)
	if err != nil {
		t.Fatal("原监护资料事务失败")
	}
	later := guardian
	later.GuardianName, later.RequestKey = "应用后续监护人", orgTestSecret(t)
	later.ExpectedGuardian = &identity.OrgGuardianSnapshot{GuardianName: guardian.GuardianName, GuardianPhone: guardian.GuardianPhone, GuardianRelation: guardian.GuardianRelation}
	if _, err := replica.UpdateOrgMemberGuardianContext(ctx, actor, created.Member.ID, later); err != nil {
		t.Fatal("后续监护资料事务失败")
	}
	beforeReads := institutionMemberPostgresEvidence(t, connection)
	replayed, err = replica.SetOrgMemberStatusContext(ctx, actor, created.Member.ID, status)
	if err != nil || !institutionMemberPublicResultEqual(t, replayed, originalStatus) {
		t.Fatal("应用跨实例状态重放没有返回冻结原结果")
	}
	replayed, err = replica.UpdateOrgMemberGuardianContext(ctx, actor, created.Member.ID, guardian)
	if err != nil || !institutionMemberPublicResultEqual(t, replayed, originalGuardian) {
		t.Fatal("应用跨实例监护资料重放没有返回冻结原结果")
	}
	for key, expected := range map[string]*OrgMemberView{status.RequestKey: originalStatus, guardian.RequestKey: originalGuardian} {
		read, err := replica.OrgMemberCommandResultContext(ctx, actor, key)
		if err != nil || !institutionMemberPublicResultEqual(t, read, expected) {
			t.Fatal("应用只读原请求返回了后续资料或缓存结果")
		}
	}
	current, err := service.OrgMemberCommandResultContext(ctx, actor, input.RequestKey)
	if err != nil || current.Member.Status != identity.StatusActive || current.Member.GuardianName != later.GuardianName {
		t.Fatal("创建原请求没有保持当前权威原资源约定")
	}
	if !reflect.DeepEqual(beforeReads, institutionMemberPostgresEvidence(t, connection)) {
		t.Fatal("原结果重放或查询产生了新的成员、审计或兼容提交")
	}
	rows, err := replica.OrgMembersContext(ctx, actor, identity.RoleStudent, input.Phone)
	if err != nil || len(rows) != 1 || rows[0].Member.Status != identity.StatusActive || rows[0].Member.GuardianName != later.GuardianName {
		t.Fatal("第二实例当前成员查询没有读取已提交的最新资料")
	}
	var payload []byte
	if err := connection.QueryRow(ctx, `SELECT payload FROM application_state`).Scan(&payload); err != nil || strings.Contains(string(payload), input.Password) || strings.Contains(string(payload), replayInput.Password) {
		t.Fatal("成员初始密码泄漏到兼容快照或原回执")
	}
	operation, err := replica.OrgOperationContext(ctx, actor, guardian.RequestKey)
	encoded, encodeErr := json.Marshal(operation)
	if err != nil || encodeErr != nil || strings.Contains(string(encoded), guardian.GuardianPhone) || strings.Contains(string(encoded), "digest") || strings.Contains(string(encoded), "result") {
		t.Fatal("机构通用操作查询泄漏冻结成员个人字段或摘要")
	}
}

func TestPostgresInstitutionMemberSQLFailureRollsBackBatchAndDoesNotUseCache(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	_, actor, _ := institutionMemberPostgresOrganization(t, service)
	input := CreateOrgMemberInput{Role: identity.RoleStudent, Name: "不得进入候选缓存", Phone: "10000000103", Password: orgTestSecret(t), RequestKey: orgTestSecret(t)}
	beforeRows := institutionMemberPostgresEvidence(t, connection)
	beforeUsers, beforeMembers, beforeAudits := copyValue(service.users), copyValue(service.orgMembers), len(service.audits)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_app_member_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated application member receipt failure'; END $$;CREATE TRIGGER reject_app_member_receipt BEFORE INSERT ON org_operation_requests FOR EACH ROW EXECUTE FUNCTION reject_app_member_receipt()`); err != nil {
		t.Fatal("无法准备隔离应用成员数据库故障")
	}
	created, err := service.CreateOrgMemberContext(ctx, actor, input)
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 503 || created != nil || !reflect.DeepEqual(beforeRows, institutionMemberPostgresEvidence(t, connection)) {
		t.Fatal("真实SQL故障没有回滚成员、凭据、零账户和原回执")
	}
	if !reflect.DeepEqual(beforeUsers, service.users) || !reflect.DeepEqual(beforeMembers, service.orgMembers) || len(service.audits) != beforeAudits || service.dirty {
		t.Fatal("真实SQL故障仍安装了内存成员候选")
	}
	batch := []CreateOrgMemberInput{input, input, input}
	for i := range batch {
		batch[i].Phone = []string{"10000000104", "10000000105", "10000000106"}[i]
		batch[i].Password, batch[i].RequestKey = orgTestSecret(t), orgTestSecret(t)
	}
	result, err := service.ImportOrgMembersContext(ctx, actor, batch)
	if !errors.As(err, &business) || business.Status != 503 || result != nil || !reflect.DeepEqual(beforeRows, institutionMemberPostgresEvidence(t, connection)) {
		t.Fatal("应用成员导入把SQL故障降为行错误或留下部分结果")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_app_member_receipt ON org_operation_requests`); err != nil {
		t.Fatal("隔离成员故障移除失败")
	}
	created, err = service.CreateOrgMemberContext(ctx, actor, input)
	if err != nil || created == nil {
		t.Fatal("已确认回滚后的显式成员重试不可用")
	}
	if _, err := connection.Exec(ctx, `UPDATE org_admins SET status='disabled' WHERE id=$1 AND organization_id=$2`, actor.AdminID, actor.OrganizationID); err != nil {
		t.Fatal("无法准备当前SQL机构权限失效")
	}
	beforeRows = institutionMemberPostgresEvidence(t, connection)
	_, err = service.CreateOrgMemberContext(ctx, actor, input)
	if err == nil || !reflect.DeepEqual(beforeRows, institutionMemberPostgresEvidence(t, connection)) {
		t.Fatal("失效SQL主体仍借缓存角色重放成员命令")
	}
	if _, err := service.OrgMemberCommandResultContext(ctx, actor, input.RequestKey); err == nil {
		t.Fatal("只读原成员结果没有核验当前SQL主体")
	}
}

func TestPostgresInstitutionMemberDisableRestoreRevokesOrdinaryAndTeacherSessions(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	organization, actor, _ := institutionMemberPostgresOrganization(t, service)
	password := orgTestSecret(t)
	teacher, err := service.CreateOrgMemberContext(ctx, actor, CreateOrgMemberInput{Role: identity.RoleTeacher, Name: "双会话撤销教师", Phone: "10000000107", Password: password, RequestKey: orgTestSecret(t)})
	if err != nil {
		t.Fatal("无法准备双会话教师")
	}
	var teacherSession *OrgSession
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		teacherSession, err = service.OrgLoginContext(mutation, OrgLoginInput{OrganizationCode: organization.Code, Username: teacher.User.Phone, Password: password})
		return err
	}); err != nil {
		t.Fatal("真实机构教师会话登记失败")
	}
	var userSession *AuthSession
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		userSession, err = service.LoginContext(mutation, LoginInput{Account: teacher.User.Phone, Password: password})
		return err
	}); err != nil {
		t.Fatal("真实普通教师会话登记失败")
	}
	replica, err := Open(ctx, cfg, service.logger)
	if err != nil {
		t.Fatal("双会话教师第二实例启动失败")
	}
	t.Cleanup(replica.Close)
	if _, err := replica.VerifyOrgTokenContext(ctx, teacherSession.AccessToken); err != nil {
		t.Fatal("第二实例不能核验当前机构教师会话")
	}
	if _, err := replica.VerifyUserTokenContext(ctx, userSession.AccessToken); err != nil {
		t.Fatal("第二实例不能核验当前普通教师会话")
	}
	for _, status := range []string{identity.StatusDisabled, identity.StatusActive} {
		if _, err := service.SetOrgMemberStatusContext(ctx, actor, teacher.Member.ID, identity.OrgMemberStatusInput{Status: status, RequestKey: orgTestSecret(t)}); err != nil {
			t.Fatal("教师真实停用与恢复事务失败")
		}
	}
	if _, err := replica.VerifyOrgTokenContext(ctx, teacherSession.AccessToken); err == nil {
		t.Fatal("成员恢复复活了SQL旧机构教师访问会话")
	}
	if _, err := replica.RefreshOrgSessionContext(ctx, teacherSession.RefreshToken); err == nil {
		t.Fatal("成员恢复复活了SQL旧机构教师刷新会话")
	}
	if _, err := replica.VerifyUserTokenContext(ctx, userSession.AccessToken); err == nil {
		t.Fatal("成员恢复复活了SQL旧普通教师访问会话")
	}
	if _, err := replica.RefreshContext(ctx, userSession.RefreshToken); err == nil {
		t.Fatal("成员恢复复活了SQL旧普通教师刷新会话")
	}
	var sessions, revoked int
	if err := connection.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE revoked_at IS NOT NULL) FROM sessions WHERE user_id=$1 AND principal_kind IN ('user','org_user')`, teacher.User.ID).Scan(&sessions, &revoked); err != nil || sessions != 2 || revoked != sessions {
		t.Fatal("教师停用没有持久撤销所有旧普通和机构会话")
	}
	if _, err := service.CreateOrgClassContext(ctx, actor, CreateClassInput{Name: "管理者会话仍合法", RequestKey: orgTestSecret(t)}); err != nil {
		t.Fatal("教师停用误撤销了机构管理者会话")
	}
	var classCount int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM classes WHERE organization_id=$1`, organization.ID).Scan(&classCount); err != nil || classCount != 1 {
		t.Fatal("管理者恢复后真实班级命令没有提交")
	}
}
