package database

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func applyCreativeCardMutation(ctx context.Context, tx pgx.Tx, user *identity.User, work *content.Work, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if work.Type != content.WorkTypeCard {
		return nil, nil, apperr.BadRequest("该作品不是卡牌套组")
	}
	project, err := readCreativeCommandCards(ctx, tx, user.ID, work.ID, true)
	if err != nil {
		return nil, nil, err
	}
	versions := runtime.CreativeVersions
	if versions != nil {
		if err := checkContentCommandVersion(versions.SetUpdatedAt, project.Set.UpdatedAt, "套组准备来源"); err != nil {
			return nil, nil, err
		}
	}
	now = content.NextContentTime(project.Set.UpdatedAt, content.NextContentTime(work.UpdatedAt, now))
	result := &content.CommandResult{WorkID: work.ID, Changed: true}
	patches := []compatibilityPatch{}
	changedCards := []cards.Card{}
	switch input.Operation {
	case "patch_card_set":
		if err := checkContentCommandVersion(input.ExpectedUpdatedAt, project.Set.UpdatedAt, "卡牌套组"); err != nil {
			return nil, nil, err
		}
		project.Set, err = cards.PrepareSetPatch(project.Set, *input.Creative.CardSetPatch, now)
		if input.Creative.CardSetPatch.Name != nil {
			work.Title = project.Set.Name
		}
	case "patch_card", "delete_card":
		card, findErr := creativeCommandCard(project, input.Creative.CardID)
		if findErr != nil {
			return nil, nil, findErr
		}
		if err := checkContentCommandVersion(input.ExpectedUpdatedAt, card.UpdatedAt, "卡牌"); err != nil {
			return nil, nil, err
		}
		if versions != nil {
			if err := checkContentCommandVersion(versions.CardUpdatedAt, card.UpdatedAt, "卡牌准备来源"); err != nil {
				return nil, nil, err
			}
		}
		if input.Operation == "patch_card" {
			next, patchErr := cards.PrepareCardPatch(*card, *input.Creative.CardPatch, now)
			if patchErr != nil {
				return nil, nil, apperr.BadRequest(patchErr.Error())
			}
			*card = next
			changedCards = append(changedCards, next)
			result.Card, result.CardID = &next, next.ID
			project.Set.UpdatedAt = next.UpdatedAt
		} else {
			previous := map[string]cards.Card{}
			for _, item := range project.Cards {
				previous[item.ID] = item
			}
			next, deleteErr := cards.PrepareDeletedCard(*project, card.ID, now)
			if deleteErr != nil {
				return nil, nil, apperr.BadRequest(deleteErr.Error())
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('app.creative_deleted_card',$1,true)`, card.ID); err != nil {
				return nil, nil, err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM cards WHERE id=$1 AND set_id=$2 AND owner_id=$3`, card.ID, project.Set.ID, user.ID); err != nil {
				return nil, nil, err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type='cardsById' AND resource_id=$1`, card.ID); err != nil {
				return nil, nil, err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type='cardsById' AND source_id=$1`, card.ID); err != nil {
				return nil, nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"cardsById", card.ID}, Delete: true})
			result.CardID = card.ID
			for _, item := range next.Cards {
				if previous[item.ID].Index != item.Index {
					changedCards = append(changedCards, item)
				}
			}
			project = &next
		}
	case "add_card":
		if err := checkContentCommandVersion(input.ExpectedUpdatedAt, project.Set.UpdatedAt, "卡牌套组"); err != nil {
			return nil, nil, err
		}
		// 已停用主题仍是已有套组的来源；新增卡牌不生成图像。
		theme, themeErr := readCreativeCommandTheme(ctx, tx, project.Set.ThemeID, true)
		if themeErr != nil {
			return nil, nil, themeErr
		}
		project.Theme = *theme
		next, card, addErr := cards.PrepareAddedCard(*project, now, idgen.New)
		if addErr != nil {
			return nil, nil, apperr.BadRequest(addErr.Error())
		}
		project, result.Card, result.CardID = &next, &card, card.ID
		changedCards = append(changedCards, card)
	default:
		return nil, nil, apperr.BadRequest("不支持的卡牌编辑操作")
	}
	if err != nil {
		return nil, nil, apperr.BadRequest(err.Error())
	}
	if err := writeCreativeCommandSet(ctx, tx, project.Set); err != nil {
		return nil, nil, err
	}
	for _, card := range changedCards {
		if err := writeCreativeCommandCard(ctx, tx, card); err != nil {
			return nil, nil, err
		}
		if err := syncContentCommandMedia(ctx, tx, user, "cardsById", card.ID, card); err != nil {
			return nil, nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"cardsById", card.ID}, Value: card, CreateParent: input.Operation == "add_card"})
	}
	work.UpdatedAt, work.PageCount = project.Set.UpdatedAt, project.Set.CardCount
	if err := writeContentCommandWork(ctx, tx, *work); err != nil {
		return nil, nil, err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"works", work.ID}, Value: *work}, compatibilityPatch{Path: []string{"cardSets", work.ID}, Value: project.Set})
	result.Work, result.CardSet, result.UpdatedAt = work, project, project.Set.UpdatedAt
	return result, patches, nil
}

func writeCreativeCommandSet(ctx context.Context, tx pgx.Tx, set cards.Set) error {
	return upsertDomainFields(ctx, tx, "card_sets", "id", map[string]any{"id": set.ID, "work_id": set.WorkID, "owner_id": set.OwnerID, "theme_id": set.ThemeID, "name": set.Name, "description": set.Description, "mode": set.Mode, "card_count": set.CardCount, "step": set.Step, "created_at": set.CreatedAt, "updated_at": set.UpdatedAt})
}

func writeCreativeCommandCard(ctx context.Context, tx pgx.Tx, card cards.Card) error {
	return upsertDomainFields(ctx, tx, "cards", "id", map[string]any{"id": card.ID, "set_id": card.SetID, "owner_id": card.OwnerID, "card_index": card.Index, "type": card.Type, "name": card.Name, "title": card.Title, "rarity": card.Rarity, "role": card.Role, "cost": card.Cost, "attack": card.Attack, "health": card.Health, "element": card.Element, "skill_name": card.SkillName, "skill_description": card.SkillDescription, "backstory": card.Backstory, "image_url": card.ImageURL, "back_color": card.BackColor, "back_text": card.BackText, "status": card.Status, "created_at": card.CreatedAt, "updated_at": card.UpdatedAt})
}
