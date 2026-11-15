package identity

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestOrgSettingsPreparationValidatesCompleteInputWithoutPartialChanges(t *testing.T) {
	now := time.Now().UTC()
	current := Organization{Name: "原机构", BrandColor: "#123456", UpdatedAt: now, MinorPolicy: &MinorPolicy{AllowUpload: true, DailyGenerationLimit: 10}}
	for _, input := range []OrgSettingsInput{{Name: "新机构", BrandColor: "invalid"}, {Name: "新机构", BrandColor: "#123456", MinorPolicy: &MinorPolicy{DailyGenerationLimit: 101}}, {Name: "新机构", BrandColor: "#123456", Contact: strings.Repeat("星", 31)}} {
		before := *current.MinorPolicy
		if _, err := PrepareOrgSettings(current, input, now); err == nil || current.Name != "原机构" || !reflect.DeepEqual(*current.MinorPolicy, before) {
			t.Fatal("校验失败后出现部分设置变化")
		}
	}
	policy := &MinorPolicy{AllowUpload: false, DailyGenerationLimit: 0}
	next, err := PrepareOrgSettings(current, OrgSettingsInput{Name: "新机构", BrandColor: "#abcdef", MinorPolicy: policy}, now)
	if err != nil || next.Name != "新机构" || next.MinorPolicy.DailyGenerationLimit != 0 || !next.UpdatedAt.After(now) {
		t.Fatal("合法零次数/版本准备错误", err)
	}
	policy.AllowUpload = true
	if next.MinorPolicy.AllowUpload {
		t.Fatal("设置结果共享请求策略指针")
	}
}
