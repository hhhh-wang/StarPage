package content

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWorkPatchValidationKeepsOriginalFieldsAndTags(t *testing.T) {
	before := Work{Title: "原标题", Tags: []string{"原标签"}, UpdatedAt: time.Now().UTC()}
	title, unsafeCover := "有效的新标题", "javascript:alert(1)"
	if _, err := PrepareWorkPatch(before, WorkPatch{Title: &title, CoverURL: &unsafeCover}, time.Now().UTC()); err == nil || before.Title != "原标题" || before.Tags[0] != "原标签" {
		t.Fatal("后续验证失败改变了源作品")
	}
	tags := []string{" 新标签 ", "新标签"}
	next, err := PrepareWorkPatch(before, WorkPatch{Tags: &tags}, before.UpdatedAt.Add(-time.Second))
	if err != nil || len(next.Tags) != 1 || !next.UpdatedAt.After(before.UpdatedAt) {
		t.Fatal("标签规范化或回退时钟的修改版本错误", err)
	}
	tags[0], next.Tags[0] = "改请求", "改结果"
	if before.Tags[0] != "原标签" {
		t.Fatal("请求或结果与原作品共享标签切片")
	}
}

func TestWorkAndSeriesInputRejectInvalidLengthsAndRatios(t *testing.T) {
	for _, input := range []CreateWorkInput{{Type: "unsupported"}, {Ratio: "unknown"}, {Title: strings.Repeat("星", 81)}, {Tags: []string{""}}, {Tags: make([]string, 13)}} {
		if _, err := PrepareWorkInput(input); err == nil {
			t.Fatal("无效的创作输入被静默转换")
		}
	}
	valid, err := PrepareWorkInput(CreateWorkInput{Type: "book", Ratio: " 4:3 ", Title: " 星页 ", Tags: []string{"故事", "故事"}})
	if err != nil || valid.Title != "星页" || valid.Ratio != "4:3" || !reflect.DeepEqual(valid.Tags, []string{"故事"}) {
		t.Fatal("合法创作输入没有完整规范化", err)
	}
	if _, err := PrepareSeriesInput(SeriesInput{Title: "系列", Description: strings.Repeat("说", 301)}); err == nil {
		t.Fatal("超长系列说明被截断后保存")
	}
}

func TestSeriesPatchDoesNotMutateOnLaterStatusFailure(t *testing.T) {
	before := Series{Title: "原系列", Tags: []string{"故事"}, WorkOrder: []string{"work-one"}}
	title, status := "新系列", "invalid"
	if _, err := PrepareSeriesPatch(before, SeriesPatch{Title: &title, Status: &status}, time.Now().UTC()); err == nil || before.Title != "原系列" {
		t.Fatal("后续状态失败留下前置字段修改")
	}
	order := []string{"work-two", "work-one"}
	next, err := PrepareSeriesPatch(before, SeriesPatch{WorkOrder: &order}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	order[0], next.WorkOrder[1] = "改请求", "改结果"
	if before.WorkOrder[0] != "work-one" {
		t.Fatal("系列顺序没有独立复制")
	}
}
