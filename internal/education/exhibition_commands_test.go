package education

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestInstitutionExhibitionCommandExactVersionAndAtomicValidation(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	current := OrgExhibition{ID: "exhibition", OrganizationID: "school", Title: "原展映", WorkIDs: []string{"first"}, CreatedBy: "原创建者", CreatedAt: now.Add(-time.Hour), UpdatedAt: now}
	expected := now.Add(-time.Nanosecond)
	input := InstitutionExhibitionInput{Title: "新展映", WorkIDs: []string{"second"}, ExpectedUpdatedAt: &expected}
	before := current
	if _, err := PrepareInstitutionExhibitionCommand(current, input, map[string]string{"second": "/new-cover.svg"}, now.Add(time.Second)); err == nil {
		t.Fatal("同微秒不同纳秒的旧版本未冲突")
	}
	if !reflect.DeepEqual(current, before) || !reflect.DeepEqual(input.WorkIDs, []string{"second"}) {
		t.Fatal("版本失败修改了原展映或调用方输入")
	}
	expected = now
	next, err := PrepareInstitutionExhibitionCommand(current, input, map[string]string{"second": "/new-cover.svg"}, now.Add(time.Second))
	if err != nil || next.ID != current.ID || next.OrganizationID != current.OrganizationID || next.CreatedBy != current.CreatedBy || !next.CreatedAt.Equal(current.CreatedAt) || next.CoverURL != "/new-cover.svg" {
		t.Fatal("保存未保留原身份、原创建时间或首个作品封面", err)
	}
	input.Sort = -1
	if _, err := PrepareInstitutionExhibitionCommand(current, input, map[string]string{"second": "/new-cover.svg"}, now.Add(time.Second)); err == nil {
		t.Fatal("负排序未拒绝")
	}
}

func TestInstitutionExhibitionWorkSelectionOrderAndRealMembershipEvidence(t *testing.T) {
	values := []string{" first ", "", "second", "first", "second"}
	ids, cover, err := NormalizeInstitutionExhibitionWorks(values, map[string]string{"first": "/first.svg", "second": "/second.svg"})
	if err != nil || !reflect.DeepEqual(ids, []string{"first", "second"}) || cover != "/first.svg" || values[0] != " first " {
		t.Fatal("选择顺序、去重、首封面或原输入被改变", err)
	}
	if _, _, err := NormalizeInstitutionExhibitionWorks([]string{"foreign"}, map[string]string{"first": ""}); err == nil {
		t.Fatal("无当前成员证明的作品未拒绝")
	}
	eligible := map[string]string{}
	values = nil
	for index := 0; index < 51; index++ {
		id := fmt.Sprintf("work-%02d", index)
		eligible[id], values = "", append(values, id)
	}
	if _, _, err := NormalizeInstitutionExhibitionWorks(values[:50], eligible); err != nil {
		t.Fatal("50部有效校内作品被拒绝", err)
	}
	if _, _, err := NormalizeInstitutionExhibitionWorks(values, eligible); err == nil {
		t.Fatal("51部作品未拒绝")
	}
}

func TestInstitutionExhibitionCreateDigestRetainsLegacyOriginalInput(t *testing.T) {
	input := InstitutionExhibitionInput{Title: " 标题 ", WorkIDs: []string{" work ", "work"}, RequestKey: " create-original "}
	normalized, err := NormalizeInstitutionExhibitionInput(input)
	if err != nil || normalized.Title != input.Title || !reflect.DeepEqual(normalized.WorkIDs, input.WorkIDs) || normalized.RequestKey != "create-original" {
		t.Fatal("摘要前修改了旧创建原输入", err)
	}
	legacy, _ := json.Marshal(normalized)
	next, _ := json.Marshal(InstitutionExhibitionDigestValue("exhibition.create", "", normalized))
	if string(legacy) != string(next) {
		t.Fatal("旧创建摘要包络被改变")
	}
	left, _ := json.Marshal(InstitutionExhibitionDigestValue("exhibition.update", "first", normalized))
	right, _ := json.Marshal(InstitutionExhibitionDigestValue("exhibition.update", "second", normalized))
	if string(left) == string(right) {
		t.Fatal("更新摘要未绑定目标展映")
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	current := OrgExhibition{ID: "exhibition", OrganizationID: "school", CreatedAt: now}
	created, err := PrepareInstitutionExhibitionCommand(current, normalized, map[string]string{"work": ""}, now)
	if err != nil || !created.StartAt.Equal(now) || !created.EndAt.Equal(now.AddDate(0, 0, 7)) || created.Status != "draft" {
		t.Fatal("首次默认日期或草稿状态错误", err)
	}
	if !input.StartAt.IsZero() || !input.EndAt.IsZero() || input.RequestKey != " create-original " {
		t.Fatal("默认日期或请求键回写了调用方原输入")
	}
}

func TestInstitutionExhibitionPublishedStateOnlyChangesPrivateArrangement(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	current := OrgExhibition{ID: "exhibition", OrganizationID: "school", CreatedAt: now}
	next, err := PrepareInstitutionExhibitionCommand(current, InstitutionExhibitionInput{Title: "班级展映", WorkIDs: []string{"private-draft"}, Status: "published"}, map[string]string{"private-draft": ""}, now)
	if err != nil || next.Status != "published" || !reflect.DeepEqual(next.WorkIDs, []string{"private-draft"}) {
		t.Fatal("校内私有草稿编排被错误要求公开出版", err)
	}
	result := InstitutionExhibitionCommandResult{Kind: "exhibition.create", RequestKey: "create-original", OrganizationID: "school", ExhibitionID: current.ID, Exhibition: &next, CreatedAt: now, UpdatedAt: next.UpdatedAt}
	if err := ValidateInstitutionExhibitionResult(result, "school", "create-original", "exhibition.create", current.ID); err != nil {
		t.Fatal("真实原结果被拒绝", err)
	}
	if err := ValidateInstitutionExhibitionResult(result, "other-school", "create-original", "exhibition.create", current.ID); err == nil {
		t.Fatal("原结果未绑定机构")
	}
}
