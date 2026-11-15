package editor

import (
	"fmt"
	"reflect"
	"strings"
)

func CompareVersion(current Document, target Revision) (*VersionDiff, error) {
	if current.WorkID == "" || target.WorkID != current.WorkID || target.Document.WorkID != current.WorkID || target.Revision != target.Document.Revision {
		return nil, invalid("versionId", "历史版本与当前作品不匹配")
	}
	diff := &VersionDiff{BaseRevision: target.Revision, TargetRevision: current.Revision, BaseLabel: target.Label, TargetLabel: fmt.Sprintf("当前草稿 · 版本 %d", current.Revision), MetaChanges: []VersionFieldChange{}, PagesAdded: []VersionPageChange{}, PagesRemoved: []VersionPageChange{}, PagesModified: []VersionPageChange{}}
	for _, field := range []struct{ name, before, after string }{
		{"标题", target.Document.Meta.Title, current.Meta.Title}, {"作者", target.Document.Meta.Author, current.Meta.Author},
		{"机构", target.Document.Meta.Institution, current.Meta.Institution}, {"风格", target.Document.Meta.Style, current.Meta.Style},
		{"比例", target.Document.Meta.Ratio, current.Meta.Ratio}, {"语言", target.Document.Meta.Language, current.Meta.Language}, {"题献", target.Document.Meta.Dedication, current.Meta.Dedication},
	} {
		if field.before != field.after {
			diff.MetaChanges = append(diff.MetaChanges, VersionFieldChange{Field: field.name, Before: versionFieldText(field.before), After: versionFieldText(field.after)})
		}
	}
	basePages, currentPages := map[string]Page{}, map[string]Page{}
	for _, page := range target.Document.Pages {
		basePages[page.ID] = page
	}
	for _, page := range current.Pages {
		currentPages[page.ID] = page
	}
	for index, page := range target.Document.Pages {
		if _, exists := currentPages[page.ID]; !exists {
			diff.PagesRemoved = append(diff.PagesRemoved, VersionPageChange{PageID: page.ID, Index: index, Kind: page.Kind, Changes: []string{}})
		}
	}
	for index, page := range current.Pages {
		base, exists := basePages[page.ID]
		if !exists {
			diff.PagesAdded = append(diff.PagesAdded, VersionPageChange{PageID: page.ID, Index: index, Kind: page.Kind, Changes: []string{}})
			continue
		}
		changes, added, removed, changed := compareVersionPages(base, page)
		if len(changes) > 0 {
			diff.PagesModified = append(diff.PagesModified, VersionPageChange{PageID: page.ID, Index: index, Kind: page.Kind, Changes: changes, ObjectsAdded: added, ObjectsRemoved: removed, ObjectsChanged: changed})
		}
	}
	if len(diff.PagesAdded)+len(diff.PagesRemoved)+len(diff.PagesModified) > 60 {
		diff.Truncated = true
		remaining := 60
		for _, values := range []*[]VersionPageChange{&diff.PagesAdded, &diff.PagesRemoved, &diff.PagesModified} {
			count := min(len(*values), remaining)
			*values = (*values)[:count]
			remaining -= count
		}
	}
	return diff, nil
}

func versionFieldText(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	return string(runes)
}

func compareVersionPages(before, after Page) ([]string, int, int, int) {
	changes := []string{}
	for _, field := range []struct{ name, before, after string }{
		{"旁白", before.Narration, after.Narration}, {"页面类型", before.Kind, after.Kind}, {"比例", before.Ratio, after.Ratio},
		{"背景", before.Background, after.Background}, {"背景色", before.BackgroundColor, after.BackgroundColor}, {"配音", before.AudioURL, after.AudioURL}, {"背景音乐", before.MusicID, after.MusicID},
	} {
		if field.before != field.after {
			changes = append(changes, field.name+"已修改")
		}
	}
	beforeObjects, afterObjects := map[string]CanvasObject{}, map[string]CanvasObject{}
	for _, object := range before.Objects {
		beforeObjects[object.ID] = object
	}
	for _, object := range after.Objects {
		afterObjects[object.ID] = object
	}
	added, removed, changed := 0, 0, 0
	for id := range afterObjects {
		if _, exists := beforeObjects[id]; !exists {
			added++
		}
	}
	for id, object := range beforeObjects {
		if current, exists := afterObjects[id]; !exists {
			removed++
		} else if !reflect.DeepEqual(object, current) {
			changed++
		}
	}
	for _, value := range []struct {
		label string
		count int
	}{{"新增", added}, {"删除", removed}, {"修改", changed}} {
		if value.count > 0 {
			changes = append(changes, fmt.Sprintf("%s %d 个对象", value.label, value.count))
		}
	}
	return changes, added, removed, changed
}
