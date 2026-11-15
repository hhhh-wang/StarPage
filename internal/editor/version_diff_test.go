package editor

import (
	"fmt"
	"strings"
	"testing"
)

func TestEditorVersionDiffSummaryHasOneSharedSixtyPageLimit(t *testing.T) {
	base := documentFixture()
	current, err := CloneDocument(base)
	if err != nil {
		t.Fatal(err)
	}
	base.Pages, current.Pages = []Page{}, []Page{}
	for index := range 80 {
		base.Pages = append(base.Pages, Page{ID: fmt.Sprintf("removed-%d", index), Ratio: "4:3"})
		current.Pages = append(current.Pages, Page{ID: fmt.Sprintf("added-%d", index), Ratio: "4:3"})
	}
	for index := range 20 {
		id := fmt.Sprintf("changed-%d", index)
		base.Pages = append(base.Pages, Page{ID: id, Ratio: "4:3", Narration: "原旁白"})
		current.Pages = append(current.Pages, Page{ID: id, Ratio: "4:3", Narration: "更新旁白"})
	}
	current.Meta.Title = strings.Repeat("新", 140)
	result, err := CompareVersion(current, Revision{WorkID: base.WorkID, Revision: base.Revision, Document: base, Label: "原文档"})
	if err != nil || !result.Truncated || len(result.PagesAdded)+len(result.PagesRemoved)+len(result.PagesModified) != 60 {
		t.Fatal("分页摘要没有合计限制60项", result, err)
	}
	if len(result.MetaChanges) != 1 || len([]rune(result.MetaChanges[0].After)) != 121 || !strings.HasSuffix(result.MetaChanges[0].After, "…") {
		t.Fatal("中文字段摘要没有保留截断提示", result.MetaChanges)
	}
}
