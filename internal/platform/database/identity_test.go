package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func identityDatabaseFixture(t *testing.T) (string, string, *pgx.Conn) {
	t.Helper()
	url, schema, connection := databaseFixture(t)
	runner, err := Open(context.Background(), url, schema)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.ApplyDirectory(context.Background(), "../../../db/migrations"); err != nil {
		runner.Close(context.Background())
		t.Fatal(err)
	}
	runner.Close(context.Background())
	return url, schema, connection
}

func identityFixturePassword(t *testing.T) string {
	t.Helper()
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value)
}

func identityFixtureBody(t *testing.T) (map[string]any, string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	password := identityFixturePassword(t)
	hash, err := identity.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	users := map[string]*identity.User{}
	for i, entry := range []struct{ id, role, org string }{{"owner", identity.RoleUser, ""}, {"teacher", identity.RoleTeacher, "org-a"}, {"student", identity.RoleStudent, "org-a"}, {"foreign", identity.RoleStudent, "org-b"}} {
		users[entry.id] = &identity.User{ID: entry.id, Phone: "1" + strings.Repeat("0", 9) + string(rune('1'+i)), Nickname: "隔离身份资料", Role: entry.role, Status: identity.StatusActive, OrganizationID: entry.org, CreatedAt: now, UpdatedAt: now, PreferredContentLanguage: "zh-CN"}
	}
	users["owner"].Email = "owner@identity.invalid"
	users["owner"].InviteCode = "IDENTITY-INVITE"
	users["owner"].ConsecutiveCheckinDays = 4
	users["owner"].LastDailyCheckinAt = &now
	users["owner"].ExportWatermark = "作者原水印"
	organizations := map[string]*identity.Organization{}
	for _, id := range []string{"org-a", "org-b"} {
		organizations[id] = &identity.Organization{ID: id, Name: "隔离验证机构", Code: strings.ToUpper(id), Status: identity.StatusActive, CreatedAt: now, UpdatedAt: time.Time{}}
	}
	admins := map[string]*identity.Admin{"admin": {ID: "admin", Username: "identity-admin", DisplayName: "隔离操作员", Role: "operator", Status: identity.StatusActive, CreatedAt: now, UpdatedAt: now, AllowDataScope: "all"}}
	orgAdmins := map[string]*identity.OrgAdmin{"org-admin": {ID: "org-admin", OrganizationID: "org-a", Username: "identity-owner", DisplayName: "机构测试管理员", Role: "owner", Status: identity.StatusActive, CreatedAt: now}}
	members := map[string]*identity.OrgMember{"teacher-member": {ID: "teacher-member", OrganizationID: "org-a", UserID: "teacher", Role: identity.RoleTeacher, Status: identity.StatusActive, ClassIDs: []string{}, CreatedAt: now}, "student-member": {ID: "student-member", OrganizationID: "org-a", UserID: "student", Role: identity.RoleStudent, Status: identity.StatusActive, ClassIDs: []string{}, CreatedAt: now}}
	sessions := map[string]*identity.SessionRecord{}
	for _, entry := range []struct{ id, kind, subject, org string }{{"user-session", identity.PrincipalUser, "owner", ""}, {"admin-session", identity.PrincipalAdmin, "admin", ""}, {"org-session", identity.PrincipalOrgAdmin, "org-admin", "org-a"}, {"teacher-session", identity.PrincipalOrgUser, "teacher", "org-a"}} {
		record := &identity.SessionRecord{ID: entry.id, Kind: entry.kind, OrganizationID: entry.org, AccessJTI: entry.id + "-access", RefreshJTI: entry.id + "-refresh", Device: "测试浏览器", IP: "127.0.0.1", CreatedAt: now, LastActive: now, ExpiresAt: now.Add(24 * time.Hour)}
		switch entry.kind {
		case identity.PrincipalUser, identity.PrincipalOrgUser:
			record.UserID = entry.subject
		case identity.PrincipalAdmin:
			record.AdminID = entry.subject
		case identity.PrincipalOrgAdmin:
			record.OrgAdminID = entry.subject
		}
		sessions[entry.id] = record
	}
	credentials := map[string]any{}
	for id := range users {
		credentials[id] = map[string]any{"Hash": hash}
	}
	return map[string]any{"users": users, "userCredentials": credentials, "organizations": organizations, "admins": admins, "adminCredentials": map[string]any{"admin": map[string]any{"Hash": hash}}, "orgAdmins": orgAdmins, "orgCredentials": map[string]any{"org-admin": map[string]any{"Hash": hash}}, "orgMembers": members, "sessionsById": sessions}, password
}

func encodeIdentityFixture(t *testing.T, body map[string]any) []byte {
	t.Helper()
	value, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestIdentityRepositoryPrivateHashProfilesAndRegisteredSessions(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	body, password := identityFixtureBody(t)
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	principal, err := store.FindLogin(ctx, identity.PrincipalUser, " OWNER@IDENTITY.INVALID ", "")
	if err != nil || principal == nil || !identity.VerifyPassword(principal.PasswordHash, password) {
		t.Fatal("私有密码记录或邮箱别名未完整保留", err)
	}
	user, err := store.LoadUser(ctx, "owner")
	if err != nil || user.ConsecutiveCheckinDays != 4 || user.ExportWatermark != "作者原水印" || user.LastDailyCheckinAt == nil {
		t.Fatal("旧身份字段未完整往返", err)
	}
	public, err := json.Marshal(user)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(public), "Hash") || strings.Contains(string(public), "password") || strings.Contains(string(public), "failedLoginAttempts") {
		t.Fatal("私有认证字段进入用户响应")
	}
	for _, entry := range []struct{ subject, kind, sid, org string }{{"owner", "access", "user-session", ""}, {"admin", "admin", "admin-session", ""}, {"org-admin", "org", "org-session", "org-a"}, {"teacher", "org", "teacher-session", "org-a"}} {
		claims := identity.Claims{Subject: entry.subject, Type: entry.kind, SessionID: entry.sid, JTI: entry.sid + "-access", OrganizationID: entry.org}
		if _, err := store.Authorize(ctx, claims); err != nil {
			t.Fatal("登记会话不可用", entry.kind, err)
		}
		claims.JTI = "unregistered"
		if _, err := store.Authorize(ctx, claims); err == nil {
			t.Fatal("会话接受未登记令牌")
		}
	}
	claims := identity.Claims{Subject: "teacher", Type: "org", SessionID: "teacher-session", JTI: "teacher-session-access", OrganizationID: "org-b"}
	if _, err := store.Authorize(ctx, claims); err == nil {
		t.Fatal("机构令牌跨租户读取")
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET access_jti='different-test-jti' WHERE id='user-session'`); err == nil {
		t.Fatal("已登记会话的令牌绑定可被改写")
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("身份同步重放产生冲突", err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&count); err != nil || count != 4 {
		t.Fatal("会话重放重复登记", err)
	}
}

func TestIdentityInitialAnchorDefaultsLegacySessionAndConflictRefusal(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	body, _ := identityFixtureBody(t)
	users := body["users"].(map[string]*identity.User)
	user := users["owner"]
	credentials := body["userCredentials"].(map[string]any)
	hash := credentials["owner"].(map[string]any)["Hash"]
	body["users"] = map[string]*identity.User{"owner": user}
	body["userCredentials"] = map[string]any{"owner": credentials["owner"]}
	delete(body, "organizations")
	delete(body, "admins")
	delete(body, "adminCredentials")
	delete(body, "orgAdmins")
	delete(body, "orgCredentials")
	delete(body, "orgMembers")
	record := body["sessionsById"].(map[string]*identity.SessionRecord)["user-session"]
	record.Kind = ""
	body["sessionsById"] = map[string]*identity.SessionRecord{record.ID: record}
	if _, err := connection.Exec(ctx, `INSERT INTO users(id,phone,password_hash,nickname,role,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, user.ID, user.Phone, hash, user.Nickname, user.Role, user.Status, user.CreatedAt, user.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO sessions(id,user_id,token_type,device,ip,user_agent,expires_at,created_at,last_active_at) VALUES($1,$2,'access',$3,$4,$5,$6,$7,$8)`, record.ID, user.ID, record.Device, record.IP, record.UserAgent, record.ExpiresAt, record.CreatedAt, record.LastActive); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO application_state(id,schema_version,payload,editor_projection_version,content_projection_version,media_projection_version,generation_projection_version) VALUES('default',1,$1::jsonb,1,1,1,1)`, string(encodeIdentityFixture(t, body))); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, version, payload); err != nil {
		t.Fatal("旧锚点默认列不能安全补齐", err)
	}
	actual, err := store.LoadUser(ctx, user.ID)
	if err != nil || actual.Email != user.Email || actual.InviteCode != user.InviteCode || actual.ExportWatermark != user.ExportWatermark {
		t.Fatal("旧快照的身份字段丢失", err)
	}
	if _, err := store.Authorize(ctx, identity.Claims{Subject: user.ID, Type: "access", JTI: record.AccessJTI}); err != nil {
		t.Fatal("可追溯旧用户会话被丢弃", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE users SET email='different@identity.invalid' WHERE id=$1`, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET identity_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	version, payload, err = store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, version, payload); err == nil {
		t.Fatal("首次回填覆盖了有意义的既有 SQL 字段")
	}
	var email string
	if err := connection.QueryRow(ctx, `SELECT email FROM users WHERE id=$1`, user.ID).Scan(&email); err != nil || email != "different@identity.invalid" {
		t.Fatal("冲突后仍改写原身份字段", err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000046_identity_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级删除了会话与身份历史")
	}
}

func TestIdentityRLSRequiresExactAliasPrincipalAndTenant(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	body, _ := identityFixtureBody(t)
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	roleName := schema + "_identity"
	role := pgx.Identifier{roleName}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("identity role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+role); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sessions", "admin_users", "identity_login_aliases", "identity_revoked_tokens", "identity_login_failures", "organizations", "org_admins", "org_members"} {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&count); err != nil || count != 0 {
			t.Fatal("无上下文读取身份数据", table, count, err)
		}
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, "owner", ""); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&count); err != nil || count != 1 {
		t.Fatal("用户会话范围未隔离", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_alias',$1,true)`, identity.LoginAliasKey("owner@identity.invalid")); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM identity_login_aliases`).Scan(&count); err != nil || count != 1 {
		t.Fatal("登录别名没有精确限制", err)
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalOrgUser, "teacher", "org-b"); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&count); err != nil || count != 0 {
		t.Fatal("机构会话越过租户边界", err)
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalOrgUser, "teacher", "org-a"); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&count); err != nil || count != 1 {
		t.Fatal("教师会话被当作普通用户会话", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}
