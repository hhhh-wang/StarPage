package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type institutionMemberRequestContextKey struct{}

type institutionMemberRepositoryProbe struct {
	identity.Repository
	call func(context.Context, identity.Actor, string, string, any) (*identity.MemberProfile, error)
}

func (p *institutionMemberRepositoryProbe) CreateOrgMemberCommand(ctx context.Context, actor identity.Actor, input identity.OrgMemberInput) (*identity.MemberProfile, error) {
	return p.call(ctx, actor, "create", "", input)
}

func (p *institutionMemberRepositoryProbe) ImportOrgMembersCommand(ctx context.Context, actor identity.Actor, input []identity.OrgMemberInput) (*identity.OrgMemberImportResult, error) {
	value, err := p.call(ctx, actor, "import", "", input)
	if err != nil {
		return nil, err
	}
	return &identity.OrgMemberImportResult{Created: []identity.MemberProfile{*value}, Failed: []string{}}, nil
}

func (p *institutionMemberRepositoryProbe) SetOrgMemberStatusCommand(ctx context.Context, actor identity.Actor, id string, input identity.OrgMemberStatusInput) (*identity.MemberProfile, error) {
	return p.call(ctx, actor, "status", id, input)
}

func (p *institutionMemberRepositoryProbe) UpdateOrgMemberGuardianCommand(ctx context.Context, actor identity.Actor, id string, input identity.OrgGuardianInput) (*identity.MemberProfile, error) {
	return p.call(ctx, actor, "guardian", id, input)
}

func (p *institutionMemberRepositoryProbe) LoadOrgMemberCommandResult(ctx context.Context, actor identity.Actor, key string) (*identity.MemberProfile, error) {
	return p.call(ctx, actor, "result", key, nil)
}

func institutionMemberProbeCommand(ctx context.Context, service *Service, actor identity.Actor, kind string, input identity.OrgMemberInput) error {
	switch kind {
	case "create":
		_, err := service.CreateOrgMemberContext(ctx, actor, input)
		return err
	case "import":
		_, err := service.ImportOrgMembersContext(ctx, actor, []CreateOrgMemberInput{input})
		return err
	case "status":
		_, err := service.SetOrgMemberStatusContext(ctx, actor, "member-test", identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: input.RequestKey})
		return err
	case "guardian":
		_, err := service.UpdateOrgMemberGuardianContext(ctx, actor, "member-test", UpdateOrgGuardianInput{GuardianName: "隔离原家长", GuardianPhone: "10000000021", ExpectedGuardian: &identity.OrgGuardianSnapshot{}, RequestKey: input.RequestKey})
		return err
	default:
		_, err := service.OrgMemberCommandResultContext(ctx, actor, input.RequestKey)
		return err
	}
}

func TestInstitutionMemberCommandBorrowsRequestContextAndDoesNotSaveAggregate(t *testing.T) {
	service, actor := orgConsoleFixture(t)
	snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
	service.stateStore = snapshot
	actor.TokenID, actor.RequestID = orgTestSecret(t), orgTestSecret(t)
	input := identity.OrgMemberInput{Role: identity.RoleStudent, Name: "请求上下文测试成员", Phone: "10000000020", Password: orgTestSecret(t), RequestKey: orgTestSecret(t)}
	profile := identity.MemberProfile{Member: identity.OrgMember{ID: "current-sql-member", OrganizationID: actor.OrganizationID, UserID: "current-sql-user", Role: identity.RoleStudent, Status: identity.StatusActive}, User: identity.User{ID: "current-sql-user", OrganizationID: actor.OrganizationID, Role: identity.RoleStudent, Status: identity.StatusActive}}
	requestContext := context.WithValue(context.Background(), institutionMemberRequestContextKey{}, actor.RequestID)
	mutation, release, err := service.BeginStateMutationContext(requestContext)
	if err != nil {
		t.Fatal("不能准备成员请求写入口")
	}
	defer release()
	calls := []string{}
	service.identityStore = &institutionMemberRepositoryProbe{call: func(ctx context.Context, current identity.Actor, kind, target string, value any) (*identity.MemberProfile, error) {
		calls = append(calls, kind)
		if ctx != mutation || ctx.Value(institutionMemberRequestContextKey{}) != actor.RequestID || current != actor {
			t.Error("成员命令丢失当次上下文、会话或审计主体")
		}
		if (kind == "status" || kind == "guardian") && target != "member-test" || kind == "result" && target != input.RequestKey {
			t.Error("成员命令丢失当次目标或原请求标识")
		}
		switch kind {
		case "create":
			if !reflect.DeepEqual(value, input) {
				t.Error("成员创建字段没有原样传递给身份命令")
			}
		case "import":
			if !reflect.DeepEqual(value, []identity.OrgMemberInput{input}) {
				t.Error("成员导入行没有原样传递给身份命令")
			}
		}
		result := copyValue(profile)
		return &result, nil
	}}
	before := copyValue(service.users)
	waitContext, cancel := context.WithTimeout(requestContext, 20*time.Millisecond)
	defer cancel()
	if err := institutionMemberProbeCommand(waitContext, service, actor, "create", input); !errors.Is(err, context.DeadlineExceeded) || len(calls) != 0 {
		t.Fatal("等待成员写入口没有响应取消或取消后仍调用了仓储")
	}
	for _, kind := range []string{"create", "import", "status", "guardian", "result"} {
		if err := institutionMemberProbeCommand(mutation, service, actor, kind, input); err != nil {
			t.Fatal("成员命令重入当前请求写锁或没有采用直接仓储")
		}
	}
	if !reflect.DeepEqual(calls, []string{"create", "import", "status", "guardian", "result"}) || !reflect.DeepEqual(before, service.users) {
		t.Fatal("直接仓储命令重复执行或把返回结果安装成缓存候选")
	}
	if err := service.PersistStateMutation(mutation); err != nil || snapshot.saves != 0 {
		t.Fatal("成员直接命令之后又提交了整站快照")
	}
}

func TestInstitutionMemberRepositoryFailureNeverFallsBackOrLeaksCredentials(t *testing.T) {
	for _, kind := range []string{"create", "import", "status", "guardian", "result"} {
		t.Run(kind, func(t *testing.T) {
			service, actor := orgConsoleFixture(t)
			canary := orgTestSecret(t)
			input := identity.OrgMemberInput{Role: identity.RoleStudent, Name: "失败不得进入缓存", Phone: "10000000022", Password: orgTestSecret(t), RequestKey: orgTestSecret(t)}
			calls := 0
			service.identityStore = &institutionMemberRepositoryProbe{call: func(context.Context, identity.Actor, string, string, any) (*identity.MemberProfile, error) {
				calls++
				return nil, errors.New("isolated repository interruption " + canary)
			}}
			beforeUsers, beforeMembers, beforeAudits := copyValue(service.users), copyValue(service.orgMembers), len(service.audits)
			err := institutionMemberProbeCommand(context.Background(), service, actor, kind, input)
			var business *apperr.Error
			if !errors.As(err, &business) || business.Status != 503 || calls != 1 || strings.Contains(business.Message, canary) || strings.Contains(business.Message, input.Password) {
				t.Fatal("仓储故障没有安全返回不可用错误")
			}
			if !reflect.DeepEqual(beforeUsers, service.users) || !reflect.DeepEqual(beforeMembers, service.orgMembers) || len(service.audits) != beforeAudits || service.dirty {
				t.Fatal("真实仓储故障回退到进程内成员写入或审计")
			}
		})
	}
}

func TestInstitutionMemberUnknownCommitBlocksWritesAndAllowsOriginalResultQuery(t *testing.T) {
	service, actor := orgConsoleFixture(t)
	snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service)}}
	service.stateStore = snapshot
	input := identity.OrgMemberInput{Role: identity.RoleStudent, Name: "未知提交成员", Phone: "10000000023", Password: orgTestSecret(t), RequestKey: orgTestSecret(t)}
	writes, reads := 0, 0
	service.identityStore = &institutionMemberRepositoryProbe{call: func(_ context.Context, current identity.Actor, kind, target string, _ any) (*identity.MemberProfile, error) {
		if kind == "result" {
			reads++
			if current != actor || target != input.RequestKey {
				t.Error("未知提交查询没有保留原请求范围")
			}
			return &identity.MemberProfile{Member: identity.OrgMember{ID: "committed-original-member", OrganizationID: actor.OrganizationID, UserID: "committed-original-user"}, User: identity.User{ID: "committed-original-user", OrganizationID: actor.OrganizationID}}, nil
		}
		writes++
		return nil, &database.StateCommitUnconfirmedError{Cause: errors.New("isolated member commit response loss")}
	}}
	mutation, release, err := service.BeginStateMutationContext(context.Background())
	if err != nil {
		t.Fatal("不能准备未知提交请求写入口")
	}
	defer release()
	for i := 0; i < 2; i++ {
		err := institutionMemberProbeCommand(mutation, service, actor, "create", input)
		var business *apperr.Error
		if !errors.As(err, &business) || business.Code != 1504 || !service.stateCommitUnconfirmed {
			t.Fatal("未知成员提交没有阻断重复写入")
		}
	}
	result, err := service.OrgMemberCommandResultContext(mutation, actor, input.RequestKey)
	if err != nil || result == nil || result.Member.ID != "committed-original-member" || writes != 1 || reads != 1 {
		t.Fatal("未知成员提交不能只读核对原结果或自动重发了命令")
	}
	if err := service.PersistStateMutation(mutation); err != nil || snapshot.saves != 0 {
		t.Fatal("未知成员直接命令被整站快照重放")
	}
}

func TestInstitutionMemberMemoryFrozenResultsSurviveSnapshotAndCurrentAuthority(t *testing.T) {
	service, actor := orgConsoleFixture(t)
	ctx := context.Background()
	input := CreateOrgMemberInput{Role: identity.RoleStudent, Name: "冻结原结果学生", Phone: "10000000024", Password: orgTestSecret(t), ClassIDs: []string{"class-test"}, RequestKey: orgTestSecret(t)}
	student, err := service.CreateOrgMemberContext(ctx, actor, input)
	if err != nil || student == nil {
		t.Fatal("无法准备内存成员原结果")
	}
	originalStatus := identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: orgTestSecret(t)}
	disabled, err := service.SetOrgMemberStatusContext(ctx, actor, student.Member.ID, originalStatus)
	if err != nil || disabled == nil {
		t.Fatal("内存成员停用原请求失败")
	}
	if _, err := service.SetOrgMemberStatusContext(ctx, actor, student.Member.ID, identity.OrgMemberStatusInput{Status: identity.StatusActive, ExpectedStatus: identity.StatusDisabled, RequestKey: orgTestSecret(t)}); err != nil {
		t.Fatal("内存成员后续恢复失败")
	}
	guardian := UpdateOrgGuardianInput{GuardianName: "原家长", GuardianPhone: "10000000025", GuardianRelation: "parent", ExpectedGuardian: &identity.OrgGuardianSnapshot{}, RequestKey: orgTestSecret(t)}
	originalGuardian, err := service.UpdateOrgMemberGuardianContext(ctx, actor, student.Member.ID, guardian)
	if err != nil {
		t.Fatal("内存监护资料原请求失败")
	}
	later := guardian
	later.GuardianName, later.RequestKey = "后续家长", orgTestSecret(t)
	later.ExpectedGuardian = &identity.OrgGuardianSnapshot{GuardianName: guardian.GuardianName, GuardianPhone: guardian.GuardianPhone, GuardianRelation: guardian.GuardianRelation}
	if _, err := service.UpdateOrgMemberGuardianContext(ctx, actor, student.Member.ID, later); err != nil {
		t.Fatal("内存监护资料后续请求失败")
	}
	state, _, _ := service.snapshotLocked()
	body, err := json.Marshal(state)
	if err != nil || strings.Contains(string(body), input.Password) {
		t.Fatal("成员原结果快照泄漏初始密码或无法编码")
	}
	var restored persistedState
	if err := json.Unmarshal(body, &restored); err != nil {
		t.Fatal("成员原结果快照无法恢复")
	}
	replica, _ := orgConsoleFixture(t)
	if err := replica.applyPersistedStateMode(restored, false); err != nil {
		t.Fatal("成员原结果快照未恢复到另一实例")
	}
	beforeAudits, beforeRevision := len(replica.audits), replica.stateRev
	replayed, err := replica.SetOrgMemberStatusContext(ctx, actor, student.Member.ID, originalStatus)
	if err != nil || !reflect.DeepEqual(replayed, disabled) {
		t.Fatal("恢复后的停用重放没有返回原冻结状态")
	}
	replayed, err = replica.UpdateOrgMemberGuardianContext(ctx, actor, student.Member.ID, guardian)
	if err != nil || !reflect.DeepEqual(replayed, originalGuardian) {
		t.Fatal("恢复后的监护重放没有返回原冻结资料")
	}
	for key, expected := range map[string]*OrgMemberView{originalStatus.RequestKey: disabled, guardian.RequestKey: originalGuardian} {
		read, err := replica.OrgMemberCommandResultContext(ctx, actor, key)
		if err != nil || !reflect.DeepEqual(read, expected) {
			t.Fatal("只读成员原结果查询没有返回持久冻结版本")
		}
	}
	current := replica.orgMembers[student.Member.ID]
	if current.Status != identity.StatusActive || current.GuardianName != later.GuardianName || len(replica.audits) != beforeAudits || replica.stateRev != beforeRevision {
		t.Fatal("原结果重放覆盖后续成员状态、资料或重复审计")
	}
	replica.orgAdmins[actor.AdminID].Status = identity.StatusDisabled
	if _, err := replica.OrgMemberCommandResultContext(ctx, actor, guardian.RequestKey); err == nil {
		t.Fatal("原结果查询信任了已失效的机构角色")
	}
}

func TestInstitutionMemberMemoryDisableRestoreNeverRevivesSessionsOrLogoutActor(t *testing.T) {
	service, actor := orgConsoleFixture(t)
	service.userTokens = identity.NewTokenManager(orgTestSecret(t), time.Hour, 24*time.Hour)
	ctx := context.Background()
	teacher, err := service.CreateOrgMemberContext(ctx, actor, CreateOrgMemberInput{Role: identity.RoleTeacher, Name: "会话撤销教师", Phone: "10000000026", Password: orgTestSecret(t), RequestKey: orgTestSecret(t)})
	if err != nil {
		t.Fatal("无法准备会话撤销教师")
	}
	service.mu.Lock()
	ownerTokens, ownerErr := service.issuePrincipalSessionLocked(identity.PrincipalOrgAdmin, actor.AdminID, "org_admin", actor.OrganizationID, 0, sessionMeta{})
	teacherTokens, teacherErr := service.issuePrincipalSessionLocked(identity.PrincipalOrgUser, teacher.User.ID, identity.RoleTeacher, actor.OrganizationID, 0, sessionMeta{})
	userTokens := service.issueUserSessionLocked(service.users[teacher.User.ID], sessionMeta{})
	foreignTokens := service.issueUserSessionLocked(service.users["other-test"], sessionMeta{})
	service.mu.Unlock()
	if ownerErr != nil || teacherErr != nil || userTokens.AccessToken == "" || foreignTokens.AccessToken == "" {
		t.Fatal("无法准备登记的普通与机构会话")
	}
	actor, err = service.VerifyOrgTokenContext(ctx, ownerTokens.AccessToken)
	if err != nil {
		t.Fatal("已登记机构管理者会话不可用")
	}
	if _, err := service.VerifyOrgTokenContext(ctx, teacherTokens.AccessToken); err != nil {
		t.Fatal("已登记教师会话不可用")
	}
	if _, err := service.VerifyUserToken(userTokens.AccessToken); err != nil {
		t.Fatal("已登记普通用户会话不可用")
	}
	original := identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: orgTestSecret(t)}
	if _, err := service.SetOrgMemberStatusContext(ctx, actor, teacher.Member.ID, original); err != nil {
		t.Fatal("会话撤销教师停用失败")
	}
	if _, err := service.SetOrgMemberStatusContext(ctx, actor, teacher.Member.ID, identity.OrgMemberStatusInput{Status: identity.StatusActive, ExpectedStatus: identity.StatusDisabled, RequestKey: orgTestSecret(t)}); err != nil {
		t.Fatal("会话撤销教师恢复失败")
	}
	if _, err := service.VerifyOrgTokenContext(ctx, teacherTokens.AccessToken); err == nil {
		t.Fatal("成员恢复复活了旧机构教师访问令牌")
	}
	if _, err := service.RefreshOrgSessionContext(ctx, teacherTokens.RefreshToken); err == nil {
		t.Fatal("成员恢复复活了旧机构教师刷新令牌")
	}
	if _, err := service.VerifyUserToken(userTokens.AccessToken); err == nil {
		t.Fatal("成员恢复复活了旧普通用户访问令牌")
	}
	if _, err := service.RefreshContext(ctx, userTokens.RefreshToken); err == nil {
		t.Fatal("成员恢复复活了旧普通用户刷新令牌")
	}
	for _, record := range service.sessionsByID {
		if record.UserID == teacher.User.ID && (record.PrincipalKind() == identity.PrincipalUser || record.PrincipalKind() == identity.PrincipalOrgUser) {
			if record.RevokedAt == nil || service.revokedTokens[record.AccessJTI].IsZero() || service.revokedTokens[record.RefreshJTI].IsZero() {
				t.Fatal("停用没有同时撤销该成员访问和刷新记录")
			}
		}
	}
	if _, err := service.VerifyUserToken(foreignTokens.AccessToken); err != nil {
		t.Fatal("成员停用误撤销其他用户会话")
	}
	if err := service.LogoutOrg(actor, ownerTokens.RefreshToken); err != nil {
		t.Fatal("机构管理者退出失败")
	}
	if _, err := service.SetOrgMemberStatusContext(ctx, actor, teacher.Member.ID, original); err == nil {
		t.Fatal("已退出管理者Actor仍可重放成员原命令")
	}
	if _, err := service.OrgMemberCommandResultContext(ctx, actor, original.RequestKey); err == nil {
		t.Fatal("已退出管理者Actor仍可读取原成员结果")
	}
}
