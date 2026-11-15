package app

import (
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func orgEntryServiceFixture(t *testing.T) *Service {
	t.Helper()
	s := learningServiceFixture()
	s.orgAdmins = map[string]*identity.OrgAdmin{
		"org-admin": {ID: "org-admin", OrganizationID: "org-test", DisplayName: "当前机构管理员", Role: "org_admin", Status: identity.StatusActive},
	}
	s.organizations["org-test"].Name = "测试学校"
	s.organizations["org-test"].MinorPolicy = &identity.MinorPolicy{AllowUpload: true}
	s.users["owner-test"].Nickname = "=测试学生"
	s.users["teacher-test"] = &identity.User{ID: "teacher-test", OrganizationID: "org-test", Nickname: "测试教师", Role: identity.RoleTeacher, Status: identity.StatusActive}
	s.orgMembers["teacher-member"] = &identity.OrgMember{ID: "teacher-member", UserID: "teacher-test", OrganizationID: "org-test", Role: identity.RoleTeacher, Status: identity.StatusActive, ClassIDs: []string{"class-test"}}
	s.orgMembers["duplicate-student"] = &identity.OrgMember{ID: "duplicate-student", UserID: "owner-test", OrganizationID: "org-test", Role: identity.RoleStudent, Status: identity.StatusActive, ClassIDs: []string{"class-test"}}
	s.courseLessonProgress["owner-test"] = map[string]map[string]time.Time{"course-test": {"lesson-test": time.Now().Add(-time.Hour), "removed-lesson": time.Now()}}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	s.orgTokens = identity.NewTokenManager(hex.EncodeToString(secret), 2*time.Hour, 30*24*time.Hour)
	return s
}

func TestOrgEntryUsesCurrentPrincipalAndIndependentResponse(t *testing.T) {
	s := orgEntryServiceFixture(t)
	actor := identity.Actor{OrganizationID: "org-test", AdminID: "org-admin", Role: identity.RoleTeacher}
	profile, err := s.OrgProfile(actor)
	if err != nil || profile.Admin.Role != "org_admin" || !identity.HasOrgPermission(profile.Admin.Role, "learning.export") {
		t.Fatal("资料没有使用当前机构账号角色")
	}
	dashboard, err := s.OrgDashboard(actor)
	if err != nil || dashboard.Scope != "organization" || dashboard.StudentCount != 1 || dashboard.TeacherCount != 1 || dashboard.WorkCount != 1 || dashboard.CompletionRate != 50 {
		t.Fatal("当前账号、有效成员或分配课时的统计不正确")
	}
	dashboard.Organization.MinorPolicy.AllowUpload = false
	dashboard.ClassActivity[0].Name = "修改返回副本"
	profile.Organization.Name = "修改资料副本"
	if !s.organizations["org-test"].MinorPolicy.AllowUpload || s.classes["class-test"].Name == "修改返回副本" || s.organizations["org-test"].Name != "测试学校" {
		t.Fatal("返回报告与内部机构数据共享可变内容")
	}
	teacher := identity.Actor{AdminID: "teacher-test", OrganizationID: "org-test", Role: "owner"}
	view, err := s.OrgDashboard(teacher)
	if err != nil || view.Scope != "classes" || view.StudentCount != 1 {
		t.Fatal("教师携带旧角色或旧主体字段绕过负责班级范围")
	}
	if _, _, err := s.OrgLearningExport(teacher); err == nil {
		t.Fatal("教师携带伪造角色获得机构学情导出")
	}
}

func TestOrgEntryRechecksDisabledOrMismatchedPrincipal(t *testing.T) {
	for _, scenario := range []struct {
		name string
		edit func(*Service)
	}{
		{"机构停用", func(s *Service) { s.organizations["org-test"].Status = identity.StatusDisabled }},
		{"账号停用", func(s *Service) { s.orgAdmins["org-admin"].Status = identity.StatusDisabled }},
		{"账号移到其他机构", func(s *Service) { s.orgAdmins["org-admin"].OrganizationID = "org-other" }},
		{"当前角色无权限", func(s *Service) { s.orgAdmins["org-admin"].Role = "unknown" }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			s := orgEntryServiceFixture(t)
			actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-test", Role: "owner"}
			scenario.edit(s)
			if _, err := s.OrgProfile(actor); err == nil {
				t.Fatal("失效身份仍可读取机构资料")
			}
			if _, err := s.OrgDashboard(actor); err == nil {
				t.Fatal("失效身份仍可读取概览")
			}
			if _, _, err := s.OrgLearningExport(actor); err == nil || len(s.audits) != 0 || len(s.accounts) != 0 {
				t.Fatal("失效身份导出或产生部分账务/审计修改")
			}
		})
	}
	s := orgEntryServiceFixture(t)
	teacher := identity.Actor{UserID: "teacher-test", OrganizationID: "org-test", Role: identity.RoleTeacher}
	s.orgMembers["teacher-member"].Status = identity.StatusDisabled
	if _, err := s.OrgDashboard(teacher); err == nil {
		t.Fatal("教师成员已停用但旧身份继续读取概览")
	}
}

func TestOrgLearningExportMatchesOverviewAndPreservesAuditTrace(t *testing.T) {
	s := orgEntryServiceFixture(t)
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-test", Role: "owner", RequestID: "org-export-test"}
	body, filename, err := s.OrgLearningExport(actor)
	if err != nil || filename != "测试学校-学情.csv" || !strings.HasPrefix(string(body), "\ufeff") {
		t.Fatal("未生成正确的 CSV 文件")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(body), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 3 || len(rows[0]) != 14 {
		t.Fatal("导出未对有效成员去重，或 CSV 字段不完整")
	}
	if rows[1][0] != "owner-test" || strings.HasPrefix(rows[1][1], "=") || !strings.Contains(rows[1][1], "=测试学生") || rows[1][11] != "1" || rows[1][12] != "2" || rows[1][13] == "" {
		t.Fatal("导出公式文本、当前课时或活动时间不正确")
	}
	if strings.Contains(string(body), "other-test") || len(s.audits) != 1 || s.audits[0].ResourceID != "org-test" || s.audits[0].RequestID != actor.RequestID || s.audits[0].ActorName != "当前机构管理员" {
		t.Fatal("导出泄漏其他机构成员或审计未使用当前身份/追踪标识")
	}
	view, err := s.OrgDashboard(actor)
	if err != nil || len(rows)-1 != view.StudentCount+view.TeacherCount {
		t.Fatal("概览与导出使用不同成员口径")
	}
}

func TestOrgLogoutRevokesOnlyBoundAccessAndRefresh(t *testing.T) {
	s := orgEntryServiceFixture(t)
	s.orgAdmins["other-admin"] = &identity.OrgAdmin{ID: "other-admin", OrganizationID: "org-other", Role: "org_admin", Status: identity.StatusActive}
	issue := func(subject, organization string) identity.TokenPair {
		t.Helper()
		tokens, err := s.issuePrincipalSessionLocked(identity.PrincipalOrgAdmin, subject, "org_admin", organization, 0, sessionMeta{})
		if err != nil {
			t.Fatal(err)
		}
		return tokens
	}
	current := issue("org-admin", "org-test")
	foreign := issue("other-admin", "org-other")
	actor, err := s.VerifyOrgToken(current.AccessToken)
	if err != nil || s.LogoutOrg(actor, foreign.RefreshToken) != nil {
		t.Fatal("机构退出失败")
	}
	if _, err := s.VerifyOrgToken(current.AccessToken); err == nil {
		t.Fatal("已退出的机构访问令牌仍有效")
	}
	if _, err := s.RefreshOrgSession(foreign.RefreshToken); err != nil {
		t.Fatal("退出误撤销其他机构的刷新令牌")
	}
	current = issue("org-admin", "org-test")
	actor, _ = s.VerifyOrgToken(current.AccessToken)
	if err := s.LogoutOrg(actor, current.RefreshToken); err != nil {
		t.Fatal(err)
	}
	_, err = s.RefreshOrgSession(current.RefreshToken)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Status != http.StatusUnauthorized {
		t.Fatal("已退出的同账号刷新令牌仍有效")
	}
}
