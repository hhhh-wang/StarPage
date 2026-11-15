package identity

import (
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

type ProfilePatch struct {
	Nickname        *string `json:"nickname"`
	AvatarURL       *string `json:"avatarUrl"`
	Bio             *string `json:"bio"`
	Email           *string `json:"email"`
	KidMode         *bool   `json:"kidMode"`
	PreferredLang   *string `json:"preferredContentLanguage"`
	ExportWatermark *string `json:"exportWatermark"`
}

// PrepareProfile validates the entire patch without modifying the stored user.
func PrepareProfile(current User, input ProfilePatch, now time.Time) (User, error) {
	next := current
	if input.Nickname != nil {
		next.Nickname = strings.TrimSpace(*input.Nickname)
		if next.Nickname == "" || utf8.RuneCountInString(next.Nickname) > 24 {
			return User{}, errors.New("昵称长度需在 1-24 个字符之间")
		}
	}
	if input.AvatarURL != nil {
		next.AvatarURL = strings.TrimSpace(*input.AvatarURL)
	}
	if input.Bio != nil {
		if utf8.RuneCountInString(*input.Bio) > 160 {
			return User{}, errors.New("个人简介不能超过 160 个字符")
		}
		next.Bio = strings.TrimSpace(*input.Bio)
	}
	if input.Email != nil {
		next.Email = strings.TrimSpace(*input.Email)
		if next.Email != "" {
			address, err := mail.ParseAddress(next.Email)
			if err != nil || address.Address != next.Email || len(next.Email) > 254 {
				return User{}, errors.New("请输入有效的邮箱地址，或留空")
			}
		}
	}
	if input.KidMode != nil {
		next.KidMode = *input.KidMode
	}
	if input.PreferredLang != nil {
		language := strings.TrimSpace(*input.PreferredLang)
		if language != "" {
			if language != "zh-CN" && language != "en-US" {
				return User{}, errors.New("内容语言仅支持简体中文和英文")
			}
			next.PreferredContentLanguage = language
		}
	}
	if input.ExportWatermark != nil {
		next.ExportWatermark = strings.Join(strings.Fields(*input.ExportWatermark), " ")
		if utf8.RuneCountInString(next.ExportWatermark) > 30 {
			return User{}, errors.New("自定义水印不能超过 30 个字符")
		}
	}
	next.UpdatedAt = now
	return next, nil
}
