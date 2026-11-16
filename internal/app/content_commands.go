package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) contentCommandRepository() content.CommandRepository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repository, _ := s.contentStore.(content.CommandRepository)
	return repository
}

func (s *Service) RunContentCommandContext(ctx context.Context, actor identity.Actor, input content.Command) (*content.CommandResult, error) {
	if s.currentStateMutation(ctx) == nil {
		mutation, release, err := s.BeginStateMutationContext(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		return s.RunContentCommandContext(mutation, actor, input)
	}
	repository := s.contentCommandRepository()
	if repository == nil {
		return s.runContentCommandMemory(ctx, actor, input)
	}
	if scope := s.currentStateMutation(ctx); scope != nil {
		scope.command.Store(true)
	}
	preparation, err := repository.PrepareContentCommand(ctx, actor, input)
	if err != nil {
		return nil, repositoryReadError(err)
	}
	if preparation == nil {
		return nil, apperr.ServiceUnavailable("内容操作准备结果暂时无法读取")
	}
	if preparation.Result != nil {
		return preparation.Result, nil
	}
	runtime := content.CommandRuntime{WorkUpdatedAt: preparation.WorkUpdatedAt, BookUpdatedAt: preparation.BookUpdatedAt, LibraryUpdatedAt: preparation.LibraryUpdatedAt, CreativeVersions: preparation.CreativeVersions}
	if preparation.Artwork != nil {
		artwork, err := s.prepareContentCommandArtwork(ctx, *preparation.Artwork)
		if err != nil {
			return nil, err
		}
		runtime.Artwork = artwork
	}
	return runDomainCommand(s, ctx, "内容操作尚未确认，请先查询原请求", func() (*content.CommandResult, error) {
		return repository.ApplyContentCommand(ctx, actor, preparation.Command, runtime)
	})
}

func (s *Service) prepareContentCommandArtwork(ctx context.Context, spec content.ArtworkSpec) (*content.CommandArtwork, error) {
	id, body := createArtworkSVG(spec.Prompt, spec.Style, spec.Ratio)
	digest := sha256.Sum256(body)
	key := filepath.ToSlash(filepath.Join("state", "artworks", id+".svg"))
	artwork := &content.CommandArtwork{ID: id, OwnerID: spec.OwnerID, OrganizationID: spec.OrganizationID, URL: s.generatedURL(id), MimeType: "image/svg+xml", Hash: hex.EncodeToString(digest[:]), Size: int64(len(body)), CreatedAt: time.Now().UTC().Truncate(time.Microsecond), StorageKey: key}
	file := media.GeneratedFile{StorageKey: key, Kind: "artwork", ResourceID: id, OwnerID: spec.OwnerID, URL: artwork.URL, Hash: artwork.Hash, Size: artwork.Size}
	if err := s.writeGeneratedFile(ctx, file, filepath.Join(s.cfg.UploadDir, filepath.FromSlash(key)), body); err != nil {
		return nil, apperr.ServiceUnavailable("封面准备失败，内容操作尚未提交")
	}
	return artwork, nil
}

func (s *Service) ContentCommandContext(ctx context.Context, actor identity.Actor, key string) (*content.CommandResult, error) {
	if repository := s.contentCommandRepository(); repository != nil {
		value, err := repository.LoadContentCommand(ctx, actor, key)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return value, nil
	}
	return s.loadContentCommandMemory(actor, key)
}

func (s *Service) RestoreWorkContext(ctx context.Context, actor identity.Actor, workID, key string) (*content.Work, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "restore_work", WorkID: workID, RequestKey: key})
	if err != nil {
		return nil, err
	}
	return value.Work, nil
}

func (s *Service) DeleteWorkContext(ctx context.Context, actor identity.Actor, workID, key string) error {
	_, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "delete_work", WorkID: workID, RequestKey: key})
	return err
}

func (s *Service) PurgeWorkContext(ctx context.Context, actor identity.Actor, workID, key string) error {
	_, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "purge_work", WorkID: workID, RequestKey: key})
	return err
}

func (s *Service) DuplicateWorkContext(ctx context.Context, actor identity.Actor, workID, key string) (*WorkDetail, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "duplicate_work", WorkID: workID, RequestKey: key})
	if err != nil {
		return nil, err
	}
	return ContentCommandWorkDetail(value)
}

func ContentCommandWorkDetail(value *content.CommandResult) (*WorkDetail, error) {
	if value == nil || value.Work == nil {
		return nil, apperr.ServiceUnavailable("原作品结果暂时无法读取")
	}
	return &WorkDetail{Work: *value.Work, Book: value.Book, Document: value.Document, Series: value.Series, Video: value.Video, CardSet: value.CardSet}, nil
}

func (s *Service) CreateWorkContext(ctx context.Context, actor identity.Actor, input content.CreateWorkInput, key string) (*WorkDetail, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "create_work", RequestKey: key, WorkInput: &input})
	if err != nil {
		return nil, err
	}
	return ContentCommandWorkDetail(value)
}

func (s *Service) PatchWorkContext(ctx context.Context, actor identity.Actor, workID string, input PatchWorkInput, key string) (*content.Work, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "patch_work", RequestKey: key, WorkID: workID, WorkPatch: &input, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return nil, err
	}
	return value.Work, nil
}

func (s *Service) PatchBookContext(ctx context.Context, actor identity.Actor, workID string, input content.BookPatch, key string) (*content.Book, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "patch_book", RequestKey: key, WorkID: workID, BookPatch: &input, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return nil, err
	}
	return value.Book, nil
}

func (s *Service) AddCharacterContext(ctx context.Context, actor identity.Actor, workID string, input content.CreateCharacterInput, key string) (*CreatedCharacter, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "add_character", RequestKey: key, WorkID: workID, CharacterInput: &input})
	if err != nil {
		return nil, err
	}
	if value.Character == nil {
		return nil, apperr.ServiceUnavailable("原角色结果暂时无法读取")
	}
	return &CreatedCharacter{Character: value.Character.Character, BookUpdatedAt: value.Character.BookUpdatedAt}, nil
}

func (s *Service) CreateSeriesContext(ctx context.Context, actor identity.Actor, input CreateSeriesInput, key string) (*content.Series, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "create_series", RequestKey: key, SeriesInput: &input})
	if err != nil {
		return nil, err
	}
	return value.Series, nil
}

func (s *Service) PatchSeriesContext(ctx context.Context, actor identity.Actor, seriesID string, input SeriesPatch, key string) (*content.Series, error) {
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "patch_series", RequestKey: key, SeriesID: seriesID, SeriesPatch: &input, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return nil, err
	}
	return value.Series, nil
}
