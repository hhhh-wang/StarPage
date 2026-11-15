package editor

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestEditorCommandCopyPagePreservesSourceAndClonesObjectIdentity(t *testing.T) {
	current := documentFixture()
	current.Pages[0].Objects[0].Props["fontFamily"] = "KaiTi"
	before, err := CloneDocument(current)
	if err != nil {
		t.Fatal(err)
	}
	current.Pages = append(current.Pages, Page{ID: "page-last", Kind: "back-cover", Ratio: "4:3", Objects: []CanvasObject{}})
	input := AddPageInput{CopyID: "page-one", After: "page-one", ExpectedRevision: &current.Revision}
	document, page, err := PrepareAddPage(current, input, savePolicy())
	if err != nil || len(document.Pages) != 3 || page.ID == "page-one" || page.Index != 1 || document.Pages[0].ID != "page-one" || document.Pages[2].ID != "page-last" {
		t.Fatal("复制或插入页序错误", document, page, err)
	}
	if document.Pages[0].Objects[0].ID != "object-one" || page.Objects[0].ID == "object-one" || page.Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("复制页改写原对象或丢失原字体", document.Pages)
	}
	page.Objects[0].Props["text"] = "仅修改副本"
	if current.Pages[0].Objects[0].Props["text"] != before.Pages[0].Objects[0].Props["text"] || current.Pages[0].Objects[0].ID != "object-one" {
		t.Fatal("复制页与原作者内容共享可修改对象")
	}
}

func TestEditorCommandFailurePreservesCurrentDocumentAndOptions(t *testing.T) {
	for _, input := range []AddPageInput{{CopyID: "missing-page"}, {After: "missing-page"}, {Ratio: "5:4"}, {Kind: "wrong-kind"}} {
		current := documentFixture()
		before, _ := CloneDocument(current)
		if _, _, err := PrepareAddPage(current, input, savePolicy()); err == nil || !reflect.DeepEqual(current, before) {
			t.Fatal("无效页操作没有整体拒绝或污染原文档", input, err)
		}
	}
	current := documentFixture()
	old := current.Revision - 1
	var conflict *RevisionConflictError
	if _, _, err := PrepareAddPage(current, AddPageInput{ExpectedRevision: &old}, savePolicy()); !errors.As(err, &conflict) || conflict.Current != current.Revision {
		t.Fatal("旧页操作没有返回当前版本冲突", err)
	}
	for _, key := range []string{"short", "contains space", "标识中文", "request/invalid"} {
		if _, err := NormalizeCommandOptions(CommandOptions{RequestKey: key}); err == nil {
			t.Fatal("错误请求标识未被拒绝", key)
		}
	}
}

func TestEditorCommandRestoreAndManualVersionKeepOriginalHistory(t *testing.T) {
	current := documentFixture()
	policy := savePolicy()
	original, err := PrepareVersion(current, CreateVersionInput{Label: " 原手动版本 "}, policy.Now, policy.NewID)
	if err != nil || original.Automatic || original.Label != "原手动版本" || original.Document.Revision != current.Revision {
		t.Fatal("手动历史没有保留当前版本", original, err)
	}
	current.Meta.Title = "之后的编辑"
	current.Revision++
	restored, err := PrepareRestore(current, original, CommandOptions{ExpectedRevision: &current.Revision}, policy)
	if err != nil || restored.Revision != current.Revision+1 || restored.Meta.Title != original.Document.Meta.Title {
		t.Fatal("恢复没有在当前版本后创建新文档", restored, err)
	}
	restored.Pages[0].Objects[0].Props["text"] = "恢复后新正文"
	if original.Document.Pages[0].Objects[0].Props["text"] != "原始正文" {
		t.Fatal("恢复后修改污染不可变原历史")
	}
	policy.PageLimit = 0
	if _, err := PrepareRestore(current, original, CommandOptions{}, policy); err == nil {
		t.Fatal("恢复绕过当前页数权益")
	}
}

func TestEditorCommandDeleteAllowsReducingPagesAfterMembershipDowngrade(t *testing.T) {
	current := documentFixture()
	current.Pages = append(current.Pages, Page{ID: "page-last", Kind: "page", Ratio: "4:3", Objects: []CanvasObject{}})
	policy := savePolicy()
	policy.PageLimit = 1
	document, err := PrepareDeletePage(current, "page-last", CommandOptions{ExpectedRevision: &current.Revision}, policy)
	if err != nil || len(document.Pages) != 1 || document.Pages[0].Index != 0 || document.Revision != current.Revision+1 {
		t.Fatal("会员降级后不能删页或页序版本错误", document, err)
	}
	if _, err := PrepareDeletePage(document, "page-one", CommandOptions{}, policy); err == nil {
		t.Fatal("允许删除最后一页")
	}
	if len(current.Pages) != 2 {
		t.Fatal("删页修改了传入的当前文档")
	}
}

func TestEditorCommandRevisionOverflowDoesNotWrapOrChangeDocument(t *testing.T) {
	current := documentFixture()
	current.Revision = math.MaxInt64
	before, _ := CloneDocument(current)
	if _, _, err := PrepareAddPage(current, AddPageInput{}, savePolicy()); err == nil || !reflect.DeepEqual(current, before) {
		t.Fatal("极限文档版本发生溢出或改变原文档", err)
	}
}
