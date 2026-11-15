package identity

import (
	"reflect"
	"strings"
	"testing"
)

func TestOrgMemberNormalizationPreservesCompleteInputAndCopiesClasses(t *testing.T) {
	classes := []string{" class-one ", "class-one", "class-two"}
	input := OrgMemberInput{Role: " teacher ", Name: " 测试教师 ", Phone: "1" + strings.Repeat("0", 10), Password: strings.Repeat("x", 8), Title: " 信息科技教师 ", ClassIDs: classes}
	next, err := NormalizeOrgMemberInput(input)
	if err != nil || next.Name != "测试教师" || next.Title != "信息科技教师" || !reflect.DeepEqual(next.ClassIDs, []string{"class-one", "class-two"}) {
		t.Fatal("完整字段或班级去重错误", err)
	}
	classes[0] = "changed"
	if next.ClassIDs[0] != "class-one" {
		t.Fatal("请求班级切片与结果共享")
	}
}

func TestOrgMemberNormalizationRejectsOversizedInvalidAndDefaultPassword(t *testing.T) {
	valid := OrgMemberInput{Role: RoleStudent, Name: "测试学生", Phone: "1" + strings.Repeat("0", 10), Password: strings.Repeat("x", 8)}
	for _, scenario := range []struct {
		name string
		edit func(*OrgMemberInput)
	}{
		{"空密码", func(v *OrgMemberInput) { v.Password = "" }},
		{"不足八字符", func(v *OrgMemberInput) { v.Password = strings.Repeat("星", 3) }},
		{"UTF8超过上限", func(v *OrgMemberInput) { v.Password = strings.Repeat("星", 25) }},
		{"姓名过长", func(v *OrgMemberInput) { v.Name = strings.Repeat("星", 31) }},
		{"职务过长", func(v *OrgMemberInput) { v.Title = strings.Repeat("星", 41) }},
		{"家长姓名单边", func(v *OrgMemberInput) { v.GuardianName = "测试家长" }},
		{"关系过长", func(v *OrgMemberInput) { v.GuardianRelation = strings.Repeat("星", 21) }},
		{"空班级", func(v *OrgMemberInput) { v.ClassIDs = []string{""} }},
		{"超多班级", func(v *OrgMemberInput) { v.ClassIDs = make([]string, 101) }},
		{"非法角色", func(v *OrgMemberInput) { v.Role = "owner" }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			input := valid
			scenario.edit(&input)
			if _, err := NormalizeOrgMemberInput(input); err == nil {
				t.Fatal("无效输入未拒绝")
			}
		})
	}
	if _, err := NormalizeOrgMemberInput(OrgMemberInput{Role: RoleTeacher, Name: "教师", Phone: valid.Phone, Password: strings.Repeat("星", 8)}); err != nil {
		t.Fatal("八个中文字符密码不应被拒绝", err)
	}
}
