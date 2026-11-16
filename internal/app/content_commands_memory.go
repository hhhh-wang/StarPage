package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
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
	s.mu.RLock()
	actor, user, kind, subject, err := s.contentCommandActorMemoryLocked(actor, content.CommandPermission(input.Operation))
	if err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	if !content.ActorCanRunCommand(actor, input.Operation) {
		s.mu.RUnlock()
		return nil, apperr.Forbidden("当前身份无此内容操作权限")
	}
	key := kind + ":" + subject + ":" + input.RequestKey
	ownerID := actor.UserID
	if kind == "admin" && s.works[input.WorkID] != nil {
		ownerID = s.works[input.WorkID].OwnerID
	}
	original, exists := s.contentCommands[key]
	if exists {
		if original.Digest != digest || original.Operation != input.Operation {
			s.mu.RUnlock()
			return nil, apperr.Conflict("相同请求标识已用于其他内容操作")
		}
		result := copyValue(original.CommandResult)
		s.mu.RUnlock()
		return content.VisibleCommandResult(&result, actor), nil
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
	if expected == nil && input.CurationPatch != nil {
		expected = input.CurationPatch.ExpectedUpdatedAt
	}
	if expected == nil && input.SeriesCurationPatch != nil {
		expected = input.SeriesCurationPatch.ExpectedUpdatedAt
	}
	if expected != nil {
		var current *time.Time
		if input.Operation == "patch_book" || input.Operation == "add_character" || input.Operation == "delete_character" || input.Operation == "use_library_character" {
			if book := s.books[input.WorkID]; book != nil && s.works[input.WorkID] != nil && (actor.AdminID != "" || s.works[input.WorkID].OwnerID == actor.UserID) {
				at := book.UpdatedAt
				current = &at
			}
		} else if content.IsLibraryCommand(input.Operation) {
			if character := s.characters[input.CharacterID]; character != nil && character.OwnerID == actor.UserID {
				at := character.UpdatedAt
				if at.IsZero() {
					at = character.CreatedAt
				}
				current = &at
			}
		} else if content.IsCreativeCommand(input.Operation) {
			if input.Operation == "patch_video" && s.videos[input.WorkID] != nil && s.videos[input.WorkID].OwnerID == actor.UserID {
				at := s.videos[input.WorkID].UpdatedAt
				current = &at
			} else if input.Operation == "patch_card_set" || input.Operation == "add_card" {
				if set := s.cardSets[input.WorkID]; set != nil && set.OwnerID == actor.UserID {
					at := set.UpdatedAt
					current = &at
				}
			} else if input.Operation == "patch_card" || input.Operation == "delete_card" {
				if card := s.cardsByID[input.Creative.CardID]; card != nil && card.OwnerID == actor.UserID && s.cardSets[input.WorkID] != nil && card.SetID == s.cardSets[input.WorkID].ID {
					at := card.UpdatedAt
					current = &at
				}
			} else if content.IsCardThemeCommand(input.Operation) {
				id := input.Creative.ThemeID
				if id == "" && input.Creative.CardThemeInput != nil {
					id = input.Creative.CardThemeInput.ID
				}
				if theme := s.cardThemes[id]; theme != nil {
					at := theme.UpdatedAt
					current = &at
				}
			}
		} else if input.SeriesID != "" {
			if series := s.series[input.SeriesID]; series != nil && (actor.AdminID != "" || series.OwnerID == actor.UserID) {
				at := series.UpdatedAt
				current = &at
			}
		} else if work := s.works[input.WorkID]; work != nil && (actor.AdminID != "" || work.OwnerID == actor.UserID) {
			at := work.UpdatedAt
			current = &at
		}
		if current != nil && !timestamp.Matches(*expected, *current) {
			s.mu.RUnlock()
			return nil, apperr.Conflict("内容已在其他窗口更新，请重新读取核对")
		}
	}
	if user != nil && user.RateLimitedUntil != nil && user.RateLimitedUntil.After(time.Now().UTC()) {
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
		err = setDetail(s.createWorkMemory(actor.UserID, *input.WorkInput))
	case "patch_work":
		result.Work, err = s.patchWorkMemory(ownerID, input.WorkID, *input.WorkPatch)
	case "delete_work":
		err = s.deleteWorkMemory(actor.UserID, input.WorkID)
		if err == nil {
			s.mu.RLock()
			value := copyValue(*s.works[input.WorkID])
			s.mu.RUnlock()
			result.Work = &value
		}
	case "restore_work":
		if actor.AdminID != "" {
			result.Work, err = s.adminRestoreDeletedWorkMemory(actor, input.WorkID)
		} else {
			result.Work, err = s.restoreWorkMemory(actor.UserID, input.WorkID)
		}
	case "purge_work":
		if actor.AdminID != "" {
			err = s.adminPurgeWorkMemory(actor, input.WorkID)
		} else {
			err = s.purgeWorkMemory(actor.UserID, input.WorkID)
		}
		result.Purged = err == nil
	case "duplicate_work":
		err = setDetail(s.duplicateWorkMemory(actor.UserID, input.WorkID))
	case "create_series":
		result.Series, err = s.createSeriesMemory(actor.UserID, *input.SeriesInput)
	case "patch_series":
		result.Series, err = s.patchSeriesMemory(actor.UserID, input.SeriesID, *input.SeriesPatch)
	case "reorder_series":
		result.Series, err = s.reorderSeriesMemory(actor.UserID, input.SeriesID, input.WorkOrder)
	case "patch_book":
		result.Book, err = s.patchBookMemory(actor.UserID, input.WorkID, *input.BookPatch)
	case "add_character":
		var value *CreatedCharacter
		value, err = s.addCharacterMemory(actor.UserID, input.WorkID, *input.CharacterInput)
		if err == nil {
			result.Character, result.CharacterID = &content.CreatedCharacter{Character: value.Character, BookUpdatedAt: value.BookUpdatedAt}, value.ID
		}
	case "delete_character":
		err = s.deleteCharacterMemory(actor.UserID, input.WorkID, input.CharacterID)
	case "use_library_character":
		var value *content.Character
		value, err = s.useLibraryCharacterMemory(actor.UserID, input.CharacterID, input.WorkID)
		if err == nil {
			s.mu.RLock()
			updatedAt := s.books[input.WorkID].UpdatedAt
			s.mu.RUnlock()
			result.Character, result.CharacterID = &content.CreatedCharacter{Character: *value, BookUpdatedAt: updatedAt}, value.ID
		}
	case "curate_work":
		result.Work, err = s.adminPatchWorkMemory(actor, input.WorkID, *input.CurationPatch)
	case "curate_series":
		result.Series, err = s.adminPatchSeriesMemory(actor, input.SeriesID, *input.SeriesCurationPatch)
	case "create_library_character":
		result.LibraryCharacter, err = s.createLibraryCharacterMemory(actor.UserID, *input.LibraryInput)
	case "patch_library_character":
		result.LibraryCharacter, err = s.updateLibraryCharacterMemory(actor.UserID, input.CharacterID, *input.LibraryInput)
	case "delete_library_character":
		err = s.deleteLibraryCharacterMemory(actor.UserID, input.CharacterID)
		result.Purged = err == nil
	case "restore_library_character":
		result.LibraryCharacter, err = s.restoreCharacterVersionMemory(actor.UserID, input.CharacterID, input.VersionID)
	case "duplicate_library_character":
		result.LibraryCharacter, err = s.duplicateLibraryCharacterMemory(actor.UserID, input.CharacterID)
	case "create_video", "patch_video", "create_card_set", "patch_card_set", "patch_card", "add_card", "delete_card", "upsert_card_theme", "delete_card_theme":
		var value *content.CommandResult
		value, err = s.runCreativeContentCommandMemory(ctx, actor, input)
		if err == nil && value != nil {
			result = *value
			result.RequestKey, result.Operation = input.RequestKey, input.Operation
		} else if err == nil {
			err = apperr.Internal("创作操作返回结果不完整")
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
	if result.Work != nil {
		ownerID = result.Work.OwnerID
	}
	if result.Series != nil {
		ownerID = result.Series.OwnerID
	}
	if result.LibraryCharacter != nil {
		result.CharacterID, result.UpdatedAt, ownerID = result.LibraryCharacter.ID, result.LibraryCharacter.UpdatedAt, result.LibraryCharacter.OwnerID
	}
	if content.IsCreativeCommand(input.Operation) {
		if result.Video != nil {
			result.WorkID, result.UpdatedAt = result.Video.WorkID, result.Video.UpdatedAt
		}
		if result.CardSet != nil {
			result.WorkID, result.UpdatedAt = result.CardSet.Set.WorkID, result.CardSet.Set.UpdatedAt
		}
		if result.Card != nil {
			result.CardID, result.UpdatedAt = result.Card.ID, result.Card.UpdatedAt
		} else {
			result.CardID = input.Creative.CardID
		}
		if result.CardTheme != nil {
			result.ThemeID, result.UpdatedAt = result.CardTheme.ID, result.CardTheme.UpdatedAt
		} else {
			result.ThemeID = input.Creative.ThemeID
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contentCommands = ensureMap(s.contentCommands)
	if input.Operation == "delete_library_character" {
		for oldKey, old := range s.contentCommands {
			if old.ActorKind == "user" && old.OwnerID == actor.UserID && old.Operation != "delete_library_character" && content.IsLibraryCommand(old.Operation) && old.LibraryCharacter != nil && old.LibraryCharacter.ID == input.CharacterID {
				delete(s.contentCommands, oldKey)
			}
		}
	}
	s.contentCommands[key] = content.StoredCommand{CommandResult: copyValue(result), ActorKind: kind, ActorID: subject, OwnerID: ownerID, Digest: digest, WorkIDs: contentCommandWorkIDs(input.WorkID, result.WorkID)}
	s.markDirtyLocked()
	return content.VisibleCommandResult(&result, actor), nil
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
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: key})
	if err != nil || options.RequestKey == "" {
		return nil, apperr.BadRequest("原请求标识无效")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, _, kind, subject, err := s.contentCommandActorMemoryLocked(actor, "")
	if err != nil {
		return nil, err
	}
	value, exists := s.contentCommands[kind+":"+subject+":"+options.RequestKey]
	if !exists {
		return nil, nil
	}
	if !content.ActorCanRunCommand(actor, value.Operation) {
		return nil, apperr.Forbidden("当前身份无原内容操作权限")
	}
	result := copyValue(value.CommandResult)
	return content.VisibleCommandResult(&result, actor), nil
}

func (s *Service) contentCommandActorMemoryLocked(actor identity.Actor, permission string) (identity.Actor, *identity.User, string, string, error) {
	if actor.AdminID != "" {
		if actor.UserID != "" || actor.OrganizationID != "" {
			return actor, nil, "admin", actor.AdminID, apperr.Forbidden("平台管理员身份无效")
		}
		if permission == "" {
			permission = "works.write"
			if account := s.admins[actor.AdminID]; account != nil && !identity.HasAdminPermission(account.Role, permission) {
				permission = "ai.write"
			}
		}
		current, err := s.contentAdminActorLocked(actor, permission)
		return current, nil, "admin", actor.AdminID, err
	}
	user, err := s.currentUserLocked(actor.UserID)
	if err != nil {
		return actor, nil, "user", actor.UserID, err
	}
	if user.DeletedAt != nil || actor.OrganizationID != "" && actor.OrganizationID != user.OrganizationID {
		return actor, nil, "user", actor.UserID, apperr.Unauthorized("当前账号或机构归属已失效")
	}
	if err := s.currentContentSessionLocked(actor); err != nil {
		return actor, nil, "user", actor.UserID, err
	}
	actor.Role, actor.DisplayName = user.Role, user.Nickname
	return actor, user, "user", actor.UserID, nil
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
		if record.UserID != actor.UserID || record.AccessJTI != actor.TokenID || record.RevokedAt != nil || !record.ExpiresAt.After(now) {
			continue
		}
		if record.PrincipalKind() == identity.PrincipalUser {
			return nil
		}
		if record.PrincipalKind() == identity.PrincipalOrgUser && record.OrganizationID == actor.OrganizationID {
			user, organization := s.users[actor.UserID], s.organizations[record.OrganizationID]
			if user == nil || user.Role != identity.RoleTeacher || user.OrganizationID != record.OrganizationID || organization == nil || organization.Status != identity.StatusActive {
				return apperr.Unauthorized("机构教师身份已失效，请重新登录")
			}
			for _, member := range s.orgMembers {
				if member.UserID == user.ID && member.OrganizationID == organization.ID && member.Status == identity.StatusActive && member.Role == identity.RoleTeacher {
					return nil
				}
			}
			return apperr.Unauthorized("机构教师身份已失效，请重新登录")
		}
	}
	return apperr.Unauthorized("创作会话已失效，请重新登录")
}
