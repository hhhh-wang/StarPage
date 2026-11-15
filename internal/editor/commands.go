package editor

import (
	"fmt"
	"strings"
	"time"
)

const (
	CommandCreateVersion = "create_version"
	CommandRestore       = "restore_version"
	CommandAddPage       = "add_page"
	CommandDeletePage    = "delete_page"
)

type CommandOptions struct {
	ExpectedRevision *int64 `json:"expectedRevision,omitempty"`
	RequestKey       string `json:"requestKey,omitempty"`
}

type CreateVersionInput struct {
	Label            string `json:"label"`
	ExpectedRevision *int64 `json:"expectedRevision,omitempty"`
	RequestKey       string `json:"requestKey,omitempty"`
}

type AddPageInput struct {
	Kind             string `json:"kind"`
	After            string `json:"afterId"`
	Ratio            string `json:"ratio"`
	CopyID           string `json:"copyId"`
	ExpectedRevision *int64 `json:"expectedRevision,omitempty"`
	RequestKey       string `json:"requestKey,omitempty"`
}

type CommandResult struct {
	RequestKey  string    `json:"requestKey,omitempty"`
	WorkID      string    `json:"workId"`
	Operation   string    `json:"operation"`
	Revision    int64     `json:"revision"`
	UpdatedAt   time.Time `json:"updatedAt"`
	CommittedAt time.Time `json:"committedAt"`
	Version     *Revision `json:"version,omitempty"`
	Document    *Document `json:"document,omitempty"`
	Page        *Page     `json:"page,omitempty"`
	Deleted     bool      `json:"deleted,omitempty"`
}

type StoredCommand struct {
	CommandResult
	OwnerID string `json:"ownerId"`
	Digest  string `json:"digest"`
}

type MutationInput struct {
	WorkID    string         `json:"workId"`
	Operation string         `json:"operation"`
	TargetID  string         `json:"targetId,omitempty"`
	Options   CommandOptions `json:"options"`
	Label     string         `json:"label,omitempty"`
	Page      *AddPageInput  `json:"page,omitempty"`
}

func NormalizeCommandOptions(input CommandOptions) (CommandOptions, error) {
	input.RequestKey = strings.TrimSpace(input.RequestKey)
	if input.ExpectedRevision != nil && *input.ExpectedRevision < 1 {
		return input, invalid("expectedRevision", "当前文档版本必须大于零")
	}
	if input.RequestKey != "" {
		if len(input.RequestKey) < 8 || len(input.RequestKey) > 100 {
			return input, invalid("requestKey", "请求标识需为 8–100 个字符")
		}
		for _, char := range input.RequestKey {
			if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_') {
				return input, invalid("requestKey", "请求标识只能包含字母、数字、短横线和下划线")
			}
		}
	}
	return input, nil
}

func CheckCommandRevision(current Document, options CommandOptions) error {
	if options.ExpectedRevision != nil && current.Revision != *options.ExpectedRevision {
		return &RevisionConflictError{Current: current.Revision}
	}
	return nil
}

func PrepareVersion(current Document, input CreateVersionInput, now time.Time, newID func(string) string) (Revision, error) {
	if current.SchemaVersion != DocumentSchemaVersion || current.WorkID == "" || current.Revision < 1 {
		return Revision{}, invalid("document", "当前文档版本或归属无效")
	}
	if err := CheckCommandRevision(current, CommandOptions{ExpectedRevision: input.ExpectedRevision}); err != nil {
		return Revision{}, err
	}
	if err := validateStructure(current); err != nil {
		return Revision{}, err
	}
	label := strings.TrimSpace(input.Label)
	if label == "" {
		label = fmt.Sprintf("手动保存 · 版本 %d", current.Revision)
	}
	if len([]rune(label)) > 120 {
		return Revision{}, invalid("label", "版本名称最多 120 字")
	}
	copy, err := CloneDocument(current)
	if err != nil {
		return Revision{}, err
	}
	if newID == nil {
		return Revision{}, invalid("versionId", "无法生成历史版本标识")
	}
	id := newID("rev")
	if strings.TrimSpace(id) == "" {
		return Revision{}, invalid("versionId", "无法生成历史版本标识")
	}
	return Revision{ID: id, WorkID: current.WorkID, Revision: current.Revision, Document: copy, Label: label, CreatedAt: now.UTC()}, nil
}

func PrepareRestore(current Document, target Revision, options CommandOptions, policy SavePolicy) (Document, error) {
	if err := CheckCommandRevision(current, options); err != nil {
		return Document{}, err
	}
	if target.WorkID != current.WorkID || target.Document.WorkID != current.WorkID || target.Revision != target.Document.Revision {
		return Document{}, invalid("versionId", "历史版本不属于当前作品")
	}
	input, err := CloneDocument(target.Document)
	if err != nil {
		return Document{}, err
	}
	input.Revision = current.Revision
	return PrepareSave(current, input, policy)
}

func PrepareAddPage(current Document, input AddPageInput, policy SavePolicy) (Document, Page, error) {
	if err := CheckCommandRevision(current, CommandOptions{ExpectedRevision: input.ExpectedRevision}); err != nil {
		return Document{}, Page{}, err
	}
	if !validRatio(input.Ratio) {
		return Document{}, Page{}, invalid("ratio", "不支持的画面比例")
	}
	if input.Kind != "" && input.Kind != "cover" && input.Kind != "page" && input.Kind != "back-cover" {
		return Document{}, Page{}, invalid("kind", "不支持的页面类型")
	}
	candidate, err := CloneDocument(current)
	if err != nil {
		return Document{}, Page{}, err
	}
	page := Page{Kind: input.Kind, Ratio: input.Ratio, Objects: []CanvasObject{}}
	if page.Kind == "" {
		page.Kind = "page"
	}
	if page.Ratio == "" {
		page.Ratio = current.Meta.Ratio
	}
	if input.CopyID != "" {
		found := false
		for _, source := range candidate.Pages {
			if source.ID == input.CopyID {
				page, found = source, true
				page.ID = ""
				page.Objects = append([]CanvasObject(nil), source.Objects...)
				for index := range page.Objects {
					page.Objects[index].ID = ""
				}
				break
			}
		}
		if !found {
			return Document{}, Page{}, invalid("copyId", "待复制页面不存在")
		}
	}
	insertAt := len(candidate.Pages)
	if input.After != "" {
		found := false
		for index, existing := range candidate.Pages {
			if existing.ID == input.After {
				insertAt, found = index+1, true
				break
			}
		}
		if !found {
			return Document{}, Page{}, invalid("afterId", "插入位置页面不存在")
		}
	}
	candidate.Pages = append(candidate.Pages, Page{})
	copy(candidate.Pages[insertAt+1:], candidate.Pages[insertAt:])
	candidate.Pages[insertAt] = page
	document, err := PrepareSave(current, candidate, policy)
	if err != nil {
		return Document{}, Page{}, err
	}
	return document, document.Pages[insertAt], nil
}

func PrepareDeletePage(current Document, pageID string, options CommandOptions, policy SavePolicy) (Document, error) {
	if err := CheckCommandRevision(current, options); err != nil {
		return Document{}, err
	}
	if len(current.Pages) <= 1 {
		return Document{}, invalid("pages", "星页至少保留一页")
	}
	copy, err := CloneDocument(current)
	if err != nil {
		return Document{}, err
	}
	index := -1
	for i, page := range copy.Pages {
		if page.ID == pageID {
			index = i
			break
		}
	}
	if index < 0 {
		return Document{}, invalid("pageId", "页面不存在")
	}
	copy.Pages = append(copy.Pages[:index], copy.Pages[index+1:]...)
	// 权益降低后仍允许删页，最终页数不得超过当前已保存页数。
	policy.PageLimit = max(policy.PageLimit, len(current.Pages))
	return PrepareSave(current, copy, policy)
}
