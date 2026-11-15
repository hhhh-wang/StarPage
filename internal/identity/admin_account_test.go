package identity

import (
	"reflect"
	"strings"
	"testing"
)

func TestPrepareAdminAccountValidatesBeforeMutation(t *testing.T) {
	current := Admin{ID: "admin-test", Username: "reviewer-test", DisplayName: "测试审核员", Role: "reviewer", Status: StatusActive, AllowDataScope: "content", Permissions: AdminPermissions("reviewer")}
	role, name, password := "operator", "", "short"
	for _, patch := range []AdminAccountPatch{{Role: &role, DisplayName: &name}, {Role: &role, Password: &password}} {
		result, err := PrepareAdminAccount(current, patch)
		if err == nil || !reflect.DeepEqual(result, current) {
			t.Fatal("失败修改改变了账号")
		}
	}
	name = " 新名字 "
	result, err := PrepareAdminAccount(current, AdminAccountPatch{DisplayName: &name, Role: &role})
	if err != nil || result.DisplayName != "新名字" || result.ID != current.ID || current.Role != "reviewer" {
		t.Fatal("字段规范化或身份保留失败")
	}
	result.Permissions[0] = "changed"
	if current.Permissions[0] == "changed" {
		t.Fatal("权限切片别名泄漏")
	}
}

func TestNormalizeAdminAccountInputs(t *testing.T) {
	input := AdminAccountInput{Username: " TEST_Account ", DisplayName: " 测试账号 ", Role: " reviewer ", Password: strings.Repeat("字", 8), Reason: " 初始分配 "}
	got, err := NormalizeAdminAccount(input)
	if err != nil || got.Username != "test_account" || got.DisplayName != "测试账号" || got.Reason != "初始分配" || got.DataScope != "all" {
		t.Fatal("创建规范化失败")
	}
	for _, change := range []func(*AdminAccountInput){func(v *AdminAccountInput) { v.Username = "bad name" }, func(v *AdminAccountInput) { v.Password = strings.Repeat("字", 129) }, func(v *AdminAccountInput) { v.Reason = " " }, func(v *AdminAccountInput) { v.DataScope = strings.Repeat("字", 81) }} {
		invalid := input
		change(&invalid)
		if _, err := NormalizeAdminAccount(invalid); err == nil {
			t.Fatal("非法输入通过")
		}
	}
}
