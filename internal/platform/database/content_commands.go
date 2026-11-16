package database

import (
	"context"
	"strings"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ content.CommandRepository = (*StateStore)(nil)

func (s *StateStore) PrepareContentCommand(ctx context.Context, actor identity.Actor, input content.Command) (*content.CommandPreparation, error) {
	input, err := content.NormalizeCommand(input)
	if err != nil {
		return nil, err
	}
	digest, err := content.CommandDigest(input)
	if err != nil {
		return nil, err
	}
	plan := &content.CommandPreparation{Command: input}
	err = s.readIdentity(ctx, func(tx pgx.Tx) error {
		actor, user, kind, id, err := authorizeContentCommandActor(ctx, tx, actor, false)
		if err != nil {
			return err
		}
		if !contentActorOperationAllowed(actor, input.Operation) {
			return apperr.Forbidden("当前身份无此内容操作权限")
		}
		if original, err := readContentCommandReceipt(ctx, tx, kind, id, input.RequestKey); err != nil {
			return err
		} else if original != nil {
			if original.Digest != digest || original.Operation != input.Operation {
				return apperr.Conflict("原请求标识已用于其他内容操作，请查询原结果")
			}
			plan.Result = content.VisibleCommandResult(contentReceiptResult(*original), actor)
			return nil
		}
		if err := requireContentCommandWriteAllowed(ctx, tx, user); err != nil {
			return err
		}
		switch input.Operation {
		case "create_work":
			if input.WorkInput.SeriesID != "" {
				if _, err := readContentCommandSeries(ctx, tx, user.ID, input.WorkInput.SeriesID, false); err != nil {
					return err
				}
			}
			plan.Artwork = &content.ArtworkSpec{OwnerID: user.ID, OrganizationID: user.OrganizationID, Prompt: contentCommandDefault(input.WorkInput.Title, content.DefaultWorkTitle(input.WorkInput.Type)) + " " + input.WorkInput.Theme, Style: contentCommandDefault(input.WorkInput.Style, "治愈手绘"), Ratio: input.WorkInput.Ratio}
		case "create_series":
			plan.Artwork = &content.ArtworkSpec{OwnerID: user.ID, OrganizationID: user.OrganizationID, Prompt: input.SeriesInput.Title + " 星页系列", Style: "系列封面", Ratio: "16:9"}
		case "add_character":
			owner, work, err := readContentCommandWork(ctx, tx, actor, input.WorkID, false, false)
			if err != nil {
				return err
			}
			book, err := readContentCommandBook(ctx, tx, work.ID, false)
			if err != nil {
				return err
			}
			if err := checkContentCommandVersion(contentCommandExpected(input), book.UpdatedAt, "创作设定"); err != nil {
				return err
			}
			plan.WorkUpdatedAt, plan.BookUpdatedAt = &work.UpdatedAt, &book.UpdatedAt
			plan.Artwork = &content.ArtworkSpec{OwnerID: owner.ID, OrganizationID: owner.OrganizationID, Prompt: "角色 " + input.CharacterInput.Name + " " + input.CharacterInput.Appearance, Style: contentCommandDefault(input.CharacterInput.Style, work.Style), Ratio: "1:1"}
		default:
			if content.IsLibraryCommand(input.Operation) {
				return prepareContentLibraryCommand(ctx, tx, user, input, plan)
			}
			if content.IsCreativeCommand(input.Operation) {
				return prepareCreativeContentCommand(ctx, tx, actor, user, input, plan)
			}
		}
		return nil
	})
	return plan, err
}

func (s *StateStore) ApplyContentCommand(ctx context.Context, actor identity.Actor, input content.Command, runtime content.CommandRuntime) (*content.CommandResult, error) {
	input, err := content.NormalizeCommand(input)
	if err != nil {
		return nil, err
	}
	digest, err := content.CommandDigest(input)
	if err != nil {
		return nil, err
	}
	var result *content.CommandResult
	var responseActor identity.Actor
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		actor, user, kind, actorID, err := authorizeContentCommandActor(ctx, tx, actor, true)
		if err != nil {
			return nil, err
		}
		responseActor = actor
		if !contentActorOperationAllowed(actor, input.Operation) {
			return nil, apperr.Forbidden("当前身份无此内容操作权限")
		}
		if original, err := readContentCommandReceipt(ctx, tx, kind, actorID, input.RequestKey); err != nil {
			return nil, err
		} else if original != nil {
			if original.Digest != digest || original.Operation != input.Operation {
				return nil, apperr.Conflict("原请求标识已用于其他内容操作，请查询原结果")
			}
			result = contentReceiptResult(*original)
			return nil, nil
		}
		if err := requireContentCommandWriteAllowed(ctx, tx, user); err != nil {
			return nil, err
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		ownerID := actor.UserID
		if kind == "admin" && input.WorkID != "" && input.Operation != "upsert_card_theme" && input.Operation != "delete_card_theme" {
			owner, _, err := readContentCommandWork(ctx, tx, actor, input.WorkID, input.Operation == "restore_work" || input.Operation == "purge_work", true)
			if err != nil {
				return nil, err
			}
			ownerID = owner.ID
		}
		var patches []compatibilityPatch
		switch {
		case input.Operation == "curate_work" || input.Operation == "curate_series":
			result, patches, err = applyContentCurationCommand(ctx, tx, actor, input, now)
		case content.IsLibraryCommand(input.Operation):
			result, patches, err = applyContentLibraryCommand(ctx, tx, actor, user, input, runtime, now)
		case content.IsCreativeCommand(input.Operation):
			result, patches, err = applyCreativeContentCommand(ctx, tx, actor, user, input, runtime, now)
		case strings.HasSuffix(input.Operation, "_work"):
			result, patches, err = applyContentWorkCommand(ctx, tx, actor, user, input, runtime, now)
		case strings.HasSuffix(input.Operation, "_series"):
			result, patches, err = applyContentSeriesCommand(ctx, tx, user, input, runtime, now)
		default:
			result, patches, err = applyContentBookCommand(ctx, tx, actor, input, runtime, now)
		}
		if err != nil {
			return nil, err
		}
		if result == nil {
			return nil, apperr.Internal("内容操作返回结果不完整")
		}
		result.Operation, result.RequestKey = input.Operation, input.RequestKey
		if result.Work != nil {
			ownerID = result.Work.OwnerID
		}
		if result.Series != nil {
			ownerID = result.Series.OwnerID
		}
		if result.LibraryCharacter != nil {
			ownerID = result.LibraryCharacter.OwnerID
		}
		if result.Card != nil {
			result.CardID = result.Card.ID
		} else if input.Creative != nil {
			result.CardID = input.Creative.CardID
		}
		if result.CardTheme != nil {
			result.ThemeID = result.CardTheme.ID
		} else if input.Creative != nil {
			result.ThemeID = input.Creative.ThemeID
		}
		workIDs := []string{}
		if input.WorkID != "" {
			workIDs = append(workIDs, input.WorkID)
		}
		if result.WorkID != "" && result.WorkID != input.WorkID {
			workIDs = append(workIDs, result.WorkID)
		}
		value := content.StoredCommand{CommandResult: *result, ActorKind: kind, ActorID: actorID, OwnerID: ownerID, Digest: digest, WorkIDs: workIDs}
		if _, _, _, _, err := authorizeContentCommandActor(ctx, tx, actor, true); err != nil {
			return nil, err
		}
		if err := writeContentCommandReceipt(ctx, tx, value); err != nil {
			return nil, err
		}
		resourceType, resourceID := "work", result.WorkID
		if result.SeriesID != "" {
			resourceType, resourceID = "series", result.SeriesID
		}
		if content.IsLibraryCommand(input.Operation) {
			resourceType, resourceID = "library_character", result.CharacterID
		} else if result.ThemeID != "" {
			resourceType, resourceID = "card_theme", result.ThemeID
		} else if result.CardID != "" {
			resourceType, resourceID = "card", result.CardID
		}
		if input.Operation != "curate_work" && input.Operation != "curate_series" {
			audit, err := contentCommandAudit(ctx, tx, actor, resourceType, resourceID, input.Operation, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, audit)
		}
		patches = append(patches, compatibilityPatch{Path: []string{"contentCommands", contentCommandKey(kind, actorID, input.RequestKey)}, Value: value, CreateParent: true})
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return content.VisibleCommandResult(result, responseActor), nil
}

func (s *StateStore) LoadContentCommand(ctx context.Context, actor identity.Actor, key string) (*content.CommandResult, error) {
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: key})
	if err != nil || options.RequestKey == "" {
		return nil, apperr.BadRequest("原请求标识无效")
	}
	var result *content.CommandResult
	err = s.readIdentity(ctx, func(tx pgx.Tx) error {
		actor, _, kind, id, err := authorizeContentCommandActor(ctx, tx, actor, false)
		if err != nil {
			return err
		}
		original, err := readContentCommandReceipt(ctx, tx, kind, id, options.RequestKey)
		if err != nil {
			return err
		}
		if original != nil {
			if !contentActorOperationAllowed(actor, original.Operation) {
				return apperr.Forbidden("当前身份无原内容操作权限")
			}
			result = content.VisibleCommandResult(contentReceiptResult(*original), actor)
		}
		return nil
	})
	return result, err
}
