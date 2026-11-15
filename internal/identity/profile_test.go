package identity

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func profileString(value string) *string { return &value }

func TestPrepareProfilePreservesIdentityAndNormalizesFields(t *testing.T) {
	current := User{ID: "user-test", Role: RoleStudent, Minor: true, OrganizationID: "org-test", Nickname: "原昵称", PreferredContentLanguage: "zh-CN"}
	now := time.Now().UTC()
	next, err := PrepareProfile(current, ProfilePatch{Nickname: profileString("  新昵称  "), Email: profileString(" author@example.invalid "), ExportWatermark: profileString("  星页\n 原创  "), PreferredLang: profileString("en-US")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if next.Nickname != "新昵称" || next.Email != "author@example.invalid" || next.ExportWatermark != "星页 原创" || next.PreferredContentLanguage != "en-US" || !next.UpdatedAt.Equal(now) {
		t.Fatal("字段未规范化")
	}
	if current.Nickname != "原昵称" || next.ID != current.ID || next.Role != current.Role || !next.Minor || next.OrganizationID != current.OrganizationID {
		t.Fatal("输入或不可编辑的身份字段发生改变")
	}
}

func TestPrepareProfileRejectsInvalidPatchWithoutMutation(t *testing.T) {
	current := User{ID: "user-test", Nickname: "原昵称", Bio: "原简介", Email: "original@example.invalid", ExportWatermark: "原水印"}
	patches := []ProfilePatch{
		{Nickname: profileString(" ")},
		{Nickname: profileString(strings.Repeat("星", 25))},
		{Nickname: profileString("新昵称"), Bio: profileString(strings.Repeat("星", 161))},
		{Nickname: profileString("新昵称"), Email: profileString("不是邮箱")},
		{Email: profileString("Name <author@example.invalid>")},
		{Nickname: profileString("新昵称"), PreferredLang: profileString("unsupported")},
		{Nickname: profileString("新昵称"), ExportWatermark: profileString(strings.Repeat("星", 31))},
	}
	for _, patch := range patches {
		before := current
		if _, err := PrepareProfile(current, patch, time.Now()); err == nil {
			t.Fatal("非法字段被接受")
		}
		if !reflect.DeepEqual(current, before) {
			t.Fatal("失败修改了输入")
		}
	}
	next, err := PrepareProfile(current, ProfilePatch{Email: profileString(""), Bio: profileString(""), ExportWatermark: profileString(""), PreferredLang: profileString("")}, time.Now())
	if err != nil || next.Email != "" || next.Bio != "" || next.ExportWatermark != "" {
		t.Fatal("未允许清空可选资料")
	}
}
