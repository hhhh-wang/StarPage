package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/jackc/pgx/v5"
)

func institutionMemberHTTPRequest(t *testing.T, fixture *cmsHTTPFixture, method, path, token string, body any, expected int, requestID string) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal("成员HTTP请求无法编码")
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", requestID)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, request)
	if response.Code != expected {
		t.Fatalf("成员HTTP %s 状态%d，预期%d", method, response.Code, expected)
	}
	if response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("成员HTTP %s 缺少私有无缓存响应头", path)
	}
	var envelope struct {
		Code      int    `json:"code"`
		RequestID string `json:"requestId"`
	}
	if json.Unmarshal(response.Body.Bytes(), &envelope) != nil || envelope.RequestID != requestID || expected >= 400 && envelope.Code == 0 || expected < 400 && envelope.Code != 0 {
		t.Fatal("成员HTTP响应缺少合法业务码或当前请求追踪标识")
	}
	return response
}

func institutionMemberHTTPOrganization(t *testing.T, fixture *cmsHTTPFixture) (identity.Organization, app.OrgSession) {
	t.Helper()
	ctx := context.Background()
	var root identity.Actor
	for _, value := range fixture.service.AdminAccounts() {
		if value.Admin.Role == "super_admin" && value.Admin.Status == identity.StatusActive {
			root = identity.Actor{AdminID: value.Admin.ID, Role: value.Admin.Role}
			break
		}
	}
	if root.AdminID == "" {
		t.Fatal("隔离机构HTTP夹具缺少已绑定的平台管理员")
	}
	password, username := postgresHTTPSecret(t), "member_"+postgresHTTPSecret(t)[:12]
	var organization *identity.Organization
	if err := func() error {
		release, err := fixture.service.BeginStateMutation(ctx)
		if err != nil {
			return err
		}
		defer release()
		organization, err = fixture.service.CreateAdminOrganization(root, app.AdminOrganizationInput{Name: "隔离成员HTTP机构", Code: "HTTP_" + strings.ToUpper(postgresHTTPSecret(t)[:12]), AdminUsername: username, AdminPassword: password})
		if err != nil {
			return err
		}
		return fixture.service.Persist(ctx)
	}(); err != nil || organization == nil {
		t.Fatal("隔离成员HTTP机构无法合法提交")
	}
	response := institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{OrganizationCode: organization.Code, Username: username, Password: password}, http.StatusOK, postgresHTTPSecret(t))
	session := cmsHTTPData[app.OrgSession](t, response)
	if session.Organization.ID != organization.ID || session.AccessToken == "" {
		t.Fatal("隔离机构HTTP登录没有登记正确主体")
	}
	return *organization, session
}

func institutionMemberHTTPCommitEvidence(t *testing.T, connection *pgx.Conn) [4]int64 {
	t.Helper()
	var result [4]int64
	if err := connection.QueryRow(context.Background(), `SELECT state_revision,(SELECT count(*) FROM application_state_commits),(SELECT count(*) FROM audit_logs),(SELECT count(*) FROM org_operation_requests) FROM application_state`).Scan(&result[0], &result[1], &result[2], &result[3]); err != nil {
		t.Fatal("无法读取隔离成员HTTP提交证据")
	}
	return result
}

func institutionMemberHTTPRowEvidence(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"users", "org_members", "point_accounts", "point_ledger", "identity_login_aliases", "org_member_classes", "class_members", "classes", "sessions", "audit_logs", "org_operation_requests", "application_state", "application_state_commits"} {
		var digest string
		query := `SELECT encode(sha256(convert_to(COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text,'UTF8')),'hex') FROM ` + pgx.Identifier{table}.Sanitize() + ` r`
		if err := connection.QueryRow(context.Background(), query).Scan(&digest); err != nil {
			t.Fatal("无法读取隔离成员HTTP事务证据")
		}
		result[table] = digest
	}
	return result
}

func TestPostgresHTTPInstitutionMemberFrozenCommandsTenantBoundariesAndSingleCommit(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	organization, session := institutionMemberHTTPOrganization(t, first)
	foreignOrganization, foreignSession := institutionMemberHTTPOrganization(t, first)
	class := cmsHTTPData[education.ClassGroup](t, institutionMemberHTTPRequest(t, first, http.MethodPost, "/api/org/v1/classes", session.AccessToken, app.CreateClassInput{Name: "成员HTTP原班级", RequestKey: postgresHTTPSecret(t)}, http.StatusCreated, postgresHTTPSecret(t)))
	replica := adminMFAHTTPReplica(t, cfg)
	input := app.CreateOrgMemberInput{Role: identity.RoleStudent, Name: "HTTP原成员学生", Phone: "10000000201", Password: postgresHTTPSecret(t), ClassIDs: []string{class.ID}, RequestKey: postgresHTTPSecret(t)}
	requestID := postgresHTTPSecret(t)
	before := institutionMemberHTTPCommitEvidence(t, connection)
	response := institutionMemberHTTPRequest(t, first, http.MethodPost, "/api/org/v1/members", session.AccessToken, input, http.StatusCreated, requestID)
	student := cmsHTTPData[app.OrgMemberView](t, response)
	after := institutionMemberHTTPCommitEvidence(t, connection)
	if student.Member.OrganizationID != organization.ID || student.Member.ID == "" || after[0] != before[0]+1 || after[1] != before[1]+1 || after[2] != before[2]+1 || after[3] != before[3]+1 {
		t.Fatal("成员HTTP命令未一次提交真实成员、审计和原回执")
	}
	for _, hidden := range []string{input.Password, "password_hash", "source_timestamps", "auth_version", "token_hash"} {
		if strings.Contains(response.Body.String(), hidden) {
			t.Fatal("成员HTTP响应泄漏私有凭据或存储字段")
		}
	}
	var actualRequest, actualOrganization string
	if err := connection.QueryRow(ctx, `SELECT request_id,organization_id FROM audit_logs WHERE action='org.member.create' AND resource_id=$1`, student.User.ID).Scan(&actualRequest, &actualOrganization); err != nil || actualRequest != requestID || actualOrganization != organization.ID {
		t.Fatal("成员HTTP审计没有使用当前请求或机构边界")
	}
	var balance, held, ledger int64
	if err := connection.QueryRow(ctx, `SELECT balance,held,(SELECT count(*) FROM point_ledger WHERE user_id=$1) FROM point_accounts WHERE user_id=$1`, student.User.ID).Scan(&balance, &held, &ledger); err != nil || balance != 0 || held != 0 || ledger != 0 {
		t.Fatal("成员HTTP创建意外发放积分或没有建立零账户")
	}
	replayInput := input
	replayInput.Password = postgresHTTPSecret(t)
	replayed := cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, replica, http.MethodPost, "/api/org/v1/members", session.AccessToken, replayInput, http.StatusCreated, postgresHTTPSecret(t)))
	if replayed.Member.ID != student.Member.ID || institutionMemberHTTPCommitEvidence(t, connection) != after {
		t.Fatal("HTTP原创建请求重放生成了新成员或新提交")
	}
	memberPath := "/api/org/v1/members/" + student.Member.ID
	status := identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: postgresHTTPSecret(t)}
	originalStatus := cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, first, http.MethodPatch, memberPath+"/status", session.AccessToken, status, http.StatusOK, postgresHTTPSecret(t)))
	institutionMemberHTTPRequest(t, replica, http.MethodPatch, memberPath+"/status", session.AccessToken, identity.OrgMemberStatusInput{Status: identity.StatusActive, ExpectedStatus: identity.StatusDisabled, RequestKey: postgresHTTPSecret(t)}, http.StatusOK, postgresHTTPSecret(t))
	guardian := app.UpdateOrgGuardianInput{GuardianName: "HTTP原家长", GuardianPhone: "10000000202", GuardianRelation: "parent", ExpectedGuardian: &identity.OrgGuardianSnapshot{}, RequestKey: postgresHTTPSecret(t)}
	originalGuardian := cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, first, http.MethodPatch, memberPath+"/guardian", session.AccessToken, guardian, http.StatusOK, postgresHTTPSecret(t)))
	later := guardian
	later.GuardianName, later.RequestKey = "HTTP后续家长", postgresHTTPSecret(t)
	later.ExpectedGuardian = &identity.OrgGuardianSnapshot{GuardianName: guardian.GuardianName, GuardianPhone: guardian.GuardianPhone, GuardianRelation: guardian.GuardianRelation}
	institutionMemberHTTPRequest(t, replica, http.MethodPatch, memberPath+"/guardian", session.AccessToken, later, http.StatusOK, postgresHTTPSecret(t))
	beforeReads := institutionMemberHTTPCommitEvidence(t, connection)
	replayed = cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, replica, http.MethodPatch, memberPath+"/status", session.AccessToken, status, http.StatusOK, postgresHTTPSecret(t)))
	if !reflect.DeepEqual(replayed, originalStatus) {
		t.Fatal("HTTP状态重放返回了后续成员版本")
	}
	replayed = cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, replica, http.MethodPatch, memberPath+"/guardian", session.AccessToken, guardian, http.StatusOK, postgresHTTPSecret(t)))
	if !reflect.DeepEqual(replayed, originalGuardian) {
		t.Fatal("HTTP监护资料重放返回了后续成员版本")
	}
	for key, expected := range map[string]app.OrgMemberView{status.RequestKey: originalStatus, guardian.RequestKey: originalGuardian} {
		response := institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/member-commands/"+key, session.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t))
		original := cmsHTTPData[app.OrgMemberView](t, response)
		if !reflect.DeepEqual(original, expected) || response.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("HTTP只读成员原结果缺少冻结版本或私有缓存边界")
		}
	}
	metadata := institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/operations/"+guardian.RequestKey, session.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t))
	operation := cmsHTTPData[orgadmin.Operation](t, metadata)
	if operation.ResourceID != student.Member.ID || strings.Contains(metadata.Body.String(), input.Phone) || strings.Contains(metadata.Body.String(), guardian.GuardianPhone) || strings.Contains(metadata.Body.String(), "digest") || strings.Contains(metadata.Body.String(), "guardianName") || strings.Contains(metadata.Body.String(), "result") {
		t.Fatal("机构通用原回执查询泄漏成员个人资料或内部摘要")
	}
	if institutionMemberHTTPCommitEvidence(t, connection) != beforeReads {
		t.Fatal("HTTP原结果重放或只读查询生成了额外提交和审计")
	}
	rows := cmsHTTPData[[]app.OrgMemberView](t, institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/members?role=student&q="+input.Phone+"&organizationId="+foreignOrganization.ID, session.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t)))
	if len(rows) != 1 || rows[0].Member.OrganizationID != organization.ID || rows[0].Member.Status != identity.StatusActive || rows[0].Member.GuardianName != later.GuardianName {
		t.Fatal("HTTP当前成员读取使用旧缓存或接受URL任意租户切换")
	}
	foreign := institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/member-commands/"+guardian.RequestKey, foreignSession.AccessToken, nil, http.StatusNotFound, postgresHTTPSecret(t))
	if strings.Contains(foreign.Body.String(), guardian.GuardianPhone) || strings.Contains(foreign.Body.String(), student.User.Phone) {
		t.Fatal("跨机构成员原请求错误响应泄漏手机号")
	}
	institutionMemberHTTPRequest(t, replica, http.MethodPatch, memberPath+"/status", foreignSession.AccessToken, identity.OrgMemberStatusInput{Status: identity.StatusDisabled, RequestKey: postgresHTTPSecret(t)}, http.StatusNotFound, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodPatch, memberPath+"/guardian", session.AccessToken, app.UpdateOrgGuardianInput{GuardianName: "不得覆盖的家长", GuardianPhone: "10000000203", ExpectedGuardian: &identity.OrgGuardianSnapshot{}, RequestKey: postgresHTTPSecret(t)}, http.StatusConflict, postgresHTTPSecret(t))
}

func TestPostgresHTTPInstitutionMemberImportDatabaseFailureIsAtomicAndPreservesLineFeedback(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	_, session := institutionMemberHTTPOrganization(t, fixture)
	class := cmsHTTPData[education.ClassGroup](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/classes", session.AccessToken, app.CreateClassInput{Name: "HTTP批量成员班级", RequestKey: postgresHTTPSecret(t)}, http.StatusCreated, postgresHTTPSecret(t)))
	input := app.CreateOrgMemberInput{Role: identity.RoleStudent, Name: "HTTP原故障学生", Phone: "10000000204", Password: postgresHTTPSecret(t), ClassIDs: []string{class.ID}, RequestKey: postgresHTTPSecret(t)}
	before := institutionMemberHTTPRowEvidence(t, connection)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_http_member_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated HTTP member receipt failure'; END $$;CREATE TRIGGER reject_http_member_receipt BEFORE INSERT ON org_operation_requests FOR EACH ROW WHEN(NEW.request_key='`+input.RequestKey+`') EXECUTE FUNCTION reject_http_member_receipt()`); err != nil {
		t.Fatal("无法准备隔离HTTP成员回执故障")
	}
	failed := institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members", session.AccessToken, input, http.StatusServiceUnavailable, postgresHTTPSecret(t))
	if strings.Contains(failed.Body.String(), input.Password) || strings.Contains(failed.Body.String(), "isolated HTTP member receipt failure") || !reflect.DeepEqual(before, institutionMemberHTTPRowEvidence(t, connection)) {
		t.Fatal("HTTP数据库故障泄漏凭据、SQL细节或产生部分成员写入")
	}
	batch := []app.CreateOrgMemberInput{input, input, input}
	for i := range batch {
		batch[i].Phone = []string{"10000000205", "10000000206", "10000000207"}[i]
		batch[i].Password, batch[i].RequestKey = postgresHTTPSecret(t), postgresHTTPSecret(t)
	}
	batch[2].RequestKey = input.RequestKey
	failed = institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members/import", session.AccessToken, batch, http.StatusServiceUnavailable, postgresHTTPSecret(t))
	if !reflect.DeepEqual(before, institutionMemberHTTPRowEvidence(t, connection)) || strings.Contains(failed.Body.String(), "created") {
		t.Fatal("HTTP导入SQL失败仍提交前两行或返回部分成功结果")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_http_member_receipt ON org_operation_requests`); err != nil {
		t.Fatal("隔离HTTP成员回执故障无法移除")
	}
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members", session.AccessToken, input, http.StatusCreated, postgresHTTPSecret(t))
	batch[1].Role, batch[2].RequestKey = "invalid", postgresHTTPSecret(t)
	result := cmsHTTPData[identity.OrgMemberImportResult](t, institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members/import", session.AccessToken, batch, http.StatusOK, postgresHTTPSecret(t)))
	if len(result.Created) != 2 || len(result.Failed) != 1 || !strings.HasPrefix(result.Failed[0], "第 2 行：") {
		t.Fatal("HTTP业务行失败未保留原行号与成功成员结果")
	}
	var students int
	if err := connection.QueryRow(ctx, `SELECT student_count FROM classes WHERE id=$1`, class.ID).Scan(&students); err != nil || students != 3 {
		t.Fatal("HTTP导入没有按已提交的有效成员计算班级人数")
	}
	before = institutionMemberHTTPRowEvidence(t, connection)
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members/import", session.AccessToken, []app.CreateOrgMemberInput{}, http.StatusBadRequest, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/org/v1/members/import", session.AccessToken, make([]app.CreateOrgMemberInput, 101), http.StatusBadRequest, postgresHTTPSecret(t))
	afterValidation := institutionMemberHTTPRowEvidence(t, connection)
	if !reflect.DeepEqual(before, afterValidation) {
		for table, original := range before {
			if original != afterValidation[table] {
				t.Log("导入行数拒绝后发生变化的表：" + table)
			}
		}
		t.Fatal("HTTP导入行数校验失败仍留下成员或审计写入")
	}
}

func TestPostgresHTTPInstitutionMemberDisableRestoreRejectsOldTeacherSessionsAndPermissions(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	organization, session := institutionMemberHTTPOrganization(t, first)
	_, foreignSession := institutionMemberHTTPOrganization(t, first)
	password := postgresHTTPSecret(t)
	teacher := cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, first, http.MethodPost, "/api/org/v1/members", session.AccessToken, app.CreateOrgMemberInput{Role: identity.RoleTeacher, Name: "HTTP双会话教师", Phone: "10000000208", Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusCreated, postgresHTTPSecret(t)))
	teacherSession := cmsHTTPData[app.OrgSession](t, institutionMemberHTTPRequest(t, first, http.MethodPost, "/api/org/v1/auth/login", "", app.OrgLoginInput{OrganizationCode: organization.Code, Username: teacher.User.Phone, Password: password}, http.StatusOK, postgresHTTPSecret(t)))
	userSession := cmsHTTPData[app.AuthSession](t, institutionMemberHTTPRequest(t, first, http.MethodPost, "/api/v1/auth/login", "", app.LoginInput{Account: teacher.User.Phone, Password: password}, http.StatusOK, postgresHTTPSecret(t)))
	replica := adminMFAHTTPReplica(t, cfg)
	institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/dashboard", teacherSession.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/v1/me", userSession.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t))
	input := app.CreateOrgMemberInput{Role: identity.RoleStudent, Name: "教师不得创建的学生", Phone: "10000000209", Password: postgresHTTPSecret(t), RequestKey: postgresHTTPSecret(t)}
	institutionMemberHTTPRequest(t, replica, http.MethodPost, "/api/org/v1/members", teacherSession.AccessToken, input, http.StatusForbidden, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodPost, "/api/org/v1/members/import", teacherSession.AccessToken, []app.CreateOrgMemberInput{input}, http.StatusForbidden, postgresHTTPSecret(t))
	path := "/api/org/v1/members/" + teacher.Member.ID + "/status"
	originalKey := postgresHTTPSecret(t)
	institutionMemberHTTPRequest(t, first, http.MethodPatch, path, session.AccessToken, identity.OrgMemberStatusInput{Status: identity.StatusDisabled, ExpectedStatus: identity.StatusActive, RequestKey: originalKey}, http.StatusOK, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, first, http.MethodPatch, path, session.AccessToken, identity.OrgMemberStatusInput{Status: identity.StatusActive, ExpectedStatus: identity.StatusDisabled, RequestKey: postgresHTTPSecret(t)}, http.StatusOK, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/dashboard", teacherSession.AccessToken, nil, http.StatusUnauthorized, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodPost, "/api/org/v1/auth/refresh", "", map[string]string{"refreshToken": teacherSession.RefreshToken}, http.StatusUnauthorized, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/v1/me", userSession.AccessToken, nil, http.StatusUnauthorized, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refreshToken": userSession.RefreshToken}, http.StatusUnauthorized, postgresHTTPSecret(t))
	var revoked int
	if err := connection.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE user_id=$1 AND revoked_at IS NOT NULL AND principal_kind IN ('user','org_user')`, teacher.User.ID).Scan(&revoked); err != nil || revoked != 2 {
		t.Fatal("HTTP成员停用没有持久撤销两个旧会话")
	}
	institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/dashboard", foreignSession.AccessToken, nil, http.StatusOK, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, first, http.MethodPost, "/api/org/v1/auth/logout", session.AccessToken, map[string]string{"refreshToken": session.RefreshToken}, http.StatusOK, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodGet, "/api/org/v1/member-commands/"+originalKey, session.AccessToken, nil, http.StatusUnauthorized, postgresHTTPSecret(t))
	institutionMemberHTTPRequest(t, replica, http.MethodPatch, path, session.AccessToken, identity.OrgMemberStatusInput{Status: identity.StatusDisabled, RequestKey: originalKey}, http.StatusUnauthorized, postgresHTTPSecret(t))
}

func TestPostgresHTTPInstitutionMemberFailedPasswordAttemptsRemainCommittedAcrossInstances(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	_, session := institutionMemberHTTPOrganization(t, first)
	password := postgresHTTPSecret(t)
	teacher := cmsHTTPData[app.OrgMemberView](t, institutionMemberHTTPRequest(t, first, http.MethodPost, "/api/org/v1/members", session.AccessToken, app.CreateOrgMemberInput{Role: identity.RoleTeacher, Name: "失败登录事务教师", Phone: "10000000210", Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusCreated, postgresHTTPSecret(t)))
	replica := adminMFAHTTPReplica(t, cfg)
	wrongPassword := postgresHTTPSecret(t)
	before := institutionMemberHTTPCommitEvidence(t, connection)
	var sessions int
	if err := connection.QueryRow(context.Background(), `SELECT count(*) FROM sessions`).Scan(&sessions); err != nil {
		t.Fatal("无法读取失败登录前的真实会话")
	}
	for attempt := 1; attempt <= 5; attempt++ {
		fixture := first
		if attempt%2 == 0 {
			fixture = replica
		}
		response := institutionMemberHTTPRequest(t, fixture, http.MethodPost, "/api/v1/auth/login", "", app.LoginInput{Account: teacher.User.Phone, Password: wrongPassword}, http.StatusUnauthorized, postgresHTTPSecret(t))
		if strings.Contains(response.Body.String(), wrongPassword) || strings.Contains(response.Body.String(), password) || strings.Contains(response.Body.String(), "accessToken") || strings.Contains(response.Body.String(), "refreshToken") {
			t.Fatal("错误密码响应泄漏凭据或返回普通会话")
		}
		var count, actualSessions int
		var locked time.Time
		if err := connection.QueryRow(context.Background(), `SELECT failure_count,locked_until,(SELECT count(*) FROM sessions) FROM identity_login_failures WHERE key_hash=$1`, identity.LoginAliasKey("user:"+teacher.User.Phone)).Scan(&count, &locked, &actualSessions); err != nil || actualSessions != sessions {
			t.Fatal("失败登录没有持久记录次数或产生了普通会话")
		}
		if attempt < 5 && count != attempt || attempt == 5 && (count != 0 || !locked.After(time.Now().UTC())) {
			t.Fatal("跨实例失败登录次数或第五次锁定没有真实提交")
		}
	}
	after := institutionMemberHTTPCommitEvidence(t, connection)
	if after[0] != before[0]+5 || after[1] != before[1]+5 {
		t.Fatal("失败响应跳过了已发生的登录次数持久变更")
	}
	institutionMemberHTTPRequest(t, replica, http.MethodPost, "/api/v1/auth/login", "", app.LoginInput{Account: teacher.User.Phone, Password: password}, http.StatusTooManyRequests, postgresHTTPSecret(t))
	if institutionMemberHTTPCommitEvidence(t, connection) != after {
		t.Fatal("无状态变化的已锁定登录响应仍生成额外提交")
	}
}
