package editor

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
)

func documentFixture() Document {
	return Document{
		SchemaVersion: 1, WorkID: "work-test", Revision: 7,
		Meta: Meta{Title: "原始标题", Ratio: "4:3"},
		Pages: []Page{{ID: "page-one", Kind: "cover", Ratio: "4:3", Objects: []CanvasObject{{
			ID: "object-one", Type: "text", Width: 200, Height: 80, Visible: true,
			Props: map[string]any{"text": "原始正文", "custom": map[string]any{"enabled": true}},
		}}}},
	}
}

func savePolicy() SavePolicy {
	sequence := 0
	return SavePolicy{PageLimit: 12, FallbackTitle: "备用标题", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), NewID: func(prefix string) string {
		sequence++
		return fmt.Sprintf("%s-%d", prefix, sequence)
	}}
}

func TestPrepareSaveProducesIndependentNormalizedDocument(t *testing.T) {
	current, input := documentFixture(), documentFixture()
	input.WorkID = ""
	input.Meta.Title, input.Meta.Ratio = " ", ""
	input.Pages[0].ID, input.Pages[0].Kind, input.Pages[0].Ratio = "", "", ""
	input.Pages[0].Objects[0].ID = ""
	policy := savePolicy()
	got, err := PrepareSave(current, input, policy)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != 8 || got.WorkID != current.WorkID || !got.UpdatedAt.Equal(policy.Now) {
		t.Fatalf("保存元信息错误：%+v", got)
	}
	if got.Meta.Title != policy.FallbackTitle || got.Meta.Ratio != "4:3" {
		t.Fatalf("默认值错误：%+v", got.Meta)
	}
	page := got.Pages[0]
	if page.ID != "pg-1" || page.Kind != "cover" || page.Ratio != "4:3" || page.BackgroundColor == "" {
		t.Fatalf("页面规范化错误：%+v", page)
	}
	if page.Objects[0].ID != "obj-2" {
		t.Fatal("对象 ID 未生成")
	}
	got.Pages[0].Objects[0].Props["text"] = "更改结果"
	got.Pages[0].Objects[0].Props["custom"].(map[string]any)["enabled"] = false
	if input.Pages[0].Objects[0].Props["text"] != "原始正文" || input.Pages[0].Objects[0].Props["custom"].(map[string]any)["enabled"] != true {
		t.Fatal("输出共享了输入的可变对象")
	}
	if input.Pages[0].ID != "" || input.Revision != 7 || current.Revision != 7 {
		t.Fatal("保存准备修改了输入或当前文档")
	}
}

func TestPrepareSaveRejectsInvalidDocuments(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Document)
	}{
		{"future-schema", func(d *Document) { d.SchemaVersion = 2 }},
		{"wrong-work", func(d *Document) { d.WorkID = "other-work" }},
		{"empty-pages", func(d *Document) { d.Pages = nil }},
		{"duplicate-page", func(d *Document) { d.Pages = append(d.Pages, d.Pages[0]) }},
		{"duplicate-object", func(d *Document) { d.Pages[0].Objects = append(d.Pages[0].Objects, d.Pages[0].Objects[0]) }},
		{"unknown-kind", func(d *Document) { d.Pages[0].Kind = "unknown" }},
		{"unknown-type", func(d *Document) { d.Pages[0].Objects[0].Type = "script" }},
		{"unknown-ratio", func(d *Document) { d.Pages[0].Ratio = "8:5" }},
		{"unknown-meta-ratio", func(d *Document) { d.Meta.Ratio = "8:5" }},
		{"zero-width", func(d *Document) { d.Pages[0].Objects[0].Width = 0 }},
		{"negative-height", func(d *Document) { d.Pages[0].Objects[0].Height = -1 }},
		{"nonfinite-position", func(d *Document) { d.Pages[0].Objects[0].X = math.Inf(1) }},
		{"nan-rotation", func(d *Document) { d.Pages[0].Objects[0].Rotation = math.NaN() }},
		{"negative-layer", func(d *Document) { d.Pages[0].Objects[0].ZIndex = -1 }},
		{"unserializable-props", func(d *Document) { d.Pages[0].Objects[0].Props["invalid"] = make(chan int) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input, current := documentFixture(), documentFixture()
			tc.mutate(&input)
			got, err := PrepareSave(current, input, savePolicy())
			var validation *ValidationError
			if !errors.As(err, &validation) || validation.Field == "" {
				t.Fatalf("应返回结构化校验错误，实际 %v", err)
			}
			if !reflect.DeepEqual(got, Document{}) {
				t.Fatal("失败返回了可提交文档")
			}
			if !reflect.DeepEqual(current, documentFixture()) {
				t.Fatal("失败修改了原文档")
			}
		})
	}
}

func TestPrepareSaveVersionAndEntitlement(t *testing.T) {
	input := documentFixture()
	input.Revision--
	_, err := PrepareSave(documentFixture(), input, savePolicy())
	var conflict *RevisionConflictError
	if !errors.As(err, &conflict) || conflict.Current != 7 {
		t.Fatalf("应返回当前版本冲突：%v", err)
	}
	input = documentFixture()
	for i := 1; i < 13; i++ {
		input.Pages = append(input.Pages, Page{ID: fmt.Sprintf("page-%d", i), Kind: "page", Ratio: "4:3"})
	}
	if _, err := PrepareSave(documentFixture(), input, savePolicy()); err == nil {
		t.Fatal("未拒绝超出免费页数限制")
	}
	policy := savePolicy()
	policy.PageLimit = 30
	got, err := PrepareSave(documentFixture(), input, policy)
	if err != nil || len(got.Pages) != 13 {
		t.Fatalf("合法会员页数应保存：%v", err)
	}
	for i, page := range got.Pages {
		if page.Index != i || page.Objects == nil {
			t.Fatal("页序或空对象列表未规范化")
		}
	}
}

func TestPrepareSaveRejectsIDGeneratorCollision(t *testing.T) {
	input := documentFixture()
	input.Pages = append(input.Pages, Page{ID: "", Kind: "page", Ratio: "4:3"})
	policy := savePolicy()
	policy.NewID = func(string) string { return "page-one" }
	if _, err := PrepareSave(documentFixture(), input, policy); err == nil {
		t.Fatal("未发现生成 ID 冲突")
	}
}
