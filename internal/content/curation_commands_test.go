package content

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCurationCommandNormalizationPreservesClearAndOmittedFields(t *testing.T) {
	style, tags := " 新风格 ", []string{" 读书 ", "读书"}
	at := time.Date(2026, 1, 1, 8, 0, 0, 123, time.FixedZone("test", 8*60*60))
	input := Command{Operation: "curate_work", WorkID: "work", RequestKey: "curation-normalized", CurationPatch: &CurationPatch{Style: &style, Tags: &tags, ExpectedUpdatedAt: &at}}
	next, err := NormalizeCommand(input)
	if err != nil || *next.CurationPatch.Style != "新风格" || !reflect.DeepEqual(*next.CurationPatch.Tags, []string{"读书"}) || next.ExpectedUpdatedAt.Location() != time.UTC || next.ExpectedUpdatedAt.Nanosecond() != at.Nanosecond() {
		t.Fatal("分类参数未按原字段和精确条件时间规范化", err)
	}
	(*next.CurationPatch.Tags)[0], *next.CurationPatch.Style = "后续标签", "后续风格"
	if tags[0] != " 读书 " || style != " 新风格 " {
		t.Fatal("命令规范化修改了调用者输入")
	}
	empty := []string(nil)
	clear, err := NormalizeCommand(Command{Operation: "curate_work", WorkID: "work", RequestKey: "curation-clear-key", CurationPatch: &CurationPatch{Tags: &empty}})
	if err != nil || clear.CurationPatch.Tags == nil || *clear.CurationPatch.Tags == nil {
		t.Fatal("清空标签丢失了与省略字段不同的语义", err)
	}
	keep, err := NormalizeCommand(Command{Operation: "curate_work", WorkID: "work", RequestKey: clear.RequestKey, CurationPatch: &CurationPatch{}})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := CommandDigest(clear)
	b, _ := CommandDigest(keep)
	if a == b {
		t.Fatal("清空与不修改分类生成了相同原输入摘要")
	}
}

func TestSeriesCurationPreservesPlatformFieldsAndAtomicValidation(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 123, time.UTC)
	original := Series{ID: "series", OwnerID: "author", Title: "作者系列", Description: "原说明", CoverURL: "/original-cover", Tags: []string{"旧标签"}, Status: "published", Featured: true, Sort: 9, WorkOrder: []string{"second", "first"}, WorkCount: 2, CreatedAt: at, UpdatedAt: at}
	title, description, status, featured, sort := " 新系列 ", "", "archived", false, 0
	tags := []string{" Read ", "read", "", "图画"}
	next, err := PrepareSeriesCuration(original, SeriesCurationPatch{Title: &title, Description: &description, Status: &status, Featured: &featured, Sort: &sort, Tags: &tags}, at)
	if err != nil || next.Title != "新系列" || next.Description != "" || next.Featured || next.Sort != 0 || next.Status != "archived" || !reflect.DeepEqual(next.Tags, []string{"Read", "图画"}) || next.OwnerID != original.OwnerID || next.CoverURL != original.CoverURL || next.WorkCount != 2 || !reflect.DeepEqual(next.WorkOrder, original.WorkOrder) || !next.UpdatedAt.After(at) {
		t.Fatal("平台整理改变了作者编排或遗漏显式清空/零值", err)
	}
	next.WorkOrder[0], next.Tags[0] = "changed", "changed"
	if original.WorkOrder[0] != "second" || original.Tags[0] != "旧标签" {
		t.Fatal("平台整理共享了作者原切片")
	}
	sort = 10000
	failed, err := PrepareSeriesCuration(original, SeriesCurationPatch{Title: &title, Sort: &sort}, at)
	if err == nil || !reflect.DeepEqual(failed, original) {
		t.Fatal("后续字段校验失败保留了部分修改")
	}
}

func TestSeriesCurationKeepsExistingPlatformTagAndStatusRules(t *testing.T) {
	status, tags := "published", []string{strings.Repeat("长", 21), "read", "READ", ""}
	value, err := PrepareSeriesCuration(Series{}, SeriesCurationPatch{Status: &status, Tags: &tags}, time.Now().UTC())
	if err != nil || value.Status != "published" || !reflect.DeepEqual(value.Tags, []string{tags[0], "read"}) {
		t.Fatal("平台系列被加入作者标签长度或空系列发布的新门槛", err)
	}
	tags = make([]string, 9)
	if _, err := PrepareSeriesCuration(Series{}, SeriesCurationPatch{Tags: &tags}, time.Now().UTC()); err == nil {
		t.Fatal("原输入超过八个标签被静默截断")
	}
}

func TestCurationCommandsRejectMixedTargetsAndVersions(t *testing.T) {
	a, b := time.Now().UTC(), time.Now().UTC().Add(time.Second)
	inputs := []Command{
		{Operation: "curate_work", WorkID: "work", CurationPatch: &CurationPatch{}, WorkPatch: &WorkPatch{}},
		{Operation: "curate_work", WorkID: "work", SeriesID: "series", CurationPatch: &CurationPatch{}},
		{Operation: "curate_series", SeriesID: "series", CurationPatch: &CurationPatch{}},
		{Operation: "curate_series", SeriesID: "series", SeriesCurationPatch: &SeriesCurationPatch{ExpectedUpdatedAt: &a}, ExpectedUpdatedAt: &b},
	}
	for _, input := range inputs {
		if _, err := NormalizeCommand(input); err == nil {
			t.Fatal("整理命令接受了其他目标/作者写参数或矛盾版本")
		}
	}
}
