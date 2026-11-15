package media

import (
	"encoding/json"
	"testing"
)

func TestSnapshotReferencesIncludeHTMLThumbnailAndAssetID(t *testing.T) {
	asset := Asset{ID: "asset-test", URL: "https://assets.example.invalid/api/public/v1/assets/asset-test/content", ThumbURL: "https://assets.example.invalid/api/public/v1/assets/asset-test/thumb"}
	state := map[string]any{
		"assets":    map[string]any{asset.ID: asset},
		"articles":  map[string]any{"article-test": map[string]any{"content": `<p>图片</p><img src="` + asset.URL + `?width=720"><video poster="` + asset.ThumbURL + `"></video>`}},
		"jobsById":  map[string]any{"job-test": map[string]any{"parameters": map[string]any{"assetId": asset.ID}}},
		"documents": map[string]any{"work-test": map[string]any{"props": map[string]any{"src": asset.ThumbURL}}},
	}
	body, _ := json.Marshal(state)
	references, err := FindSnapshotReferences(body, asset)
	if err != nil || len(references) != 3 {
		t.Fatal("漏掉富文本、缩略图或 ID 引用，或把素材自己当成引用", references, err)
	}
	if ReferencesAsset(`<p>src="`+asset.URL+`"</p>`, asset) || ReferencesAsset(asset.URL+"-other-file", asset) {
		t.Fatal("正文文字或地址子串被当成资源引用")
	}
}

func TestSnapshotReferenceParseFailureIsExplicit(t *testing.T) {
	if _, err := FindSnapshotReferences([]byte(`{"documents":[]}`), Asset{ID: "asset-test"}); err == nil {
		t.Fatal("损坏的引用集合被当成无引用")
	}
	if !ReferencesAsset(map[string]any{"invalid": func() {}}, Asset{ID: "asset-test"}) {
		t.Fatal("无法解析的结构内容仍允许删除资源")
	}
}
