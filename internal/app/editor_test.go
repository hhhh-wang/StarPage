package app

import (
	"errors"
	"net/http"
	"reflect"
	"sync"
	"testing"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func editorServiceFixture() *Service {
	return &Service{
		works: map[string]*content.Work{"work-test": {ID: "work-test", OwnerID: "owner-test", Title: "原始作品", PageCount: 1, Ratio: "4:3"}},
		documents: map[string]*editor.Document{"work-test": {
			SchemaVersion: 1, WorkID: "work-test", Revision: 1, Meta: editor.Meta{Title: "原始作品", Ratio: "4:3"},
			Pages: []editor.Page{{ID: "page-test", Kind: "cover", Ratio: "4:3", Objects: []editor.CanvasObject{{ID: "object-test", Type: "text", Width: 200, Height: 100, Visible: true, Props: map[string]any{"text": "原文"}}}}},
		}},
		revisions: map[string][]*editor.Revision{},
	}
}

func TestSaveDocumentFailureDoesNotModifyAggregate(t *testing.T) {
	cases := []struct {
		name, actor string
		status      int
		mutate      func(*editor.Document)
	}{
		{"ownership", "other-test", http.StatusForbidden, func(*editor.Document) {}},
		{"conflict", "owner-test", http.StatusConflict, func(d *editor.Document) { d.Revision = 0 }},
		{"schema", "owner-test", http.StatusBadRequest, func(d *editor.Document) { d.SchemaVersion = 5 }},
		{"duplicate", "owner-test", http.StatusBadRequest, func(d *editor.Document) { d.Pages = append(d.Pages, d.Pages[0]) }},
		{"geometry", "owner-test", http.StatusBadRequest, func(d *editor.Document) { d.Pages[0].Objects[0].Height = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := editorServiceFixture()
			beforeWork, beforeDocument := copyValue(*s.works["work-test"]), copyValue(*s.documents["work-test"])
			input := copyValue(beforeDocument)
			input.Meta.Title = "未提交的标题"
			tc.mutate(&input)
			_, err := s.SaveDocument(tc.actor, "work-test", input)
			var appErr *apperr.Error
			if !errors.As(err, &appErr) || appErr.Status != tc.status {
				t.Fatalf("错误状态不符：%v", err)
			}
			if !reflect.DeepEqual(beforeWork, *s.works["work-test"]) || !reflect.DeepEqual(beforeDocument, *s.documents["work-test"]) || len(s.revisions["work-test"]) != 0 {
				t.Fatal("失败部分修改了文档、作品或版本")
			}
		})
	}
}

func TestSaveDocumentCreatesImmutableRevision(t *testing.T) {
	s := editorServiceFixture()
	input := copyValue(*s.documents["work-test"])
	input.Meta.Title = "保存的作品"
	result, err := s.SaveDocument("owner-test", "work-test", input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Revision != 2 || s.works["work-test"].Title != input.Meta.Title || len(s.revisions["work-test"]) != 1 {
		t.Fatal("没有同时提交作品、文档与版本")
	}
	input.Pages[0].Objects[0].Props["text"] = "修改请求对象"
	s.documents["work-test"].Pages[0].Objects[0].Props["text"] = "后续编辑"
	if s.revisions["work-test"][0].Document.Pages[0].Objects[0].Props["text"] != "原文" {
		t.Fatal("已保存版本被后续修改影响")
	}
}

func TestConcurrentSaveOnlyOneRevisionWins(t *testing.T) {
	s := editorServiceFixture()
	input := copyValue(*s.documents["work-test"])
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.SaveDocument("owner-test", "work-test", input); results <- err }()
	}
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		var appErr *apperr.Error
		if errors.As(err, &appErr) && appErr.Status == http.StatusConflict {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 || s.documents["work-test"].Revision != 2 || len(s.revisions["work-test"]) != 1 {
		t.Fatal("并发保存未保持一次成功和一次冲突")
	}
}
