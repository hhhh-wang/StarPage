package content

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/video"
)

type CreativeCommand struct {
	CardID         string                    `json:"cardId,omitempty"`
	ThemeID        string                    `json:"themeId,omitempty"`
	VideoInput     *video.CreateProjectInput `json:"videoInput,omitempty"`
	VideoPatch     *video.PatchProjectInput  `json:"videoPatch,omitempty"`
	CardSetInput   *cards.CreateSetInput     `json:"cardSetInput,omitempty"`
	CardSetPatch   *cards.PatchSetInput      `json:"cardSetPatch,omitempty"`
	CardPatch      *cards.PatchCardInput     `json:"cardPatch,omitempty"`
	CardThemeInput *cards.Theme              `json:"cardThemeInput,omitempty"`
}

type CreativeVersions struct {
	ProjectUpdatedAt *time.Time `json:"projectUpdatedAt,omitempty"`
	SetUpdatedAt     *time.Time `json:"setUpdatedAt,omitempty"`
	CardUpdatedAt    *time.Time `json:"cardUpdatedAt,omitempty"`
	ThemeUpdatedAt   *time.Time `json:"themeUpdatedAt,omitempty"`
	ThemeVersion     *int       `json:"themeVersion,omitempty"`
}

type CreativeCommandOptions struct {
	RequestKey        string     `json:"requestKey,omitempty"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

func IsCreativeCommand(operation string) bool {
	switch operation {
	case "create_video", "patch_video", "create_card_set", "patch_card_set", "patch_card", "add_card", "delete_card", "upsert_card_theme", "delete_card_theme":
		return true
	}
	return false
}

func IsCardThemeCommand(operation string) bool {
	return operation == "upsert_card_theme" || operation == "delete_card_theme"
}

func NormalizeCreativeContentCommand(input Command) (Command, error) {
	if !IsCreativeCommand(input.Operation) || input.Creative == nil {
		return input, apperr.BadRequest("请提供视频或卡牌操作参数")
	}
	body, err := json.Marshal(input.Creative)
	if err != nil {
		return input, apperr.BadRequest("创作参数包含不可保存的数据")
	}
	var creative CreativeCommand
	if err := json.Unmarshal(body, &creative); err != nil {
		return input, apperr.BadRequest("创作参数无法读取")
	}
	creative.CardID, creative.ThemeID = strings.TrimSpace(creative.CardID), strings.TrimSpace(creative.ThemeID)
	for _, id := range []string{creative.CardID, creative.ThemeID} {
		if len(id) > 200 || strings.ContainsAny(id, "\x00\r\n") {
			return input, apperr.BadRequest("卡牌或主题标识格式无效")
		}
	}
	count := 0
	for _, present := range []bool{creative.VideoInput != nil, creative.VideoPatch != nil, creative.CardSetInput != nil, creative.CardSetPatch != nil, creative.CardPatch != nil, creative.CardThemeInput != nil} {
		if present {
			count++
		}
	}
	requirePayload := func(present bool) error {
		if !present || count != 1 {
			return apperr.BadRequest("创作操作参数不匹配")
		}
		return nil
	}
	switch input.Operation {
	case "create_video":
		if err := requirePayload(creative.VideoInput != nil); err != nil {
			return input, err
		}
		value, err := video.NormalizeCreateProjectInput(*creative.VideoInput)
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		workInput, err := PrepareWorkInput(CreateWorkInput{Type: WorkTypeVideo, Title: value.Title, Theme: value.Theme, Genre: value.Genre, Style: value.Style, Ratio: value.Ratio, Language: "zh-CN"})
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		value.Title, value.Theme, value.Genre, value.Style = workInput.Title, workInput.Theme, workInput.Genre, workInput.Style
		creative.VideoInput = &value
	case "patch_video":
		if input.WorkID == "" {
			return input, apperr.BadRequest("请提供视频作品标识")
		}
		if err := requirePayload(creative.VideoPatch != nil); err != nil {
			return input, err
		}
		if err := video.ValidatePatch(*creative.VideoPatch); err != nil {
			return input, apperr.BadRequest(err.Error())
		}
	case "create_card_set":
		if err := requirePayload(creative.CardSetInput != nil); err != nil {
			return input, err
		}
		value, err := cards.NormalizeCreateSetInput(*creative.CardSetInput)
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		creative.CardSetInput = &value
	case "patch_card_set":
		if input.WorkID == "" {
			return input, apperr.BadRequest("请提供卡牌套组作品标识")
		}
		if err := requirePayload(creative.CardSetPatch != nil); err != nil {
			return input, err
		}
		if err := cards.ValidateSetPatch(*creative.CardSetPatch); err != nil {
			return input, apperr.BadRequest(err.Error())
		}
	case "patch_card":
		if input.WorkID == "" || creative.CardID == "" {
			return input, apperr.BadRequest("请提供套组和卡牌标识")
		}
		if err := requirePayload(creative.CardPatch != nil); err != nil {
			return input, err
		}
		if err := cards.ValidateCardPatch(*creative.CardPatch); err != nil {
			return input, apperr.BadRequest(err.Error())
		}
	case "add_card", "delete_card":
		if input.WorkID == "" || input.Operation == "delete_card" && creative.CardID == "" || count != 0 {
			return input, apperr.BadRequest("卡牌增删参数不匹配")
		}
	case "upsert_card_theme":
		if err := requirePayload(creative.CardThemeInput != nil); err != nil {
			return input, err
		}
		value, err := cards.NormalizeThemeInput(*creative.CardThemeInput)
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		if err := validateContentURL(value.CoverURL); err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		value.Tags = NormalizeSeriesCreatedTags(value.Tags)
		creative.CardThemeInput = &value
	case "delete_card_theme":
		if creative.ThemeID == "" || count != 0 {
			return input, apperr.BadRequest("请提供要删除的卡牌主题标识")
		}
	}
	input.Creative = &creative
	return input, nil
}
