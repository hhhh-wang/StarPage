package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
	"github.com/jackc/pgx/v5"
)

func prepareCreativeContentCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, user *identity.User, input content.Command, plan *content.CommandPreparation) error {
	creative := input.Creative
	if creative == nil {
		return apperr.BadRequest("视频或卡牌操作参数缺失")
	}
	versions := &content.CreativeVersions{}
	plan.CreativeVersions = versions
	switch input.Operation {
	case "create_video":
		if user == nil || actor.AdminID != "" {
			return apperr.Forbidden("视频创建需要当前作者账号")
		}
		value := creative.VideoInput
		plan.Artwork = &content.ArtworkSpec{OwnerID: user.ID, OrganizationID: user.OrganizationID, Prompt: contentCommandDefault(value.Title, content.DefaultWorkTitle(content.WorkTypeVideo)) + " " + value.Theme, Style: contentCommandDefault(value.Style, "治愈手绘"), Ratio: value.Ratio}
	case "create_card_set":
		if user == nil || actor.AdminID != "" {
			return apperr.Forbidden("卡牌创建需要当前作者账号")
		}
		theme, err := readCreativeCommandTheme(ctx, tx, creative.CardSetInput.ThemeID, false)
		if err != nil {
			return err
		}
		if !theme.Enabled {
			return apperr.BadRequest("卡牌主题已停用")
		}
		versions.ThemeUpdatedAt, versions.ThemeVersion = &theme.UpdatedAt, &theme.Version
		name := creative.CardSetInput.Name
		if name == "" {
			name = fmt.Sprintf("%s · %d 张套组", theme.Name, creative.CardSetInput.CardCount)
		}
		if _, err := content.PrepareWorkInput(content.CreateWorkInput{Type: content.WorkTypeCard, Title: name, Theme: theme.Name, Genre: "卡牌套组", Style: "卡牌幻想插画", Ratio: content.RatioSquare, Language: "zh-CN", Tags: theme.Tags}); err != nil {
			return apperr.BadRequest(err.Error())
		}
		plan.Artwork = &content.ArtworkSpec{OwnerID: user.ID, OrganizationID: user.OrganizationID, Prompt: name + " " + theme.Name, Style: "卡牌幻想插画", Ratio: content.RatioSquare}
	case "upsert_card_theme", "delete_card_theme":
		if actor.AdminID == "" {
			return apperr.Forbidden("卡牌主题维护需要平台管理员")
		}
		if creative.ThemeID != "" {
			theme, err := readCreativeCommandTheme(ctx, tx, creative.ThemeID, false)
			if err != nil {
				return err
			}
			if err := checkContentCommandVersion(input.ExpectedUpdatedAt, theme.UpdatedAt, "卡牌主题"); err != nil {
				return err
			}
			versions.ThemeUpdatedAt, versions.ThemeVersion = &theme.UpdatedAt, &theme.Version
		}
		if input.Operation == "upsert_card_theme" && creative.CardThemeInput.CoverURL == "" {
			plan.Artwork = &content.ArtworkSpec{Prompt: creative.CardThemeInput.Name + " " + creative.CardThemeInput.Description, Style: "卡牌主视觉", Ratio: "16:9"}
		}
	default:
		if actor.AdminID != "" {
			return apperr.Forbidden("视频与卡牌编辑需要当前作者账号")
		}
		_, work, err := readContentCommandWork(ctx, tx, actor, input.WorkID, false, false)
		if err != nil {
			return err
		}
		plan.WorkUpdatedAt = &work.UpdatedAt
		if input.Operation == "patch_video" {
			if work.Type != content.WorkTypeVideo {
				return apperr.BadRequest("该作品不是视频")
			}
			project, err := readCreativeCommandVideo(ctx, tx, work.OwnerID, work.ID, false)
			if err != nil {
				return err
			}
			if err := checkContentCommandVersion(input.ExpectedUpdatedAt, project.UpdatedAt, "视频项目"); err != nil {
				return err
			}
			versions.ProjectUpdatedAt = &project.UpdatedAt
			return nil
		}
		if work.Type != content.WorkTypeCard {
			return apperr.BadRequest("该作品不是卡牌套组")
		}
		project, err := readCreativeCommandCards(ctx, tx, work.OwnerID, work.ID, false)
		if err != nil {
			return err
		}
		versions.SetUpdatedAt = &project.Set.UpdatedAt
		expected := project.Set.UpdatedAt
		if input.Operation == "patch_card" || input.Operation == "delete_card" {
			card, err := creativeCommandCard(project, creative.CardID)
			if err != nil {
				return err
			}
			versions.CardUpdatedAt, expected = &card.UpdatedAt, card.UpdatedAt
		}
		return checkContentCommandVersion(input.ExpectedUpdatedAt, expected, "卡牌资料")
	}
	return nil
}

func applyCreativeContentCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, user *identity.User, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if input.Creative == nil {
		return nil, nil, apperr.BadRequest("视频或卡牌操作参数缺失")
	}
	if content.IsCardThemeCommand(input.Operation) {
		return applyCreativeThemeCommand(ctx, tx, actor, input, runtime, now)
	}
	if actor.AdminID != "" || user == nil {
		return nil, nil, apperr.Forbidden("视频与卡牌创作需要当前作者账号")
	}
	if input.Operation == "create_video" || input.Operation == "create_card_set" {
		return applyCreativeCreation(ctx, tx, user, input, runtime, now)
	}
	owner, work, err := readContentCommandWork(ctx, tx, actor, input.WorkID, false, true)
	if err != nil {
		return nil, nil, err
	}
	if err := checkContentCommandVersion(runtime.WorkUpdatedAt, work.UpdatedAt, "作品来源"); err != nil {
		return nil, nil, err
	}
	if input.Operation == "patch_video" {
		return applyCreativeVideoPatch(ctx, tx, owner, work, input, runtime, now)
	}
	return applyCreativeCardMutation(ctx, tx, owner, work, input, runtime, now)
}

func applyCreativeCreation(ctx context.Context, tx pgx.Tx, user *identity.User, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	workInput := content.CreateWorkInput{Type: content.WorkTypeVideo, Language: "zh-CN"}
	var theme *cards.Theme
	if input.Operation == "create_video" {
		value := input.Creative.VideoInput
		workInput.Title, workInput.Theme, workInput.Genre, workInput.Style, workInput.Ratio = value.Title, value.Theme, value.Genre, value.Style, value.Ratio
	} else {
		var err error
		theme, err = readCreativeCommandTheme(ctx, tx, input.Creative.CardSetInput.ThemeID, true)
		if err != nil {
			return nil, nil, err
		}
		if !theme.Enabled {
			return nil, nil, apperr.BadRequest("卡牌主题已停用")
		}
		if err := checkCreativeThemeVersion(runtime.CreativeVersions, *theme); err != nil {
			return nil, nil, err
		}
		name := input.Creative.CardSetInput.Name
		if name == "" {
			name = fmt.Sprintf("%s · %d 张套组", theme.Name, input.Creative.CardSetInput.CardCount)
		}
		workInput = content.CreateWorkInput{Type: content.WorkTypeCard, Title: name, Theme: theme.Name, Genre: "卡牌套组", Style: "卡牌幻想插画", Ratio: content.RatioSquare, Language: "zh-CN", Tags: theme.Tags}
	}
	cover, patches, err := registerContentCommandArtwork(ctx, tx, user, runtime)
	if err != nil {
		return nil, nil, err
	}
	state, err := content.PrepareCreatedWork(workInput, *user, idgen.New("wrk"), cover, now, idgen.New)
	if err != nil {
		return nil, nil, err
	}
	if theme == nil {
		project, err := video.PrepareCreatedProject(*input.Creative.VideoInput, video.ProjectCreationPolicy{WorkID: state.Work.ID, OwnerID: user.ID, Title: state.Work.Title, Style: state.Work.Style, Ratio: state.Work.Ratio, CoverURL: cover, AgreementVersion: identity.AgreementVersion, Now: now})
		if err != nil {
			return nil, nil, apperr.BadRequest(err.Error())
		}
		state.Video = &project
	} else {
		project, err := cards.PrepareCreatedSet(*input.Creative.CardSetInput, *theme, state.Work.ID, user.ID, now, idgen.New)
		if err != nil {
			return nil, nil, apperr.BadRequest(err.Error())
		}
		state.CardSet = &project
		state.Work.PageCount, state.Work.Subtitle = project.Set.CardCount, fmt.Sprintf("%s · %d 张", theme.Faction, project.Set.CardCount)
	}
	changed, err := insertContentWorkState(ctx, tx, user, state, "创建创作项目")
	if err != nil {
		return nil, nil, err
	}
	patches = append(patches, changed...)
	event := admin.UserEvent{ID: idgen.New("evt"), UserID: user.ID, Kind: "create_work", Source: state.Work.Type, OccurredAt: now}
	if _, err := tx.Exec(ctx, `INSERT INTO user_activity_events(id,user_id,kind,source,occurred_at) VALUES($1,$2,$3,$4,$5)`, event.ID, event.UserID, event.Kind, event.Source, event.OccurredAt); err != nil {
		return nil, nil, err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"userEvents"}, Value: []admin.UserEvent{event}, Append: true})
	return contentCommandResultForState(state), patches, nil
}

func applyCreativeVideoPatch(ctx context.Context, tx pgx.Tx, user *identity.User, work *content.Work, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if work.Type != content.WorkTypeVideo {
		return nil, nil, apperr.BadRequest("该作品不是视频")
	}
	project, err := readCreativeCommandVideo(ctx, tx, user.ID, work.ID, true)
	if err != nil {
		return nil, nil, err
	}
	if err := checkContentCommandVersion(input.ExpectedUpdatedAt, project.UpdatedAt, "视频项目"); err != nil {
		return nil, nil, err
	}
	if runtime.CreativeVersions != nil {
		if err := checkContentCommandVersion(runtime.CreativeVersions.ProjectUpdatedAt, project.UpdatedAt, "视频准备来源"); err != nil {
			return nil, nil, err
		}
	}
	patch := input.Creative.VideoPatch
	next, err := video.PrepareProjectPatch(*project, *patch, content.NextContentTime(work.UpdatedAt, now), identity.AgreementVersion, idgen.New)
	if err != nil {
		return nil, nil, apperr.BadRequest(err.Error())
	}
	ids := []string{}
	for _, shot := range next.Shots {
		ids = append(ids, shot.ID)
	}
	var foreign bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_shots WHERE id=ANY($1::text[]) AND work_id<>$2)`, ids, work.ID).Scan(&foreign); err != nil {
		return nil, nil, err
	}
	if foreign {
		return nil, nil, apperr.BadRequest("视频镜头标识已用于其他项目")
	}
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
	if err := syncContentCommandMedia(ctx, tx, user, "videos", work.ID, next); err != nil {
		return nil, nil, err
	}
	if err := syncContentCommandMedia(ctx, tx, user, "works", work.ID, work); err != nil {
		return nil, nil, err
	}
	if err := writeContentCommandVideo(ctx, tx, next); err != nil {
		return nil, nil, err
	}
	if patch.Shots != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM video_shots WHERE work_id=$1 AND NOT(id=ANY($2::text[]))`, work.ID, ids); err != nil {
			return nil, nil, err
		}
	}
	if err := writeContentCommandWork(ctx, tx, *work); err != nil {
		return nil, nil, err
	}
	return &content.CommandResult{WorkID: work.ID, Work: work, Video: &next, Changed: true, UpdatedAt: next.UpdatedAt}, []compatibilityPatch{{Path: []string{"works", work.ID}, Value: *work}, {Path: []string{"videos", work.ID}, Value: next}}, nil
}

func readCreativeCommandTheme(ctx context.Context, tx pgx.Tx, id string, lock bool) (*cards.Theme, error) {
	if lock {
		var selected string
		if err := tx.QueryRow(ctx, `SELECT id FROM card_themes WHERE id=$1 FOR UPDATE`, id).Scan(&selected); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("卡牌主题不存在")
		} else if err != nil {
			return nil, err
		}
	}
	values, err := queryDomainRows[cards.Theme](ctx, tx, `SELECT to_jsonb(t) FROM card_themes t WHERE id=$1`, nil, id)
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, apperr.NotFound("卡牌主题不存在")
	}
	return &values[0], nil
}

func readCreativeCommandVideo(ctx context.Context, tx pgx.Tx, ownerID, workID string, lock bool) (*video.Project, error) {
	if lock {
		var selected string
		if err := tx.QueryRow(ctx, `SELECT work_id FROM video_projects WHERE work_id=$1 AND owner_id=$2 FOR UPDATE`, workID, ownerID).Scan(&selected); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("视频项目不存在")
		} else if err != nil {
			return nil, err
		}
	}
	value, err := loadVideoProjectInTx(ctx, tx, ownerID, workID)
	if err == nil && value == nil {
		err = apperr.NotFound("视频项目不存在")
	}
	return value, err
}

func readCreativeCommandCards(ctx context.Context, tx pgx.Tx, ownerID, workID string, lock bool) (*cards.Project, error) {
	if lock {
		var selected string
		if err := tx.QueryRow(ctx, `SELECT id FROM card_sets WHERE work_id=$1 AND owner_id=$2 FOR UPDATE`, workID, ownerID).Scan(&selected); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("卡牌套组不存在")
		} else if err != nil {
			return nil, err
		}
	}
	value, err := loadCardProjectInTx(ctx, tx, ownerID, workID)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, apperr.NotFound("卡牌套组不存在")
	}
	if value.Set.CardCount != len(value.Cards) {
		return nil, apperr.Conflict("套组卡牌资料不完整，请重新读取核对")
	}
	return value, nil
}

func creativeCommandCard(project *cards.Project, id string) (*cards.Card, error) {
	for index := range project.Cards {
		if project.Cards[index].ID == id {
			return &project.Cards[index], nil
		}
	}
	return nil, apperr.NotFound("卡牌不存在")
}

func checkCreativeThemeVersion(versions *content.CreativeVersions, theme cards.Theme) error {
	if versions == nil {
		return nil
	}
	if err := checkContentCommandVersion(versions.ThemeUpdatedAt, theme.UpdatedAt, "主题准备来源"); err != nil {
		return err
	}
	if versions.ThemeVersion != nil && *versions.ThemeVersion != theme.Version {
		return apperr.Conflict("卡牌主题版本已变化，请重新准备")
	}
	return nil
}
