package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func openOrgMemberCommandFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn) {
	t.Helper()
	url, schema, connection := identityDatabaseFixture(t)
	body, _ := identityFixtureBody(t)
	body["works"], body["documents"], body["accounts"] = map[string]any{}, map[string]any{}, map[string]any{}
	now := time.Now().UTC().Truncate(time.Microsecond).Add(123 * time.Nanosecond)
	members := body["orgMembers"].(map[string]*identity.OrgMember)
	members["teacher-member"].ClassIDs, members["student-member"].ClassIDs = []string{"class-a"}, []string{"class-a"}
	members["teacher-member"].CreatedAt = now
	body["classes"] = map[string]*education.ClassGroup{
		"class-a": {ID: "class-a", OrganizationID: "org-a", Name: "成员命令测试班级", TeacherID: "teacher", TeacherName: "隔离身份资料", StudentCount: 1, CourseIDs: []string{}, CreatedAt: now},
		"class-b": {ID: "class-b", OrganizationID: "org-b", Name: "另一机构班级", CourseIDs: []string{}, CreatedAt: now},
	}
	admins := body["orgAdmins"].(map[string]*identity.OrgAdmin)
	admins["foreign-admin"] = &identity.OrgAdmin{ID: "foreign-admin", OrganizationID: "org-b", Username: "foreign-owner", DisplayName: "另一机构管理者", Role: "owner", Status: identity.StatusActive, CreatedAt: now}
	body["orgCredentials"].(map[string]any)["foreign-admin"] = body["orgCredentials"].(map[string]any)["org-admin"]
	sessions := body["sessionsById"].(map[string]*identity.SessionRecord)
	sessions["student-session"] = &identity.SessionRecord{ID: "student-session", Kind: identity.PrincipalUser, UserID: "student", OrganizationID: "org-a", AccessJTI: "student-access", RefreshJTI: "student-refresh", CreatedAt: now, LastActive: now, ExpiresAt: now.Add(time.Hour)}
	sessions["foreign-session"] = &identity.SessionRecord{ID: "foreign-session", Kind: identity.PrincipalOrgAdmin, OrgAdminID: "foreign-admin", OrganizationID: "org-b", AccessJTI: "foreign-admin-access", RefreshJTI: "foreign-admin-refresh", CreatedAt: now, LastActive: now, ExpiresAt: now.Add(time.Hour)}
	first, err := OpenStateStore(context.Background(), url, schema)
	if err != nil {
		t.Fatal("机构成员命令存储打开失败")
	}
	t.Cleanup(first.Close)
	if _, _, err := first.Load(context.Background()); err != nil {
		t.Fatal("机构成员命令初始状态读取失败")
	}
	if err := first.Save(context.Background(), 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("机构成员命令初始数据提交失败")
	}
	second, err := OpenStateStore(context.Background(), url, schema)
	if err != nil {
		t.Fatal("机构成员命令第二存储打开失败")
	}
	t.Cleanup(second.Close)
	if _, _, err := second.Load(context.Background()); err != nil {
		t.Fatal("机构成员第二存储状态读取失败")
	}
	return first, second, connection
}

func orgMemberCommandActor() identity.Actor {
	return identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", Role: "owner", TokenID: "org-session-access", RequestID: "institution-members-test"}
}

func orgMemberCommandInput(t *testing.T, index int) identity.OrgMemberInput {
	t.Helper()
	return identity.OrgMemberInput{Role: identity.RoleStudent, Name: fmt.Sprintf("测试成员%d", index), Phone: fmt.Sprintf("100%08d", index+1000), Password: identityFixturePassword(t), ClassIDs: []string{"class-a"}, RequestKey: fmt.Sprintf("member-original-%d", index)}
}

func orgMemberSQLStatus(t *testing.T, err error, expected int) {
	t.Helper()
	var failure *apperr.Error
	if !errors.As(err, &failure) || failure.Status != expected {
		t.Fatalf("机构成员命令预期HTTP%d，实际错误类别不符", expected)
	}
}

func orgMemberCommandRowCounts(t *testing.T, connection *pgx.Conn) []int {
	t.Helper()
	counts := make([]int, 8)
	if err := connection.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM org_members),(SELECT count(*) FROM point_accounts),(SELECT count(*) FROM point_ledger),(SELECT count(*) FROM identity_login_aliases),(SELECT count(*) FROM class_members),(SELECT count(*) FROM audit_logs),(SELECT count(*) FROM org_operation_requests)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6], &counts[7]); err != nil {
		t.Fatal("无法读取机构成员事务证据")
	}
	return counts
}

func orgMemberCommandSnapshotEvidence(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"users", "org_members", "point_accounts", "point_ledger", "identity_login_aliases", "org_member_classes", "class_members", "classes", "sessions", "audit_logs", "org_operation_requests", "application_state", "application_state_commits"} {
		var digest string
		query := `SELECT encode(sha256(convert_to(COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text,'UTF8')),'hex') FROM ` + pgx.Identifier{table}.Sanitize() + ` r`
		if err := connection.QueryRow(context.Background(), query).Scan(&digest); err != nil {
			t.Fatal("无法核对机构成员SQL事务完整性")
		}
		result[table] = digest
	}
	return result
}

func TestOrgMemberSQLCreationCurrentResourceReplayZeroAccountAndAliases(t *testing.T) {
	first, second, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	actor := orgMemberCommandActor()
	input := orgMemberCommandInput(t, 1)
	input.Role, input.Title = identity.RoleTeacher, "完整教师职务"
	created, err := first.CreateOrgMemberCommand(ctx, actor, input)
	if err != nil || created == nil || created.Member.Title != input.Title || created.Member.OrganizationID != actor.OrganizationID || !created.User.PasswordChangeRequired {
		t.Fatal("直接身份事务创建完整教师失败")
	}
	principal, err := second.FindLogin(ctx, identity.PrincipalOrgUser, input.Phone, "")
	if principal != nil || err != nil {
		t.Fatal("没有机构上下文的教师别名不应返回主体")
	}
	principal, err = second.FindLogin(ctx, "org", input.Phone, "ORG-A")
	if err != nil || principal == nil || principal.User == nil || !identity.VerifyPassword(principal.PasswordHash, input.Password) {
		t.Fatal("机构教师登录别名或原初始密码未提交")
	}
	var balance, held, earned, spent int64
	var ledger, memberships int
	if err := connection.QueryRow(ctx, `SELECT balance,held,lifetime_earned,lifetime_spent,(SELECT count(*) FROM point_ledger WHERE user_id=$1),(SELECT count(*) FROM class_members WHERE user_id=$1) FROM point_accounts WHERE user_id=$1`, created.User.ID).Scan(&balance, &held, &earned, &spent, &ledger, &memberships); err != nil || balance != 0 || held != 0 || earned != 0 || spent != 0 || ledger != 0 || memberships != 1 {
		t.Fatal("机构创建没有初始化零账户或意外发放积分")
	}
	before := orgMemberCommandRowCounts(t, connection)
	replayInput := input
	replayInput.Password = identityFixturePassword(t)
	replayed, err := second.CreateOrgMemberCommand(ctx, actor, replayInput)
	if err != nil || replayed.User.ID != created.User.ID || !reflect.DeepEqual(before, orgMemberCommandRowCounts(t, connection)) {
		t.Fatal("同原请求或更换输入密码重放产生了新记录")
	}
	principal, err = first.FindLogin(ctx, "org", input.Phone, "ORG-A")
	if err != nil || principal == nil || !identity.VerifyPassword(principal.PasswordHash, input.Password) || identity.VerifyPassword(principal.PasswordHash, replayInput.Password) {
		t.Fatal("原请求重放重置了机构成员密码")
	}
	var payload []byte
	if err := connection.QueryRow(ctx, `SELECT payload FROM application_state`).Scan(&payload); err != nil {
		t.Fatal("机构创建原结果无法读取")
	}
	for _, password := range []string{input.Password, replayInput.Password} {
		if strings.Contains(string(payload), password) {
			t.Fatal("明文初始密码进入兼容状态或原回执")
		}
	}
	changed := input
	changed.Title = "不得覆盖原职务"
	_, err = second.CreateOrgMemberCommand(ctx, actor, changed)
	orgMemberSQLStatus(t, err, 409)
	read, err := second.LoadOrgMemberCommandResult(ctx, actor, input.RequestKey)
	if err != nil || read.Member.ID != created.Member.ID {
		t.Fatal("当前主体不能读取原创建资源")
	}
}

func TestOrgMemberSQLStatusGuardianFrozenReplayAndOldSessions(t *testing.T) {
	first, second, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	actor := orgMemberCommandActor()
	disabled := identity.OrgMemberStatusInput{Status: "disabled", ExpectedStatus: "active", RequestKey: "member-disabled-original"}
	original, err := first.SetOrgMemberStatusCommand(ctx, actor, "student-member", disabled)
	if err != nil || original.User.Status != "disabled" || original.Member.Status != "disabled" {
		t.Fatal("直接成员停用未更新完整账号")
	}
	if _, err := second.SetOrgMemberStatusCommand(ctx, actor, "student-member", identity.OrgMemberStatusInput{Status: "active", ExpectedStatus: "disabled", RequestKey: "member-restored-later"}); err != nil {
		t.Fatal("后续成员恢复失败")
	}
	before := orgMemberCommandRowCounts(t, connection)
	replayed, err := second.SetOrgMemberStatusCommand(ctx, actor, "student-member", disabled)
	if err != nil || replayed.Member.Status != "disabled" || !reflect.DeepEqual(before, orgMemberCommandRowCounts(t, connection)) {
		t.Fatal("停用原请求重放未返回冻结原结果")
	}
	var actual, memberStatus string
	if err := connection.QueryRow(ctx, `SELECT u.status,m.status FROM users u JOIN org_members m ON m.user_id=u.id WHERE m.id='student-member'`).Scan(&actual, &memberStatus); err != nil || actual != "active" || memberStatus != "active" {
		t.Fatal("旧停用请求再次覆盖了后续恢复")
	}
	if _, err := second.Authorize(ctx, identity.Claims{Subject: "student", Type: "access", OrganizationID: "org-a", JTI: "student-access", SessionID: "student-session"}); err == nil {
		t.Fatal("成员停用后恢复复活了原普通会话")
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT student_count FROM classes WHERE id='class-a'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("成员停用/恢复没有保持实际班级人数")
	}
	guardian := identity.OrgGuardianInput{GuardianName: "原监护人", GuardianPhone: "10000000009", GuardianRelation: "家长", RequestKey: "member-guardian-original", ExpectedGuardian: &identity.OrgGuardianSnapshot{}}
	firstGuardian, err := first.UpdateOrgMemberGuardianCommand(ctx, actor, "student-member", guardian)
	if err != nil {
		t.Fatal("原监护人命令提交失败")
	}
	newGuardian := guardian
	newGuardian.GuardianName, newGuardian.RequestKey = "后续监护人", "member-guardian-later"
	newGuardian.ExpectedGuardian = &identity.OrgGuardianSnapshot{GuardianName: guardian.GuardianName, GuardianPhone: guardian.GuardianPhone, GuardianRelation: guardian.GuardianRelation}
	if _, err := second.UpdateOrgMemberGuardianCommand(ctx, actor, "student-member", newGuardian); err != nil {
		t.Fatal("后续监护人修改失败")
	}
	recovered, err := second.UpdateOrgMemberGuardianCommand(ctx, actor, "student-member", guardian)
	if err != nil || !reflect.DeepEqual(recovered.Member, firstGuardian.Member) {
		t.Fatal("监护人原请求没有返回冻结资料")
	}
	read, err := first.LoadOrgMemberCommandResult(ctx, actor, guardian.RequestKey)
	if err != nil || read.Member.GuardianName != "原监护人" {
		t.Fatal("只读原监护结果未返回原版本")
	}
	var currentName string
	if err := connection.QueryRow(ctx, `SELECT guardian_name FROM org_members WHERE id='student-member'`).Scan(&currentName); err != nil || currentName != "后续监护人" {
		t.Fatal("旧监护人命令重放改写了新资料")
	}
}

func TestOrgMemberSQLMaximumImportLineFailuresAndAtomicDatabaseRollback(t *testing.T) {
	first, _, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	actor := orgMemberCommandActor()
	rows := make([]identity.OrgMemberInput, 100)
	for i := range rows {
		rows[i] = orgMemberCommandInput(t, i+100)
	}
	rows[4].Role = "invalid"
	result, err := first.ImportOrgMembersCommand(ctx, actor, rows)
	if err != nil || len(result.Created) != 99 || len(result.Failed) != 1 || !strings.HasPrefix(result.Failed[0], "第 5 行：") {
		t.Fatal("100行导入或原错误行号未保留")
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT student_count FROM classes WHERE id='class-a'`).Scan(&count); err != nil || count != 100 {
		t.Fatal("多行同班级补丁丢失实际人数")
	}
	before := orgMemberCommandRowCounts(t, connection)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_member_import_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated member import receipt failure'; END $$;
 CREATE TRIGGER fail_member_import_receipt BEFORE INSERT ON org_operation_requests FOR EACH ROW WHEN (NEW.request_key='member-fault-third-row') EXECUTE FUNCTION fail_member_import_receipt()`); err != nil {
		t.Fatal("无法注入机构成员批量回执失败")
	}
	batch := []identity.OrgMemberInput{orgMemberCommandInput(t, 900), orgMemberCommandInput(t, 901), orgMemberCommandInput(t, 902)}
	batch[2].RequestKey = "member-fault-third-row"
	result, err = first.ImportOrgMembersCommand(ctx, actor, batch)
	if err == nil || result != nil || !reflect.DeepEqual(before, orgMemberCommandRowCounts(t, connection)) {
		t.Fatal("数据库故障未整体回滚先前成功行、零账户或审计")
	}
}

func TestOrgMemberSQLCurrentTenantAuthorityAndConcurrentOriginalRequest(t *testing.T) {
	first, second, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	input := orgMemberCommandInput(t, 10)
	foreign := input
	foreign.ClassIDs = []string{"class-b"}
	_, err := first.CreateOrgMemberCommand(ctx, orgMemberCommandActor(), foreign)
	orgMemberSQLStatus(t, err, 400)
	_, err = first.CreateOrgMemberCommand(ctx, identity.Actor{UserID: "teacher", OrganizationID: "org-a", Role: "owner", TokenID: "teacher-session-access"}, input)
	orgMemberSQLStatus(t, err, 403)
	_, err = first.SetOrgMemberStatusCommand(ctx, identity.Actor{AdminID: "foreign-admin", OrganizationID: "org-b", Role: "owner", TokenID: "foreign-admin-access"}, "student-member", identity.OrgMemberStatusInput{Status: "disabled"})
	orgMemberSQLStatus(t, err, 404)
	var group sync.WaitGroup
	type outcome struct {
		member *identity.MemberProfile
		err    error
	}
	outcomes := make(chan outcome, 2)
	for _, store := range []*StateStore{first, second} {
		group.Add(1)
		go func(store *StateStore) {
			defer group.Done()
			member, err := store.CreateOrgMemberCommand(ctx, orgMemberCommandActor(), input)
			outcomes <- outcome{member, err}
		}(store)
	}
	group.Wait()
	close(outcomes)
	var id string
	for result := range outcomes {
		if result.err != nil || result.member == nil || id != "" && id != result.member.Member.ID {
			t.Fatal("两个实例原请求未返回同一成员")
		}
		id = result.member.Member.ID
	}
	if _, err := connection.Exec(ctx, `UPDATE org_admins SET status='disabled' WHERE id='org-admin'`); err != nil {
		t.Fatal("无法准备当前机构权限变更")
	}
	if _, err := first.CreateOrgMemberCommand(ctx, orgMemberCommandActor(), input); err == nil {
		t.Fatal("原请求没有重新验证当前操作者")
	}
}

func TestOrgMemberSQLLostCommitReplyRecoversAuthoritativeOriginalResource(t *testing.T) {
	first, _, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal("无法读取隔离成员回执schema")
	}
	fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, false)
	input := orgMemberCommandInput(t, 22)
	armed.Store(true)
	_, err := fault.CreateOrgMemberCommand(ctx, orgMemberCommandActor(), input)
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) {
		t.Fatal("成员COMMIT回复丢失没有保留未知状态")
	}
	created, err := first.LoadOrgMemberCommandResult(ctx, orgMemberCommandActor(), input.RequestKey)
	if err != nil || created == nil {
		t.Fatal("第二实例没有读到原已提交成员")
	}
	if _, err := first.UpdateOrgMemberGuardianCommand(ctx, orgMemberCommandActor(), created.Member.ID, identity.OrgGuardianInput{GuardianName: "后续已更新家长", GuardianPhone: "10000000009", GuardianRelation: "家长", RequestKey: "member-later-guardian"}); err != nil {
		t.Fatal("后续原成员资料更新失败")
	}
	resolution, err := fault.ResolvePendingCommit(ctx)
	if err != nil || !resolution.Known || !resolution.Committed {
		t.Fatal("原成员事务无法在后续更新之后确认")
	}
	before := orgMemberCommandRowCounts(t, connection)
	replay, err := fault.CreateOrgMemberCommand(ctx, orgMemberCommandActor(), input)
	if err != nil || replay.Member.GuardianName != "后续已更新家长" || !reflect.DeepEqual(before, orgMemberCommandRowCounts(t, connection)) {
		t.Fatal("确认原创建后没有返回当前权威原资源或重复施加创建")
	}
	var body []byte
	if err := connection.QueryRow(ctx, `SELECT result FROM org_operation_requests WHERE request_key='member-later-guardian'`).Scan(&body); err != nil || !json.Valid(body) {
		t.Fatal("后续冻结原结果未进入持久回执")
	}
}

func TestOrgMemberSQLRollbackEveryCreationStatusAndGuardianWriteStep(t *testing.T) {
	store, _, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	actor := orgMemberCommandActor()
	for _, operation := range []struct {
		kind   string
		tables []string
	}{
		{"create", []string{"users", "point_accounts", "org_members", "org_member_classes", "class_members", "identity_login_aliases", "classes", "audit_logs", "org_operation_requests", "application_state", "application_state_commits"}},
		{"status", []string{"users", "org_members", "sessions", "classes", "audit_logs", "org_operation_requests", "application_state", "application_state_commits"}},
		{"guardian", []string{"org_members", "audit_logs", "org_operation_requests", "application_state", "application_state_commits"}},
	} {
		for index, table := range operation.tables {
			t.Run(operation.kind+"/"+table, func(t *testing.T) {
				before := orgMemberCommandSnapshotEvidence(t, connection)
				if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_member_command_step() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated member command write step failure'; END $$;CREATE TRIGGER reject_member_command_step BEFORE INSERT OR UPDATE ON `+pgx.Identifier{table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION reject_member_command_step()`); err != nil {
					t.Fatal("无法准备隔离成员写步骤故障")
				}
				var err error
				switch operation.kind {
				case "create":
					_, err = store.CreateOrgMemberCommand(ctx, actor, orgMemberCommandInput(t, index+3000))
				case "status":
					_, err = store.SetOrgMemberStatusCommand(ctx, actor, "student-member", identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: identityFixturePassword(t)})
				default:
					_, err = store.UpdateOrgMemberGuardianCommand(ctx, actor, "student-member", identity.OrgGuardianInput{GuardianName: "必须回滚的家长", GuardianPhone: "10000000031", GuardianRelation: "parent", ExpectedGuardian: &identity.OrgGuardianSnapshot{}, RequestKey: identityFixturePassword(t)})
				}
				if err == nil || !reflect.DeepEqual(before, orgMemberCommandSnapshotEvidence(t, connection)) {
					t.Fatal("成员写步骤故障留下部分领域记录、撤销、审计或回执")
				}
				if _, err := connection.Exec(ctx, `DROP TRIGGER reject_member_command_step ON `+pgx.Identifier{table}.Sanitize()+`;DROP FUNCTION reject_member_command_step()`); err != nil {
					t.Fatal("隔离成员步骤故障无法移除")
				}
			})
		}
	}
}

func TestOrgMemberSQLKeepsOriginalTimesTeacherClassUnionAndCompatibleReceiptEvidence(t *testing.T) {
	store, replica, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	actor := orgMemberCommandActor()
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal("无法读取原成员兼容证据")
	}
	var body map[string]json.RawMessage
	var members map[string]*identity.OrgMember
	var classes map[string]*education.ClassGroup
	if json.Unmarshal(payload, &body) != nil || json.Unmarshal(body["orgMembers"], &members) != nil || json.Unmarshal(body["classes"], &classes) != nil {
		t.Fatal("原成员或班级证据无法解码")
	}
	originalTime := members["teacher-member"].CreatedAt
	if originalTime.Nanosecond()%1000 != 123 {
		t.Fatal("原成员测试没有纳秒时间证据")
	}
	members["teacher-member"].ClassIDs = append(members["teacher-member"].ClassIDs, "class-linked")
	classes["class-linked"] = &education.ClassGroup{ID: "class-linked", OrganizationID: "org-a", Name: "成员关联任课班级", CourseIDs: []string{}, CreatedAt: originalTime}
	classes["class-owned"] = &education.ClassGroup{ID: "class-owned", OrganizationID: "org-a", Name: "班级教师归属任课班级", TeacherID: "teacher", TeacherName: "隔离身份资料", CourseIDs: []string{}, CreatedAt: originalTime}
	body["orgMembers"], err = json.Marshal(members)
	if err != nil {
		t.Fatal("原成员关联证据无法编码")
	}
	body["classes"], err = json.Marshal(classes)
	if err != nil {
		t.Fatal("原班级关联证据无法编码")
	}
	payload, err = json.Marshal(body)
	if err != nil || store.Save(ctx, 1, payload) != nil {
		t.Fatal("原成员任课关联预置无法提交")
	}
	input := orgMemberCommandInput(t, 4100)
	created, err := store.CreateOrgMemberCommand(ctx, actor, input)
	if err != nil {
		t.Fatal("原任课关联下的直接学生创建失败")
	}
	original := identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: identityFixturePassword(t)}
	if _, err := store.SetOrgMemberStatusCommand(ctx, actor, "teacher-member", original); err != nil {
		t.Fatal("原任课教师停用失败")
	}
	if _, err := store.SetOrgMemberStatusCommand(ctx, actor, "teacher-member", identity.OrgMemberStatusInput{Status: identity.StatusActive, ExpectedStatus: identity.StatusDisabled, RequestKey: identityFixturePassword(t)}); err != nil {
		t.Fatal("原任课教师恢复失败")
	}
	guardian := identity.OrgGuardianInput{GuardianName: "兼容原监护人", GuardianPhone: "10000000032", GuardianRelation: "parent", ExpectedGuardian: &identity.OrgGuardianSnapshot{}, RequestKey: identityFixturePassword(t)}
	if _, err := store.UpdateOrgMemberGuardianCommand(ctx, actor, created.Member.ID, guardian); err != nil {
		t.Fatal("原监护人兼容回执提交失败")
	}
	current, err := replica.ListOrganizationMembers(ctx, actor, identity.RoleTeacher, "")
	if err != nil || len(current) != 1 || !current[0].Member.CreatedAt.Equal(originalTime) || !reflect.DeepEqual(current[0].Member.ClassIDs, []string{"class-a", "class-linked"}) {
		t.Fatal("直接成员变更丢失原纳秒时间或成员任课关联")
	}
	if err := replica.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalOrgAdmin, actor.AdminID, actor.OrganizationID); err != nil {
			return err
		}
		ids, err := orgTeacherClassIDs(ctx, tx, actor.OrganizationID, &current[0].Member)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(ids, []string{"class-a", "class-linked", "class-owned"}) {
			t.Error("教师任课没有保留TeacherID与成员班级关联的并集")
		}
		return nil
	}); err != nil {
		t.Fatal("当前SQL教师任课关联无法核对")
	}
	_, payload, err = store.Load(ctx)
	if err != nil || store.Save(ctx, 1, payload) != nil {
		t.Fatal("成员直接补丁或冻结回执阻断兼容快照后续提交")
	}
	read, err := replica.LoadOrgMemberCommandResult(ctx, actor, guardian.RequestKey)
	if err != nil || read.Member.GuardianName != guardian.GuardianName || !read.User.CreatedAt.Equal(created.User.CreatedAt) {
		t.Fatal("兼容提交后原成员回执或创建时间发生变化")
	}
	if _, err := connection.Exec(ctx, `UPDATE org_operation_requests SET result=jsonb_set(result,'{member,guardianName}','"不得替换原证据"'::jsonb) WHERE organization_id=$1 AND actor_id=$2 AND request_key=$3`, actor.OrganizationID, actor.AdminID, guardian.RequestKey); err == nil {
		t.Fatal("原成员冻结回执可以被普通SQL更新替换")
	}
}

func TestOrgMemberSQLOriginalCreationRejectsCorruptedReceiptOwnership(t *testing.T) {
	store, replica, connection := openOrgMemberCommandFixture(t)
	ctx := context.Background()
	actor, input := orgMemberCommandActor(), orgMemberCommandInput(t, 5100)
	created, err := store.CreateOrgMemberCommand(ctx, actor, input)
	if err != nil || created == nil {
		t.Fatal("无法准备原成员归属核对")
	}
	read, err := replica.LoadOrgMemberCommandResult(ctx, actor, input.RequestKey)
	if err != nil || read == nil || read.User.ID != created.User.ID {
		t.Fatal("合法原成员归属不可读")
	}
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_") {
		t.Fatal("拒绝在非隔离schema模拟原回执证据损坏")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE org_operation_requests DISABLE TRIGGER USER`); err != nil {
		t.Fatal("无法准备隔离原回执证据损坏")
	}
	defer func() {
		if _, err := connection.Exec(ctx, `ALTER TABLE org_operation_requests ENABLE TRIGGER USER`); err != nil {
			t.Error("隔离原回执保护无法恢复")
		}
	}()
	if _, err := connection.Exec(ctx, `UPDATE org_operation_requests SET user_id='teacher' WHERE organization_id=$1 AND actor_id=$2 AND request_key=$3`, actor.OrganizationID, actor.AdminID, input.RequestKey); err != nil {
		t.Fatal("隔离原回执错误归属无法写入")
	}
	before := orgMemberCommandSnapshotEvidence(t, connection)
	if result, err := replica.LoadOrgMemberCommandResult(ctx, actor, input.RequestKey); err == nil || result != nil {
		t.Fatal("只读原成员结果接受了与原资源不符的用户归属")
	}
	if result, err := store.CreateOrgMemberCommand(ctx, actor, input); err == nil || result != nil {
		t.Fatal("原成员创建重放接受了与原资源不符的用户归属")
	}
	if !reflect.DeepEqual(before, orgMemberCommandSnapshotEvidence(t, connection)) {
		t.Fatal("原成员归属拒绝留下重放、审计或兼容写入")
	}
}
