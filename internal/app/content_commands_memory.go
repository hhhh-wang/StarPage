package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func (s *Service) runContentCommandMemory(ctx context.Context, actor identity.Actor, input content.Command) (*content.CommandResult, error) {
	if s.currentStateMutation(ctx) == nil {
		release, err := s.acquireStateMutation(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	input, err := content.NormalizeCommand(input)
	if err != nil {
		return nil, err
	}
	digest, err := content.CommandDigest(input)
	if err != nil {
		return nil, err
	}
	if actor.UserID == "" || actor.AdminID != "" {
		return nil, apperr.Unauthorized("请先登录当前创作账号")
	}
	key := "user:" + actor.UserID + ":" + input.RequestKey
	s.mu.RLock()
	user, appErr := s.currentUserLocked(actor.UserID)
	if appErr != nil {
		s.mu.RUnlock()
		return nil, appErr
	}
	if user.DeletedAt != nil || actor.OrganizationID != "" && actor.OrganizationID != user.OrganizationID {
		s.mu.RUnlock()
		return nil, apperr.Unauthorized("当前账号或机构归属已失效")
	}
	if err := s.currentContentSessionLocked(actor); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	original, exists := s.contentCommands[key]
	if exists {
		if original.Digest != digest || original.Operation != input.Operation {
			s.mu.RUnlock()
			return nil, apperr.Conflict("相同请求标识已用于其他内容操作")
		}
		result := copyValue(original.CommandResult)
		s.mu.RUnlock()
		return &result, nil
	}
	expected := input.ExpectedUpdatedAt
	if expected == nil && input.WorkPatch != nil {
		expected = input.WorkPatch.ExpectedUpdatedAt
	}
	if expected == nil && input.BookPatch != nil {
		expected = input.BookPatch.ExpectedUpdatedAt
	}
	if expected == nil && input.SeriesPatch != nil {
		expected = input.SeriesPatch.ExpectedUpdatedAt
	}
	if expected != nil {
		var current *time.Time
		if input.Operation == "patch_book" || input.Operation == "add_character" || input.Operation == "delete_character" || input.Operation == "use_library_character" {
			if book := s.books[input.WorkID]; book != nil {
				at := book.UpdatedAt
				current = &at
			}
		} else if input.SeriesID != "" {
			if series := s.series[input.SeriesID]; series != nil {
				at := series.UpdatedAt
				current = &at
			}
		} else if work := s.works[input.WorkID]; work != nil {
			at := work.UpdatedAt
			current = &at
		}
		if current != nil && !timestamp.Matches(*expected, *current) {
			s.mu.RUnlock()
			return nil, apperr.Conflict("内容已在其他窗口更新，请重新读取核对")
		}
	}
	if user.RateLimitedUntil != nil && user.RateLimitedUntil.After(time.Now().UTC()) {
		s.mu.RUnlock()
		return nil, apperr.TooManyRequests("账号创作功能已临时限流")
	}
	s.mu.RUnlock()
	result := content.CommandResult{RequestKey: input.RequestKey, Operation: input.Operation, WorkID: input.WorkID, SeriesID: input.SeriesID, CharacterID: input.CharacterID, Changed: true, UpdatedAt: time.Now().UTC()}
	setDetail := func(value *WorkDetail, err error) error {
		if err != nil {
			return err
		}
		result.Work, result.WorkID = &value.Work, value.Work.ID
		result.Book, result.Document, result.Series, result.Video, result.CardSet = value.Book, value.Document, value.Series, value.Video, value.CardSet
		result.UpdatedAt = value.Work.UpdatedAt
		return nil
	}
	switch input.Operation {
	case "create_work":
		err = setDetail(s.CreateWork(actor.UserID, *input.WorkInput))
	case "patch_work":
		result.Work, err = s.PatchWork(actor.UserID, input.WorkID, *input.WorkPatch)
	case "delete_work":
		err = s.DeleteWork(actor.UserID, input.WorkID)
		if err == nil {
			s.mu.RLock()
			value := copyValue(*s.works[input.WorkID])
			s.mu.RUnlock()
			result.Work = &value
		}
	case "restore_work":
		result.Work, err = s.RestoreWork(actor.UserID, input.WorkID)
	case "purge_work":
		err = s.PurgeWork(actor.UserID, input.WorkID)
		result.Purged = err == nil
	case "duplicate_work":
		err = setDetail(s.DuplicateWork(actor.UserID, input.WorkID))
	case "create_series":
		result.Series, err = s.CreateSeries(actor.UserID, *input.SeriesInput)
	case "patch_series":
		result.Series, err = s.PatchSeries(actor.UserID, input.SeriesID, *input.SeriesPatch)
	case "reorder_series":
		result.Series, err = s.ReorderSeries(actor.UserID, input.SeriesID, input.WorkOrder)
	case "patch_book":
		result.Book, err = s.PatchBook(actor.UserID, input.WorkID, *input.BookPatch)
	case "add_character":
		var value *CreatedCharacter
		value, err = s.AddCharacter(actor.UserID, input.WorkID, *input.CharacterInput)
		if err == nil {
			result.Character, result.CharacterID = &content.CreatedCharacter{Character: value.Character, BookUpdatedAt: value.BookUpdatedAt}, value.ID
		}
	case "delete_character":
		err = s.DeleteCharacter(actor.UserID, input.WorkID, input.CharacterID)
	case "use_library_character":
		var value *content.Character
		value, err = s.UseLibraryCharacter(actor.UserID, input.CharacterID, input.WorkID)
		if err == nil {
			s.mu.RLock()
			updatedAt := s.books[input.WorkID].UpdatedAt
			s.mu.RUnlock()
			result.Character, result.CharacterID = &content.CreatedCharacter{Character: *value, BookUpdatedAt: updatedAt}, value.ID
		}
	default:
		err = apperr.BadRequest("不支持的内容操作")
	}
	if err != nil {
		return nil, err
	}
	if result.Work != nil {
		result.UpdatedAt = result.Work.UpdatedAt
	}
	if result.Series != nil {
		result.SeriesID, result.UpdatedAt = result.Series.ID, result.Series.UpdatedAt
	}
	if result.Book != nil {
		result.UpdatedAt = result.Book.UpdatedAt
	}
	if result.Character != nil {
		result.UpdatedAt = result.Character.BookUpdatedAt
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contentCommands = ensureMap(s.contentCommands)
	s.contentCommands[key] = content.StoredCommand{CommandResult: copyValue(result), ActorKind: "user", ActorID: actor.UserID, OwnerID: actor.UserID, Digest: digest, WorkIDs: contentCommandWorkIDs(input.WorkID, result.WorkID)}
	s.markDirtyLocked()
	return &result, nil
}

func contentCommandWorkIDs(original, result string) []string {
	ids := []string{}
	if original != "" {
		ids = append(ids, original)
	}
	if result != "" && result != original {
		ids = append(ids, result)
	}
	return ids
}

func (s *Service) loadContentCommandMemory(actor identity.Actor, key string) (*content.CommandResult, error) {
	if actor.UserID == "" || actor.AdminID != "" {
		return nil, apperr.Unauthorized("请先登录当前创作账号")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.currentUserLocked(actor.UserID); err != nil {
		return nil, err
	}
	if err := s.currentContentSessionLocked(actor); err != nil {
		return nil, err
	}
	value, exists := s.contentCommands["user:"+actor.UserID+":"+key]
	if !exists {
		return nil, nil
	}
	result := copyValue(value.CommandResult)
	return &result, nil
}

func (s *Service) currentContentSessionLocked(actor identity.Actor) error {
	if actor.TokenID == "" {
		return nil
	}
	now := time.Now().UTC()
	if expiry, exists := s.revokedTokens[actor.TokenID]; exists && expiry.After(now) {
		return apperr.Unauthorized("创作会话已失效，请重新登录")
	}
	for _, record := range s.sessionsByID {
		if record.UserID == actor.UserID && record.AccessJTI == actor.TokenID && record.RevokedAt == nil && record.ExpiresAt.After(now) && (record.PrincipalKind() == identity.PrincipalUser || record.PrincipalKind() == identity.PrincipalOrgUser && record.OrganizationID == actor.OrganizationID) {
			return nil
		}
	}
	return apperr.Unauthorized("创作会话已失效，请重新登录")
}
