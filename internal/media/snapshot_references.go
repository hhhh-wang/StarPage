package media

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

var referenceCollections = []string{
	"works", "series", "books", "documents", "revisions", "editorCommands", "publicationCommands", "characters", "characterVersions", "publications",
	"videos", "cardsById", "cardThemes", "cardThemeVersions", "jobsById", "exportSources", "videoExportSources", "articles", "banners", "topics",
	"activities", "courses", "orgTemplates", "orgExhibitions", "feedbacks", "presets", "music", "voices", "voiceClones", "printProducts",
}

func FindSnapshotReferences(payload []byte, asset Asset) ([]Reference, error) {
	var state map[string]json.RawMessage
	if err := json.Unmarshal(payload, &state); err != nil {
		return nil, errors.New("素材引用状态无法解析")
	}
	result := make([]Reference, 0)
	for _, collection := range referenceCollections {
		if len(state[collection]) == 0 || string(state[collection]) == "null" {
			continue
		}
		var resources map[string]json.RawMessage
		if err := json.Unmarshal(state[collection], &resources); err != nil {
			return nil, errors.New("素材引用集合无法解析")
		}
		for id, value := range resources {
			var decoded any
			if err := json.Unmarshal(value, &decoded); err != nil {
				return nil, err
			}
			if ReferencesAsset(decoded, asset) {
				result = append(result, Reference{ResourceType: collection, ResourceID: id})
			}
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].ResourceType == result[j].ResourceType {
			return result[i].ResourceID < result[j].ResourceID
		}
		return result[i].ResourceType < result[j].ResourceType
	})
	return result, nil
}

func ReferencesAsset(value any, asset Asset) bool {
	if value == nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		if typed == asset.ID && asset.ID != "" {
			return true
		}
		for _, target := range []string{asset.URL, asset.ThumbURL} {
			if target != "" && (sameAssetURL(typed, target) || htmlReferencesURL(typed, target)) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if ReferencesAsset(item, asset) {
				return true
			}
		}
	case map[string]any:
		for _, item := range typed {
			if ReferencesAsset(item, asset) {
				return true
			}
		}
	default:
		body, err := json.Marshal(value)
		if err != nil {
			return true
		}
		var decoded any
		if json.Unmarshal(body, &decoded) != nil {
			return true
		}
		if _, composite := decoded.(map[string]any); composite {
			return ReferencesAsset(decoded, asset)
		}
		if _, composite := decoded.([]any); composite {
			return ReferencesAsset(decoded, asset)
		}
	}
	return false
}

func htmlReferencesURL(value, target string) bool {
	if !strings.Contains(value, "<") {
		return false
	}
	reader := html.NewTokenizer(strings.NewReader(value))
	for {
		switch reader.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			_, hasAttributes := reader.TagName()
			for hasAttributes {
				key, content, more := reader.TagAttr()
				hasAttributes = more
				switch strings.ToLower(string(key)) {
				case "src", "href", "poster":
					if sameAssetURL(string(content), target) {
						return true
					}
				case "srcset":
					for _, candidate := range strings.Split(string(content), ",") {
						parts := strings.Fields(candidate)
						if len(parts) > 0 && sameAssetURL(parts[0], target) {
							return true
						}
					}
				}
			}
		}
	}
}
