package content

import (
	"reflect"
	"strings"
	"testing"
)

func TestCurationPreparesIndependentValidatedFields(t *testing.T) {
	work := Work{ID: "work", Title: "作者标题", Tags: []string{"原标签"}, Style: "原风格"}
	tags, style := []string{" 新标签 ", "新标签"}, ""
	next, err := PrepareCuration(work, CurationPatch{Tags: &tags, Style: &style})
	if err != nil || len(next.Tags) != 1 || next.Tags[0] != "新标签" || next.Style != "" || next.Title != work.Title {
		t.Fatal("分类准备错误")
	}
	next.Tags[0] = "后续修改"
	if work.Tags[0] != "原标签" {
		t.Fatal("源数据被修改")
	}
	style = strings.Repeat("长", 41)
	next, err = PrepareCuration(work, CurationPatch{Tags: &tags, Style: &style})
	if err == nil || !reflect.DeepEqual(next, work) {
		t.Fatal("失败留下部分分类")
	}
}
