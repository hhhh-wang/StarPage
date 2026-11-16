package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/video"
)

func creativeCommandExpected(values []*time.Time) *time.Time {
	if len(values) > 0 {
		return values[0]
	}
	return nil
}

func (s *Service) CreateVideoProjectContext(ctx context.Context, actor identity.Actor, input video.CreateProjectInput, key string) (*WorkDetail, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "create_video", RequestKey: key, Creative: &content.CreativeCommand{VideoInput: &input}})
	if err != nil {
		return nil, err
	}
	return ContentCommandWorkDetail(value)
}

func (s *Service) PatchVideoProjectContext(ctx context.Context, actor identity.Actor, workID string, input video.PatchProjectInput, key string, expected ...*time.Time) (*video.Project, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "patch_video", RequestKey: key, WorkID: workID, Creative: &content.CreativeCommand{VideoPatch: &input}, ExpectedUpdatedAt: creativeCommandExpected(expected)})
	if err != nil {
		return nil, err
	}
	if value == nil || value.Video == nil {
		return nil, apperr.ServiceUnavailable("原视频结果暂时无法读取")
	}
	return value.Video, nil
}

func (s *Service) CreateCardSetContext(ctx context.Context, actor identity.Actor, input cards.CreateSetInput, key string) (*WorkDetail, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "create_card_set", RequestKey: key, Creative: &content.CreativeCommand{CardSetInput: &input}})
	if err != nil {
		return nil, err
	}
	return ContentCommandWorkDetail(value)
}

func (s *Service) PatchCardSetContext(ctx context.Context, actor identity.Actor, workID string, input cards.PatchSetInput, key string, expected ...*time.Time) (*cards.Project, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "patch_card_set", RequestKey: key, WorkID: workID, Creative: &content.CreativeCommand{CardSetPatch: &input}, ExpectedUpdatedAt: creativeCommandExpected(expected)})
	if err != nil {
		return nil, err
	}
	if value == nil || value.CardSet == nil {
		return nil, apperr.ServiceUnavailable("原套组结果暂时无法读取")
	}
	return value.CardSet, nil
}

func (s *Service) PatchCardContext(ctx context.Context, actor identity.Actor, workID, cardID string, input cards.PatchCardInput, key string, expected ...*time.Time) (*cards.Card, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "patch_card", RequestKey: key, WorkID: workID, Creative: &content.CreativeCommand{CardID: cardID, CardPatch: &input}, ExpectedUpdatedAt: creativeCommandExpected(expected)})
	return creativeCommandCardResult(value, err)
}

func (s *Service) AddCardContext(ctx context.Context, actor identity.Actor, workID, key string, expected ...*time.Time) (*cards.Card, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "add_card", RequestKey: key, WorkID: workID, Creative: &content.CreativeCommand{}, ExpectedUpdatedAt: creativeCommandExpected(expected)})
	return creativeCommandCardResult(value, err)
}

func (s *Service) DeleteCardContext(ctx context.Context, actor identity.Actor, workID, cardID, key string, expected ...*time.Time) error {
	_, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "delete_card", RequestKey: key, WorkID: workID, Creative: &content.CreativeCommand{CardID: cardID}, ExpectedUpdatedAt: creativeCommandExpected(expected)})
	return err
}

func creativeCommandCardResult(value *content.CommandResult, err error) (*cards.Card, error) {
	if err != nil {
		return nil, err
	}
	if value == nil || value.Card == nil {
		return nil, apperr.ServiceUnavailable("原卡牌结果暂时无法读取")
	}
	return value.Card, nil
}

func (s *Service) UpsertCardThemeContext(ctx context.Context, actor identity.Actor, themeID string, input cards.Theme, key string, expected ...*time.Time) (*cards.Theme, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "upsert_card_theme", RequestKey: key, Creative: &content.CreativeCommand{ThemeID: themeID, CardThemeInput: &input}, ExpectedUpdatedAt: creativeCommandExpected(expected)})
	if err != nil {
		return nil, err
	}
	if value == nil || value.CardTheme == nil {
		return nil, apperr.ServiceUnavailable("原主题结果暂时无法读取")
	}
	return value.CardTheme, nil
}

func (s *Service) DeleteCardThemeContext(ctx context.Context, actor identity.Actor, themeID, key string, expected ...*time.Time) error {
	_, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "delete_card_theme", RequestKey: key, Creative: &content.CreativeCommand{ThemeID: themeID}, ExpectedUpdatedAt: creativeCommandExpected(expected)})
	return err
}
