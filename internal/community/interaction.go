package community

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

const InteractionRetention = 7 * 24 * time.Hour

type Interaction struct {
	PublicationID string
	Kind          string
	Content       string
	RequestKey    string
}

type InteractionResult struct {
	Toggle  *ToggleResult
	Comment *Comment
}

// 留言只记录 ID，重放时按当前可见性重新读取，避免回执保留已撤下的正文。
type InteractionReceipt struct {
	Toggle    *ToggleResult `json:"toggle,omitempty"`
	CommentID string        `json:"commentId,omitempty"`
}

type PrepareComment func(*identity.User, Interaction, time.Time) Comment

type InteractionRepository interface {
	ApplyInteraction(context.Context, identity.Actor, Interaction, PrepareComment) (*InteractionResult, error)
}

func (input Interaction) Normalize() (Interaction, error) {
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: input.RequestKey})
	if err != nil {
		return input, apperr.BadRequest(err.Error())
	}
	input.RequestKey = options.RequestKey
	input.Content = strings.TrimSpace(input.Content)
	switch input.Kind {
	case "comment":
		if size := len([]rune(input.Content)); size < 2 || size > 300 {
			return input, apperr.BadRequest("评论长度需在 2-300 个字符之间")
		}
	case "like", "favorite":
		input.Content = ""
	default:
		return input, apperr.BadRequest("互动类型无效")
	}
	return input, nil
}

func (input Interaction) ReceiptKey(userID string) string {
	if input.RequestKey == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(userID + "\x00" + input.RequestKey))
	return "community:" + hex.EncodeToString(sum[:])
}

func (input Interaction) Digest() string {
	sum := sha256.Sum256([]byte(input.Kind + "\x00" + input.PublicationID + "\x00" + input.Content))
	return hex.EncodeToString(sum[:])
}

func (result InteractionResult) Receipt() InteractionReceipt {
	receipt := InteractionReceipt{Toggle: result.Toggle}
	if result.Comment != nil {
		receipt.CommentID = result.Comment.ID
	}
	return receipt
}

func (input Interaction) CheckReplay(digest string, receipt InteractionReceipt) error {
	if input.Digest() != digest {
		return apperr.Conflict("请求标识已用于其他互动，请核对原操作")
	}
	if input.Kind == "comment" && receipt.CommentID == "" || input.Kind != "comment" && receipt.Toggle == nil {
		return apperr.Conflict("互动回执不完整，请查询最新状态")
	}
	return nil
}
