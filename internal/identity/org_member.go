package identity

import (
	"errors"
	"strings"
	"unicode/utf8"
)

type OrgMemberInput struct {
	Role             string   `json:"role"`
	Name             string   `json:"name"`
	Phone            string   `json:"phone"`
	Password         string   `json:"password"`
	ClassIDs         []string `json:"classIds"`
	Title            string   `json:"title"`
	GuardianName     string   `json:"guardianName"`
	GuardianPhone    string   `json:"guardianPhone"`
	GuardianRelation string   `json:"guardianRelation"`
	RequestKey       string   `json:"requestKey,omitempty"`
}

type OrgGuardianInput struct {
	GuardianName     string               `json:"guardianName"`
	GuardianPhone    string               `json:"guardianPhone"`
	GuardianRelation string               `json:"guardianRelation"`
	ExpectedGuardian *OrgGuardianSnapshot `json:"expectedGuardian,omitempty"`
	RequestKey       string               `json:"requestKey,omitempty"`
}

type OrgGuardianSnapshot struct {
	GuardianName     string `json:"guardianName"`
	GuardianPhone    string `json:"guardianPhone"`
	GuardianRelation string `json:"guardianRelation"`
}

func orgMemberPhone(value string) bool {
	if len(value) != 11 || value[0] != '1' {
		return false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func NormalizeOrgGuardianInput(input OrgGuardianInput, required bool) (OrgGuardianInput, error) {
	input.GuardianName = strings.TrimSpace(input.GuardianName)
	input.GuardianPhone = strings.TrimSpace(input.GuardianPhone)
	input.GuardianRelation = strings.TrimSpace(input.GuardianRelation)
	if utf8.RuneCountInString(input.GuardianName) > 30 || utf8.RuneCountInString(input.GuardianRelation) > 20 {
		return input, errors.New("家长姓名/监护关系不得超过 30/20 个字符")
	}
	if required || input.GuardianName != "" || input.GuardianPhone != "" {
		if input.GuardianName == "" || !orgMemberPhone(input.GuardianPhone) {
			return input, errors.New("请填写家长姓名和有效手机号")
		}
	}
	return input, nil
}

func NormalizeOrgMemberInput(input OrgMemberInput) (OrgMemberInput, error) {
	input.Role = strings.TrimSpace(input.Role)
	input.Name = strings.TrimSpace(input.Name)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Title = strings.TrimSpace(input.Title)
	if input.Role != RoleTeacher && input.Role != RoleStudent {
		return input, errors.New("成员角色必须是教师或学生")
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 30 || !orgMemberPhone(input.Phone) {
		return input, errors.New("姓名需为 1–30 个字符，手机号需为 11 位数字")
	}
	if utf8.RuneCountInString(input.Password) < 8 || len(input.Password) > 72 {
		return input, errors.New("请显式设置至少 8 个字符且不超过 72 字节的初始密码")
	}
	if utf8.RuneCountInString(input.Title) > 40 {
		return input, errors.New("教师职务不得超过 40 个字符")
	}
	guardian, err := NormalizeOrgGuardianInput(OrgGuardianInput{GuardianName: input.GuardianName, GuardianPhone: input.GuardianPhone, GuardianRelation: input.GuardianRelation}, false)
	if err != nil {
		return input, err
	}
	if input.Role == RoleTeacher {
		guardian = OrgGuardianInput{}
	}
	input.GuardianName, input.GuardianPhone, input.GuardianRelation = guardian.GuardianName, guardian.GuardianPhone, guardian.GuardianRelation
	if len(input.ClassIDs) > 100 {
		return input, errors.New("成员最多分配 100 个班级")
	}
	classes := make([]string, 0, len(input.ClassIDs))
	seen := map[string]bool{}
	for _, value := range input.ClassIDs {
		id := strings.TrimSpace(value)
		if id == "" {
			return input, errors.New("班级标识不能为空")
		}
		if !seen[id] {
			seen[id] = true
			classes = append(classes, id)
		}
	}
	input.ClassIDs = classes
	return input, nil
}
