package editor

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + "：" + e.Message }

type RevisionConflictError struct {
	Current int64
}

func (e *RevisionConflictError) Error() string {
	return fmt.Sprintf("文档已在其他窗口更新为版本 %d，请刷新后合并", e.Current)
}

type SavePolicy struct {
	PageLimit     int
	FallbackTitle string
	Now           time.Time
	NewID         func(prefix string) string
}

func CloneDocument(document Document) (Document, error) {
	body, err := json.Marshal(document)
	if err != nil {
		return Document{}, invalid("document", "包含不可保存的数据")
	}
	var result Document
	if err := json.Unmarshal(body, &result); err != nil {
		return Document{}, invalid("document", "文档内容无法读取")
	}
	return result, nil
}

// PrepareSave 构造可提交的独立快照，不修改输入和当前文档；权限和提交原子性由调用用例保证。
func PrepareSave(current, input Document, policy SavePolicy) (Document, error) {
	if current.Revision < 1 || current.Revision == math.MaxInt64 {
		return Document{}, invalid("revision", "文档版本无法继续保存")
	}
	if input.Revision != current.Revision {
		return Document{}, &RevisionConflictError{Current: current.Revision}
	}
	if input.SchemaVersion != DocumentSchemaVersion {
		return Document{}, invalid("schemaVersion", "不支持的文档版本")
	}
	if input.WorkID != "" && input.WorkID != current.WorkID {
		return Document{}, invalid("workId", "文档与当前作品不匹配")
	}
	if len(input.Pages) == 0 {
		return Document{}, invalid("pages", "星页至少需要一页")
	}
	limit := min(policy.PageLimit, 200)
	if limit <= 0 || len(input.Pages) > limit {
		return Document{}, invalid("pages", fmt.Sprintf("当前会员权益最多支持 %d 页", max(0, limit)))
	}
	if err := validateStructure(input); err != nil {
		return Document{}, err
	}
	body, err := json.Marshal(input)
	if err != nil {
		return Document{}, invalid("document", "包含不可保存的数据")
	}
	var result Document
	if err := json.Unmarshal(body, &result); err != nil {
		return Document{}, invalid("document", "文档内容无法读取")
	}
	result.WorkID = current.WorkID
	result.Revision = current.Revision + 1
	result.UpdatedAt = policy.Now.UTC()
	if strings.TrimSpace(result.Meta.Title) == "" {
		result.Meta.Title = policy.FallbackTitle
	}
	if result.Meta.Ratio == "" {
		result.Meta.Ratio = "4:3"
	}
	for index := range result.Pages {
		page := &result.Pages[index]
		if page.ID == "" {
			if policy.NewID == nil {
				return Document{}, invalid("pages.id", "缺少页面标识")
			}
			page.ID = policy.NewID("pg")
			if strings.TrimSpace(page.ID) == "" {
				return Document{}, invalid("pages.id", "无法生成页面标识")
			}
		}
		page.Index = index
		if page.Ratio == "" {
			page.Ratio = "4:3"
		}
		if page.Kind == "" {
			page.Kind = "page"
			if index == 0 {
				page.Kind = "cover"
			}
		}
		if page.BackgroundColor == "" {
			page.BackgroundColor = "#FFF8EE"
		}
		if page.Objects == nil {
			page.Objects = []CanvasObject{}
		}
		for objectIndex := range page.Objects {
			object := &page.Objects[objectIndex]
			if object.ID == "" {
				if policy.NewID == nil {
					return Document{}, invalid("pages.objects.id", "缺少对象标识")
				}
				object.ID = policy.NewID("obj")
				if strings.TrimSpace(object.ID) == "" {
					return Document{}, invalid("pages.objects.id", "无法生成对象标识")
				}
			}
			if object.Props == nil {
				object.Props = map[string]any{}
			}
		}
	}
	// 生成的标识也参与唯一性检查，避免错误的 ID 适配器污染文档。
	if err := validateStructure(result); err != nil {
		return Document{}, err
	}
	return result, nil
}

func invalid(field, message string) error { return &ValidationError{Field: field, Message: message} }

func validRatio(ratio string) bool {
	switch ratio {
	case "", "4:3", "1:1", "3:4", "16:9", "9:16":
		return true
	default:
		return false
	}
}

func validateStructure(document Document) error {
	if !validRatio(document.Meta.Ratio) {
		return invalid("meta.ratio", "不支持的画面比例")
	}
	pages, objects := map[string]bool{}, map[string]bool{}
	for pageIndex, page := range document.Pages {
		field := fmt.Sprintf("pages[%d]", pageIndex)
		if page.ID != "" {
			if pages[page.ID] {
				return invalid(field+".id", "页面标识重复")
			}
			pages[page.ID] = true
		}
		if !validRatio(page.Ratio) {
			return invalid(field+".ratio", "不支持的画面比例")
		}
		switch page.Kind {
		case "", "cover", "page", "back-cover":
		default:
			return invalid(field+".kind", "不支持的页面类型")
		}
		for objectIndex, object := range page.Objects {
			objectField := fmt.Sprintf("%s.objects[%d]", field, objectIndex)
			if object.ID != "" {
				if objects[object.ID] {
					return invalid(objectField+".id", "对象标识重复")
				}
				objects[object.ID] = true
			}
			switch object.Type {
			case "text", "image", "shape", "icon", "sticker":
			default:
				return invalid(objectField+".type", "不支持的对象类型")
			}
			for _, value := range []float64{object.X, object.Y, object.Width, object.Height, object.Rotation} {
				if math.IsNaN(value) || math.IsInf(value, 0) {
					return invalid(objectField, "位置、尺寸和旋转必须是有限数字")
				}
			}
			if object.Width <= 0 || object.Height <= 0 {
				return invalid(objectField, "对象宽高必须大于零")
			}
			if object.ZIndex < 0 {
				return invalid(objectField+".zIndex", "图层层级不能为负数")
			}
		}
	}
	return nil
}
