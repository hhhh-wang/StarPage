package identity

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func memberCommandSecret(t *testing.T) string {
	t.Helper()
	var value [20]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal("无法准备成员领域测试凭据")
	}
	return hex.EncodeToString(value[:])
}

func memberCommandStatus(t *testing.T, err error, status int) {
	t.Helper()
	var failure *apperr.Error
	if !errors.As(err, &failure) || failure.Status != status {
		t.Fatalf("成员领域预期HTTP状态%d，实际错误类型不符", status)
	}
}

func TestOrgMemberCommandCreationPreservesInstitutionAndInitialSecurity(t *testing.T) {
	password := memberCommandSecret(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	classes := []string{" class-b ", "class-a", "class-b"}
	input := OrgMemberInput{Role: " student ", Name: " 测试学生 ", Phone: "1" + strings.Repeat("0", 10), Password: password, ClassIDs: classes,
		GuardianName: " 测试监护人 ", GuardianPhone: "1" + strings.Repeat("0", 9) + "1", GuardianRelation: " 家长 ", RequestKey: memberCommandSecret(t)}
	profile, err := PrepareOrgMemberCreation("org-one", "user-one", "member-one", input, now)
	if err != nil || profile.User.OrganizationID != "org-one" || profile.Member.OrganizationID != "org-one" || profile.Member.UserID != profile.User.ID || profile.User.Role != RoleStudent || !profile.User.PasswordChangeRequired || profile.User.AgreementAcceptedAt == nil || !profile.User.CreatedAt.Equal(now) {
		t.Fatal("完整成员身份或初始安全字段未保留")
	}
	if !reflect.DeepEqual(profile.Member.ClassIDs, []string{"class-b", "class-a"}) || profile.Member.GuardianName != "测试监护人" || profile.Member.GuardianRelation != "家长" {
		t.Fatal("成员班级顺序、去重或监护字段未完整归一化")
	}
	classes[0] = "changed"
	if profile.Member.ClassIDs[0] != "class-b" {
		t.Fatal("成员与原请求共享班级切片")
	}
	body, err := json.Marshal(profile)
	if err != nil || strings.Contains(string(body), password) || strings.Contains(string(body), "password") {
		t.Fatal("原初始密码进入成员公开响应")
	}
	input.Role, input.Name, input.Title = RoleTeacher, "测试教师", "教师职务"
	teacher, err := PrepareOrgMemberCreation("org-one", "teacher-one", "teacher-member", input, now)
	if err != nil || teacher.Member.Title != input.Title || teacher.Member.GuardianName != "" || teacher.Member.GuardianPhone != "" {
		t.Fatal("教师职务或学生监护字段清理不正确")
	}
}

func TestOrgMemberCommandStatusConflictAndIsolation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	profile, err := PrepareOrgMemberCreation("org-one", "user-one", "member-one", OrgMemberInput{Role: RoleStudent, Name: "测试学生", Phone: "1" + strings.Repeat("0", 10), Password: memberCommandSecret(t), ClassIDs: []string{"class-one"}}, now)
	if err != nil {
		t.Fatal("成员状态测试预置失败")
	}
	next, changed, err := PrepareOrgMemberStatusChange(profile, OrgMemberStatusInput{Status: StatusDisabled, ExpectedStatus: StatusActive}, now)
	if err != nil || !changed || next.Member.Status != StatusDisabled || next.User.Status != StatusDisabled || !next.User.UpdatedAt.After(profile.User.UpdatedAt) || profile.Member.Status != StatusActive {
		t.Fatal("状态更新没有原子准备或单调推进时间")
	}
	next.Member.ClassIDs[0] = "changed"
	if profile.Member.ClassIDs[0] != "class-one" {
		t.Fatal("状态结果修改了原班级引用")
	}
	_, _, err = PrepareOrgMemberStatusChange(profile, OrgMemberStatusInput{Status: StatusDisabled, ExpectedStatus: StatusDisabled}, now)
	memberCommandStatus(t, err, http.StatusConflict)
	noChange, changed, err := PrepareOrgMemberStatusChange(profile, OrgMemberStatusInput{Status: StatusActive, ExpectedStatus: StatusDisabled}, now)
	if err != nil || changed || !noChange.User.UpdatedAt.Equal(profile.User.UpdatedAt) {
		t.Fatal("同状态回放不应推进时间或产生变更")
	}
	corrupt := profile
	corrupt.User.OrganizationID = "org-two"
	_, _, err = PrepareOrgMemberStatusChange(corrupt, OrgMemberStatusInput{Status: StatusDisabled}, now)
	memberCommandStatus(t, err, http.StatusNotFound)
	corrupt = profile
	corrupt.User.DeletedAt = &now
	_, _, err = PrepareOrgMemberStatusChange(corrupt, OrgMemberStatusInput{Status: StatusActive}, now)
	memberCommandStatus(t, err, http.StatusConflict)
}

func TestOrgMemberCommandGuardianExpectedSnapshotAndStudentBoundary(t *testing.T) {
	now := time.Now().UTC()
	profile, err := PrepareOrgMemberCreation("org-one", "user-one", "member-one", OrgMemberInput{Role: RoleStudent, Name: "测试学生", Phone: "1" + strings.Repeat("0", 10), Password: memberCommandSecret(t)}, now)
	if err != nil {
		t.Fatal("监护资料测试预置失败")
	}
	input := OrgGuardianInput{GuardianName: "测试家长", GuardianPhone: "1" + strings.Repeat("0", 9) + "1", GuardianRelation: "家长", ExpectedGuardian: &OrgGuardianSnapshot{}}
	next, changed, err := PrepareOrgMemberGuardianChange(profile, input)
	if err != nil || !changed || next.Member.GuardianName != input.GuardianName || profile.Member.GuardianName != "" {
		t.Fatal("监护信息未以独立完整结果更新")
	}
	_, _, err = PrepareOrgMemberGuardianChange(next, input)
	memberCommandStatus(t, err, http.StatusConflict)
	teacher := profile
	teacher.Member.Role, teacher.User.Role = RoleTeacher, RoleTeacher
	_, _, err = PrepareOrgMemberGuardianChange(teacher, input)
	memberCommandStatus(t, err, http.StatusBadRequest)
}
