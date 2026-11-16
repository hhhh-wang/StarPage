package content

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
)

type Command struct {
	Operation           string                 `json:"operation"`
	RequestKey          string                 `json:"requestKey"`
	WorkID              string                 `json:"workId,omitempty"`
	SeriesID            string                 `json:"seriesId,omitempty"`
	CharacterID         string                 `json:"characterId,omitempty"`
	VersionID           string                 `json:"versionId,omitempty"`
	ExpectedUpdatedAt   *time.Time             `json:"expectedUpdatedAt,omitempty"`
	WorkInput           *CreateWorkInput       `json:"workInput,omitempty"`
	WorkPatch           *WorkPatch             `json:"workPatch,omitempty"`
	SeriesInput         *SeriesInput           `json:"seriesInput,omitempty"`
	SeriesPatch         *SeriesPatch           `json:"seriesPatch,omitempty"`
	WorkOrder           []string               `json:"workOrder,omitempty"`
	BookPatch           *BookPatch             `json:"bookPatch,omitempty"`
	CharacterInput      *CreateCharacterInput  `json:"characterInput,omitempty"`
	LibraryInput        *LibraryCharacterInput `json:"libraryInput,omitempty"`
	CurationPatch       *CurationPatch         `json:"curationPatch,omitempty"`
	SeriesCurationPatch *SeriesCurationPatch   `json:"seriesCurationPatch,omitempty"`
	Creative            *CreativeCommand       `json:"creative,omitempty"`
}

type CreatedCharacter struct {
	Character
	BookUpdatedAt time.Time `json:"bookUpdatedAt"`
}

type CommandResult struct {
	RequestKey       string            `json:"requestKey"`
	Operation        string            `json:"operation"`
	WorkID           string            `json:"workId,omitempty"`
	SeriesID         string            `json:"seriesId,omitempty"`
	CharacterID      string            `json:"characterId,omitempty"`
	CardID           string            `json:"cardId,omitempty"`
	ThemeID          string            `json:"themeId,omitempty"`
	Work             *Work             `json:"work,omitempty"`
	Book             *Book             `json:"book,omitempty"`
	Document         *editor.Document  `json:"document,omitempty"`
	Series           *Series           `json:"series,omitempty"`
	Video            *video.Project    `json:"video,omitempty"`
	CardSet          *cards.Project    `json:"cardSet,omitempty"`
	Character        *CreatedCharacter `json:"character,omitempty"`
	LibraryCharacter *LibraryCharacter `json:"libraryCharacter,omitempty"`
	Card             *cards.Card       `json:"card,omitempty"`
	CardTheme        *cards.Theme      `json:"cardTheme,omitempty"`
	Changed          bool              `json:"changed"`
	Purged           bool              `json:"purged,omitempty"`
	UpdatedAt        time.Time         `json:"updatedAt"`
}

type StoredCommand struct {
	CommandResult
	ActorKind string   `json:"actorKind"`
	ActorID   string   `json:"actorId"`
	OwnerID   string   `json:"ownerId"`
	Digest    string   `json:"digest"`
	WorkIDs   []string `json:"workIds,omitempty"`
}

type ArtworkSpec struct {
	OwnerID        string `json:"ownerId"`
	OrganizationID string `json:"organizationId,omitempty"`
	Prompt         string `json:"prompt"`
	Style          string `json:"style"`
	Ratio          string `json:"ratio"`
}

type CommandPreparation struct {
	Command          Command           `json:"command"`
	Result           *CommandResult    `json:"result,omitempty"`
	Artwork          *ArtworkSpec      `json:"artwork,omitempty"`
	WorkUpdatedAt    *time.Time        `json:"workUpdatedAt,omitempty"`
	BookUpdatedAt    *time.Time        `json:"bookUpdatedAt,omitempty"`
	LibraryUpdatedAt *time.Time        `json:"libraryUpdatedAt,omitempty"`
	CreativeVersions *CreativeVersions `json:"creativeVersions,omitempty"`
}

type CommandArtwork struct {
	ID             string    `json:"id"`
	OwnerID        string    `json:"ownerId"`
	OrganizationID string    `json:"organizationId,omitempty"`
	URL            string    `json:"url"`
	MimeType       string    `json:"mimeType"`
	Hash           string    `json:"hash"`
	Size           int64     `json:"size"`
	CreatedAt      time.Time `json:"createdAt"`
	StorageKey     string    `json:"-"`
}

type CommandRuntime struct {
	Artwork          *CommandArtwork
	WorkUpdatedAt    *time.Time
	BookUpdatedAt    *time.Time
	LibraryUpdatedAt *time.Time
	CreativeVersions *CreativeVersions
}

type CommandRepository interface {
	PrepareContentCommand(context.Context, identity.Actor, Command) (*CommandPreparation, error)
	ApplyContentCommand(context.Context, identity.Actor, Command, CommandRuntime) (*CommandResult, error)
	LoadContentCommand(context.Context, identity.Actor, string) (*CommandResult, error)
}

// The caller supplies the current persisted actor, including its current role.
func VisibleCommandResult(value *CommandResult, actor identity.Actor) *CommandResult {
	if value == nil {
		return nil
	}
	result := *value
	if actor.AdminID != "" && !identity.HasAdminPermission(actor.Role, "works.preview") {
		result.Book, result.Document, result.Video, result.CardSet, result.Character, result.LibraryCharacter, result.Card = nil, nil, nil, nil, nil, nil, nil
	}
	return &result
}

func NormalizeCommand(input Command) (Command, error) {
	input.Operation = strings.TrimSpace(input.Operation)
	input.WorkID, input.SeriesID, input.CharacterID, input.VersionID = strings.TrimSpace(input.WorkID), strings.TrimSpace(input.SeriesID), strings.TrimSpace(input.CharacterID), strings.TrimSpace(input.VersionID)
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: input.RequestKey})
	if err != nil {
		return input, err
	}
	input.RequestKey = options.RequestKey
	if input.ExpectedUpdatedAt != nil {
		if input.ExpectedUpdatedAt.IsZero() {
			return input, apperr.BadRequest("原更新时间无效")
		}
		at := input.ExpectedUpdatedAt.UTC()
		input.ExpectedUpdatedAt = &at
	}
	if input.RequestKey == "" {
		input.RequestKey = idgen.New("content")
	}
	for _, id := range []string{input.WorkID, input.SeriesID, input.CharacterID, input.VersionID} {
		if len(id) > 200 || strings.ContainsAny(id, "\x00\r\n") {
			return input, apperr.BadRequest("内容标识格式无效")
		}
	}
	switch input.Operation {
	case "create_work":
		if input.WorkInput == nil {
			return input, apperr.BadRequest("请提供作品创建参数")
		}
		prepared, err := PrepareWorkInput(*input.WorkInput)
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		input.WorkInput = &prepared
	case "patch_work":
		if input.WorkID == "" || input.WorkPatch == nil {
			return input, apperr.BadRequest("请提供作品和修改参数")
		}
	case "delete_work", "restore_work", "purge_work", "duplicate_work":
		if input.WorkID == "" {
			return input, apperr.BadRequest("请提供作品标识")
		}
	case "create_series":
		if input.SeriesInput == nil {
			return input, apperr.BadRequest("请提供系列创建参数")
		}
		prepared, err := PrepareSeriesInput(*input.SeriesInput)
		if err != nil {
			return input, apperr.BadRequest(err.Error())
		}
		input.SeriesInput = &prepared
	case "patch_series":
		if input.SeriesID == "" || input.SeriesPatch == nil {
			return input, apperr.BadRequest("请提供系列和修改参数")
		}
	case "reorder_series":
		if input.SeriesID == "" || len(input.WorkOrder) == 0 || len(input.WorkOrder) > 10000 {
			return input, apperr.BadRequest("请提供系列内作品顺序")
		}
	case "patch_book":
		if input.WorkID == "" || input.BookPatch == nil {
			return input, apperr.BadRequest("请提供星页和创作设定")
		}
	case "add_character":
		if input.WorkID == "" || input.CharacterInput == nil || strings.TrimSpace(input.CharacterInput.Name) == "" {
			return input, apperr.BadRequest("角色名称不能为空")
		}
	case "delete_character", "use_library_character":
		if input.WorkID == "" || input.CharacterID == "" {
			return input, apperr.BadRequest("请提供星页和角色标识")
		}
	case "create_library_character", "patch_library_character", "delete_library_character", "restore_library_character", "duplicate_library_character":
		return NormalizeLibraryCommand(input)
	case "curate_work", "curate_series":
		return NormalizeCurationCommand(input)
	case "create_video", "patch_video", "create_card_set", "patch_card_set", "patch_card", "add_card", "delete_card", "upsert_card_theme", "delete_card_theme":
		return NormalizeCreativeContentCommand(input)
	default:
		return input, apperr.BadRequest("不支持的内容操作")
	}
	return input, nil
}

func CommandDigest(input Command) (string, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return "", apperr.BadRequest("内容命令包含不可保存的数据")
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]), nil
}

func DefaultWorkTitle(kind string) string {
	switch kind {
	case WorkTypeVideo:
		return "未命名视频"
	case WorkTypeImage:
		return "未命名图片"
	case WorkTypeCard:
		return "未命名卡组"
	case WorkTypeAudio:
		return "未命名音频"
	default:
		return "未命名星页"
	}
}
