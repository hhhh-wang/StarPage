package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
	"github.com/hhhh-wang/starpage/internal/video"
)

func (s *Service) runCreativeContentCommandMemory(ctx context.Context, actor identity.Actor, input content.Command) (*content.CommandResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, user, _, _, err := s.contentCommandActorMemoryLocked(actor, content.CommandPermission(input.Operation))
	if err != nil {
		return nil, err
	}
	if !content.ActorCanRunCommand(actor, input.Operation) || input.Creative == nil {
		return nil, apperr.Forbidden("当前身份无此创作操作权限")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if content.IsCardThemeCommand(input.Operation) {
		return s.runCardThemeCommandMemoryLocked(actor, input, now)
	}
	if user == nil || actor.AdminID != "" {
		return nil, apperr.Forbidden("视频与卡牌创作需要当前作者账号")
	}
	if input.Operation == "create_video" || input.Operation == "create_card_set" {
		return s.createCreativeProjectMemoryLocked(*user, input, now, "")
	}
	currentWork, workErr := s.currentWorkLocked(user.ID, input.WorkID)
	if workErr != nil {
		return nil, workErr
	}
	work := copyValue(*currentWork)
	now = content.NextContentTime(work.UpdatedAt, now)
	if input.Operation == "patch_video" {
		if work.Type != content.WorkTypeVideo || s.videos[work.ID] == nil {
			return nil, apperr.NotFound("视频项目不存在")
		}
		current := s.videos[work.ID]
		if err := checkCreativeMemoryVersion(input.ExpectedUpdatedAt, current.UpdatedAt); err != nil {
			return nil, err
		}
		next, err := video.PrepareProjectPatch(*current, *input.Creative.VideoPatch, now, identity.AgreementVersion, idgen.New)
		if err != nil {
			return nil, apperr.BadRequest(err.Error())
		}
		for otherID, project := range s.videos {
			if otherID == work.ID {
				continue
			}
			for _, other := range project.Shots {
				for _, shot := range next.Shots {
					if other.ID == shot.ID {
						return nil, apperr.BadRequest("视频镜头标识已用于其他项目")
					}
				}
			}
		}
		if err := s.validateCreativeMediaMemoryLocked(actor, next, false); err != nil {
			return nil, err
		}
		patch := input.Creative.VideoPatch
		if patch.Style != nil && *patch.Style != "" {
			work.Style = next.Style
		}
		if patch.Ratio != nil {
			work.Ratio = next.Ratio
		}
		if patch.CoverURL != nil {
			work.CoverURL = next.CoverURL
		}
		work.UpdatedAt, work.PageCount = next.UpdatedAt, len(next.Shots)
		s.works[work.ID], s.videos[work.ID] = &work, &next
		s.markDirtyLocked()
		return &content.CommandResult{WorkID: work.ID, Work: &work, Video: &next, Changed: true, UpdatedAt: next.UpdatedAt}, nil
	}
	if work.Type != content.WorkTypeCard || s.cardSets[work.ID] == nil {
		return nil, apperr.NotFound("卡牌套组不存在")
	}
	current := s.cardProjectLocked(work.ID)
	if current == nil || current.Set.CardCount != len(current.Cards) {
		return nil, apperr.Conflict("套组卡牌资料不完整，请重新读取核对")
	}
	next := cardProjectCopy(*current)
	now = content.NextContentTime(next.Set.UpdatedAt, now)
	result := &content.CommandResult{WorkID: work.ID, Changed: true}
	switch input.Operation {
	case "patch_card_set":
		if err := checkCreativeMemoryVersion(input.ExpectedUpdatedAt, next.Set.UpdatedAt); err != nil {
			return nil, err
		}
		next.Set, err = cards.PrepareSetPatch(next.Set, *input.Creative.CardSetPatch, now)
		if input.Creative.CardSetPatch.Name != nil {
			work.Title = next.Set.Name
		}
	case "patch_card", "delete_card":
		position := -1
		for index, card := range next.Cards {
			if card.ID == input.Creative.CardID && card.OwnerID == user.ID {
				position = index
				break
			}
		}
		if position < 0 {
			return nil, apperr.NotFound("卡牌不存在")
		}
		if err := checkCreativeMemoryVersion(input.ExpectedUpdatedAt, next.Cards[position].UpdatedAt); err != nil {
			return nil, err
		}
		if input.Operation == "patch_card" {
			card, patchErr := cards.PrepareCardPatch(next.Cards[position], *input.Creative.CardPatch, now)
			if patchErr != nil {
				return nil, apperr.BadRequest(patchErr.Error())
			}
			next.Cards[position], next.Set.UpdatedAt = card, card.UpdatedAt
			result.Card, result.CardID = &card, card.ID
		} else {
			next, err = cards.PrepareDeletedCard(next, input.Creative.CardID, now)
			result.CardID = input.Creative.CardID
		}
	case "add_card":
		if err := checkCreativeMemoryVersion(input.ExpectedUpdatedAt, next.Set.UpdatedAt); err != nil {
			return nil, err
		}
		if s.cardThemes[next.Set.ThemeID] == nil {
			return nil, apperr.NotFound("卡牌主题不存在")
		}
		next.Theme = copyValue(*s.cardThemes[next.Set.ThemeID])
		var card cards.Card
		next, card, err = cards.PrepareAddedCard(next, now, idgen.New)
		result.Card, result.CardID = &card, card.ID
	default:
		return nil, apperr.BadRequest("不支持的卡牌编辑操作")
	}
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if err := s.validateCreativeMediaMemoryLocked(actor, next.Cards, false); err != nil {
		return nil, err
	}
	work.UpdatedAt, work.PageCount = next.Set.UpdatedAt, next.Set.CardCount
	s.works[work.ID], s.cardSets[work.ID] = &work, &next.Set
	if input.Operation == "delete_card" {
		delete(s.cardsByID, input.Creative.CardID)
	}
	for _, item := range next.Cards {
		card := item
		s.cardsByID[card.ID] = &card
	}
	s.markDirtyLocked()
	result.Work, result.CardSet, result.UpdatedAt = &work, &next, next.Set.UpdatedAt
	return result, nil
}

func (s *Service) createCreativeProjectMemoryLocked(user identity.User, input content.Command, now time.Time, cover string) (*content.CommandResult, error) {
	workInput := content.CreateWorkInput{Type: content.WorkTypeVideo, Language: "zh-CN"}
	var theme *cards.Theme
	if input.Operation == "create_video" {
		value := input.Creative.VideoInput
		workInput.Title, workInput.Theme, workInput.Genre, workInput.Style, workInput.Ratio = value.Title, value.Theme, value.Genre, value.Style, value.Ratio
	} else {
		theme = s.cardThemes[input.Creative.CardSetInput.ThemeID]
		if theme == nil {
			return nil, apperr.BadRequest("卡牌主题不存在")
		}
		if !theme.Enabled {
			return nil, apperr.BadRequest("卡牌主题已停用")
		}
		name := input.Creative.CardSetInput.Name
		if name == "" {
			name = fmt.Sprintf("%s · %d 张套组", theme.Name, input.Creative.CardSetInput.CardCount)
		}
		workInput = content.CreateWorkInput{Type: content.WorkTypeCard, Title: name, Theme: theme.Name, Genre: "卡牌套组", Style: "卡牌幻想插画", Ratio: content.RatioSquare, Language: "zh-CN", Tags: theme.Tags}
	}
	prepared, err := content.PrepareWorkInput(workInput)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if cover == "" {
		cover = s.createArtwork(firstNonEmpty(prepared.Title, content.DefaultWorkTitle(prepared.Type))+" "+prepared.Theme, firstNonEmpty(prepared.Style, "治愈手绘"), prepared.Ratio, user.ID)
	}
	state, err := content.PrepareCreatedWork(prepared, user, idgen.New("wrk"), cover, now, idgen.New)
	if err != nil {
		return nil, err
	}
	if theme == nil {
		project, err := video.PrepareCreatedProject(*input.Creative.VideoInput, video.ProjectCreationPolicy{WorkID: state.Work.ID, OwnerID: user.ID, Title: state.Work.Title, Style: state.Work.Style, Ratio: state.Work.Ratio, CoverURL: cover, AgreementVersion: identity.AgreementVersion, Now: now})
		if err != nil {
			return nil, apperr.BadRequest(err.Error())
		}
		state.Video = &project
		s.videos[state.Work.ID] = &project
	} else {
		project, err := cards.PrepareCreatedSet(*input.Creative.CardSetInput, *theme, state.Work.ID, user.ID, now, idgen.New)
		if err != nil {
			return nil, apperr.BadRequest(err.Error())
		}
		state.CardSet = &project
		state.Work.PageCount, state.Work.Subtitle = project.Set.CardCount, fmt.Sprintf("%s · %d 张", theme.Faction, project.Set.CardCount)
		s.cardSets[state.Work.ID] = &project.Set
		for _, item := range project.Cards {
			card := item
			s.cardsByID[card.ID] = &card
		}
	}
	s.works[state.Work.ID] = &state.Work
	s.recordUserEventLocked(user.ID, "create_work", state.Work.Type)
	s.markDirtyLocked()
	return &content.CommandResult{WorkID: state.Work.ID, Work: &state.Work, Video: state.Video, CardSet: state.CardSet, Changed: true, UpdatedAt: state.Work.UpdatedAt}, nil
}

func (s *Service) createCardSetMemory(userID string, input cards.CreateSetInput, cover string) (*WorkDetail, error) {
	prepared, err := cards.NormalizeCreateSetInput(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	user, userErr := s.currentUserLocked(userID)
	if userErr != nil {
		s.mu.Unlock()
		return nil, userErr
	}
	value, err := s.createCreativeProjectMemoryLocked(*user, content.Command{Operation: "create_card_set", Creative: &content.CreativeCommand{CardSetInput: &prepared}}, time.Now().UTC().Truncate(time.Microsecond), cover)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return ContentCommandWorkDetail(value)
}

func (s *Service) runCardThemeCommandMemoryLocked(actor identity.Actor, input content.Command, now time.Time) (*content.CommandResult, error) {
	current := s.cardThemes[input.Creative.ThemeID]
	if input.Creative.ThemeID != "" && current == nil {
		return nil, apperr.NotFound("卡牌主题不存在")
	}
	if current != nil {
		if err := checkCreativeMemoryVersion(input.ExpectedUpdatedAt, current.UpdatedAt); err != nil {
			return nil, err
		}
	}
	if input.Operation == "delete_card_theme" {
		for _, set := range s.cardSets {
			if set.ThemeID == current.ID {
				return nil, apperr.Conflict("主题仍被卡牌套组使用，请先停用或迁移套组")
			}
		}
		delete(s.cardThemes, current.ID)
		// 主题历史与其素材引用保留为不可变证据。
		s.markDirtyLocked()
		return &content.CommandResult{ThemeID: current.ID, Changed: true, UpdatedAt: content.NextContentTime(current.UpdatedAt, now)}, nil
	}
	value := *input.Creative.CardThemeInput
	if value.CoverURL != "" {
		if err := s.validateCreativeMediaMemoryLocked(actor, map[string]any{"coverUrl": value.CoverURL}, true); err != nil {
			return nil, err
		}
	}
	cover := value.CoverURL
	if cover == "" {
		cover = s.createArtwork(value.Name+" "+value.Description, "卡牌主视觉", "16:9")
	}
	id := input.Creative.ThemeID
	if id == "" {
		id = idgen.New("cth")
	}
	next, err := cards.PrepareTheme(current, value, id, cover, now)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.cardThemes[next.ID] = &next
	s.cardThemeVersions = ensureMap(s.cardThemeVersions)
	version := &cards.ThemeVersion{ID: idgen.New("chv"), ThemeID: next.ID, Version: next.Version, Snapshot: copyValue(next), CreatedAt: next.UpdatedAt}
	s.cardThemeVersions[next.ID] = append(s.cardThemeVersions[next.ID], version)
	s.markDirtyLocked()
	return &content.CommandResult{ThemeID: next.ID, CardTheme: &next, Changed: true, UpdatedAt: next.UpdatedAt}, nil
}

func checkCreativeMemoryVersion(expected *time.Time, actual time.Time) error {
	if expected != nil && !timestamp.Matches(*expected, actual) {
		return apperr.Conflict("创作资料已在其他窗口更新，请重新读取核对")
	}
	return nil
}

func (s *Service) validateCreativeMediaMemoryLocked(actor identity.Actor, value any, global bool) error {
	state := s.mediaStateLocked()
	body, err := json.Marshal(state)
	if err != nil {
		return apperr.ServiceUnavailable("当前素材范围暂时无法核对")
	}
	projection, err := media.BuildAccessProjection(body)
	if err != nil {
		return apperr.ServiceUnavailable("当前素材范围暂时无法核对")
	}
	body, err = json.Marshal(value)
	if err != nil {
		return apperr.BadRequest("创作资料包含不可保存的数据")
	}
	var structured any
	if json.Unmarshal(body, &structured) != nil {
		return apperr.BadRequest("创作资料无法读取")
	}
	values := media.HistoricalMediaValues(structured)
	for _, resource := range projection.Resources {
		if !media.ReferencesAsset(values, resource.Asset) {
			continue
		}
		if resource.Asset.Status == "deleted" || global && resource.Asset.Status != "ready" {
			return apperr.Conflict("封面素材尚未审核通过或已删除，请重新选择素材")
		}
		allowed := !global && resource.Asset.OwnerID == actor.UserID
		for _, reference := range projection.References {
			if reference.Kind != resource.Kind || reference.ID != resource.Asset.ID {
				continue
			}
			allowed = allowed || reference.Scope == media.AccessPublic && resource.Asset.Status == "ready"
			if global {
				allowed = allowed || reference.Scope == media.AccessAdmin && identity.HasAdminPermission(actor.Role, reference.Permission)
			} else {
				allowed = allowed || reference.Scope == media.AccessUser && reference.SubjectID == actor.UserID
			}
		}
		if !allowed {
			return apperr.Forbidden("创作资料包含无权使用的私有媒体，请重新选择素材")
		}
	}
	return nil
}
