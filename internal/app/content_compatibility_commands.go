package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) CreateWork(userID string, input content.CreateWorkInput) (*WorkDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.CreateWorkContext(ctx, identity.Actor{UserID: userID}, input, "")
}

func (s *Service) PatchWork(userID, workID string, input PatchWorkInput) (*content.Work, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.PatchWorkContext(ctx, identity.Actor{UserID: userID}, workID, input, "")
}

func (s *Service) DeleteWork(userID, workID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.DeleteWorkContext(ctx, identity.Actor{UserID: userID}, workID, "")
}

func (s *Service) RestoreWork(userID, workID string) (*content.Work, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.RestoreWorkContext(ctx, identity.Actor{UserID: userID}, workID, "")
}

func (s *Service) PurgeWork(userID, workID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.PurgeWorkContext(ctx, identity.Actor{UserID: userID}, workID, "")
}

func (s *Service) DuplicateWork(userID, workID string) (*WorkDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.DuplicateWorkContext(ctx, identity.Actor{UserID: userID}, workID, "")
}

func (s *Service) CreateSeries(userID string, input CreateSeriesInput) (*content.Series, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.CreateSeriesContext(ctx, identity.Actor{UserID: userID}, input, "")
}

func (s *Service) PatchSeries(userID, seriesID string, input SeriesPatch) (*content.Series, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.PatchSeriesContext(ctx, identity.Actor{UserID: userID}, seriesID, input, "")
}

func (s *Service) ReorderSeries(userID, seriesID string, workIDs []string) (*content.Series, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	value, err := s.RunContentCommandContext(ctx, identity.Actor{UserID: userID}, content.Command{Operation: "reorder_series", SeriesID: seriesID, WorkOrder: workIDs})
	if err != nil {
		return nil, err
	}
	return value.Series, nil
}

func (s *Service) PatchBook(userID, workID string, input content.BookPatch) (*content.Book, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.PatchBookContext(ctx, identity.Actor{UserID: userID}, workID, input, "")
}

func (s *Service) AddCharacter(userID, workID string, input content.CreateCharacterInput) (*CreatedCharacter, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.AddCharacterContext(ctx, identity.Actor{UserID: userID}, workID, input, "")
}

func (s *Service) DeleteCharacter(userID, workID, characterID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := s.RunContentCommandContext(ctx, identity.Actor{UserID: userID}, content.Command{Operation: "delete_character", WorkID: workID, CharacterID: characterID})
	return err
}

func (s *Service) UseLibraryCharacter(userID, characterID, workID string) (*content.Character, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	value, err := s.RunContentCommandContext(ctx, identity.Actor{UserID: userID}, content.Command{Operation: "use_library_character", WorkID: workID, CharacterID: characterID})
	if err != nil {
		return nil, err
	}
	if value == nil || value.Character == nil {
		return nil, apperr.ServiceUnavailable("原角色复用结果暂时无法读取")
	}
	result := value.Character.Character
	return &result, nil
}
