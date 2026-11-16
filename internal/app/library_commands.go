package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func libraryCommandExpected(values []*time.Time) *time.Time {
	if len(values) > 0 {
		return values[0]
	}
	return nil
}

func contentCommandLibraryCharacter(value *content.CommandResult, err error) (*content.LibraryCharacter, error) {
	if err != nil {
		return nil, err
	}
	if value == nil || value.LibraryCharacter == nil {
		return nil, apperr.ServiceUnavailable("原角色结果暂时无法读取")
	}
	return value.LibraryCharacter, nil
}

func (s *Service) CreateLibraryCharacterContext(ctx context.Context, actor identity.Actor, input content.LibraryCharacterInput, key string) (*content.LibraryCharacter, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "create_library_character", RequestKey: key, LibraryInput: &input})
	return contentCommandLibraryCharacter(value, err)
}

func (s *Service) UpdateLibraryCharacterContext(ctx context.Context, actor identity.Actor, characterID string, input content.LibraryCharacterInput, key string, expected ...*time.Time) (*content.LibraryCharacter, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "patch_library_character", RequestKey: key, CharacterID: characterID, LibraryInput: &input, ExpectedUpdatedAt: libraryCommandExpected(expected)})
	return contentCommandLibraryCharacter(value, err)
}

func (s *Service) DeleteLibraryCharacterContext(ctx context.Context, actor identity.Actor, characterID, key string, expected ...*time.Time) error {
	_, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "delete_library_character", RequestKey: key, CharacterID: characterID, ExpectedUpdatedAt: libraryCommandExpected(expected)})
	return err
}

func (s *Service) RestoreCharacterVersionContext(ctx context.Context, actor identity.Actor, characterID, versionID, key string, expected ...*time.Time) (*content.LibraryCharacter, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "restore_library_character", RequestKey: key, CharacterID: characterID, VersionID: versionID, ExpectedUpdatedAt: libraryCommandExpected(expected)})
	return contentCommandLibraryCharacter(value, err)
}

func (s *Service) DuplicateLibraryCharacterContext(ctx context.Context, actor identity.Actor, characterID, key string, expected ...*time.Time) (*content.LibraryCharacter, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "duplicate_library_character", RequestKey: key, CharacterID: characterID, ExpectedUpdatedAt: libraryCommandExpected(expected)})
	return contentCommandLibraryCharacter(value, err)
}

func (s *Service) CreateLibraryCharacter(ownerID string, input content.LibraryCharacterInput) (*content.LibraryCharacter, error) {
	return s.CreateLibraryCharacterContext(context.Background(), identity.Actor{UserID: ownerID}, input, "")
}

func (s *Service) UpdateLibraryCharacter(ownerID, characterID string, input content.LibraryCharacterInput) (*content.LibraryCharacter, error) {
	return s.UpdateLibraryCharacterContext(context.Background(), identity.Actor{UserID: ownerID}, characterID, input, "")
}

func (s *Service) DeleteLibraryCharacter(ownerID, characterID string) error {
	return s.DeleteLibraryCharacterContext(context.Background(), identity.Actor{UserID: ownerID}, characterID, "")
}

func (s *Service) RestoreCharacterVersion(ownerID, characterID, versionID string) (*content.LibraryCharacter, error) {
	return s.RestoreCharacterVersionContext(context.Background(), identity.Actor{UserID: ownerID}, characterID, versionID, "")
}

func (s *Service) DuplicateLibraryCharacter(ownerID, characterID string) (*content.LibraryCharacter, error) {
	return s.DuplicateLibraryCharacterContext(context.Background(), identity.Actor{UserID: ownerID}, characterID, "")
}

func (s *Service) recordLibraryCommandVersionMemoryLocked(character *content.LibraryCharacter, label string) {
	if s.characterVersions == nil {
		s.characterVersions = map[string][]*content.CharacterVersion{}
	}
	if character.Version < 1 {
		character.Version = 1
	}
	if character.UpdatedAt.IsZero() {
		character.UpdatedAt = character.CreatedAt
	}
	s.characterVersions[character.ID] = append(s.characterVersions[character.ID], &content.CharacterVersion{ID: idgen.New("chv"), CharacterID: character.ID, Version: character.Version, Label: label, Snapshot: copyValue(*character), CreatedAt: time.Now().UTC()})
}
