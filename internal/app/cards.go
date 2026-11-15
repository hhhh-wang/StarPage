package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

var cardThemeOrder = []string{"cth-shanhai", "cth-starpost", "cth-forest"}

func (s *Service) CardThemes() []CardTheme {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cards.Theme, 0, len(s.cardThemes))
	seen := map[string]bool{}
	for _, id := range cardThemeOrder {
		if theme := s.cardThemes[id]; theme != nil && theme.Enabled {
			result = append(result, copyValue(*theme))
			seen[id] = true
		}
	}
	remaining := make([]cards.Theme, 0)
	for id, theme := range s.cardThemes {
		if !seen[id] && theme.Enabled {
			remaining = append(remaining, copyValue(*theme))
		}
	}
	sort.SliceStable(remaining, func(i, j int) bool { return remaining[i].Name < remaining[j].Name })
	return append(result, remaining...)
}

func (s *Service) AdminCardThemes() []cards.Theme {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cards.Theme, 0, len(s.cardThemes))
	seen := map[string]bool{}
	for _, id := range cardThemeOrder {
		if theme := s.cardThemes[id]; theme != nil {
			result = append(result, copyValue(*theme))
			seen[id] = true
		}
	}
	remaining := make([]cards.Theme, 0)
	for id, theme := range s.cardThemes {
		if !seen[id] {
			remaining = append(remaining, copyValue(*theme))
		}
	}
	sort.SliceStable(remaining, func(i, j int) bool { return remaining[i].UpdatedAt.After(remaining[j].UpdatedAt) })
	return append(result, remaining...)
}

func (s *Service) UpsertCardTheme(actor identity.Actor, themeID string, input cards.Theme) (*cards.Theme, error) {
	name := strings.TrimSpace(input.Name)
	prompt := strings.TrimSpace(input.Prompt)
	if name == "" || len([]rune(name)) > 40 {
		return nil, apperr.BadRequest("卡牌主题名称需为 1-40 个字符")
	}
	if prompt == "" || len([]rune(prompt)) > 500 {
		return nil, apperr.BadRequest("卡牌主题提示词需为 1-500 个字符")
	}
	color := normalizeHexColor(input.Color, "#8A5A44")
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "ai.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	for _, err := range []error{catalogText(&input.Faction, 30, false), catalogText(&input.Description, 300, false), catalogURL(&input.CoverURL)} {
		if err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	theme := s.cardThemes[themeID]
	action := "admin.card_theme.update"
	if themeID != "" && theme == nil {
		return nil, apperr.NotFound("卡牌主题不存在")
	}
	if theme == nil {
		theme = &cards.Theme{ID: idgen.New("cth"), Version: 1, CreatedAt: now}
		action = "admin.card_theme.create"
	} else {
		theme.Version++
	}
	theme.Name = name
	theme.Faction = truncateRunes(strings.TrimSpace(input.Faction), 30)
	theme.Description = truncateRunes(strings.TrimSpace(input.Description), 300)
	theme.CoverURL = strings.TrimSpace(input.CoverURL)
	if theme.CoverURL == "" {
		theme.CoverURL = s.createArtwork(theme.Name+" "+theme.Description, "卡牌主视觉", "16:9")
	}
	theme.Color = color
	theme.Tags = sanitizeTags(input.Tags)
	theme.Prompt = prompt
	theme.Enabled = input.Enabled
	theme.UpdatedAt = now
	s.cardThemes[theme.ID] = theme
	s.recordCardThemeVersionLocked(theme)
	s.auditLocked(actor, action, "card_theme", theme.ID, "保存卡牌主题《"+theme.Name+"》")
	s.markDirtyLocked()
	result := copyValue(*theme)
	return &result, nil
}

func (s *Service) recordCardThemeVersionLocked(theme *cards.Theme) {
	if s.cardThemeVersions == nil {
		s.cardThemeVersions = map[string][]*cards.ThemeVersion{}
	}
	version := &cards.ThemeVersion{
		ID: idgen.New("chv"), ThemeID: theme.ID, Version: theme.Version,
		Snapshot: copyValue(*theme), CreatedAt: time.Now().UTC(),
	}
	s.cardThemeVersions[theme.ID] = append(s.cardThemeVersions[theme.ID], version)
	if len(s.cardThemeVersions[theme.ID]) > 20 {
		s.cardThemeVersions[theme.ID] = s.cardThemeVersions[theme.ID][len(s.cardThemeVersions[theme.ID])-20:]
	}
}

func (s *Service) CardThemeVersions(themeID string) ([]cards.ThemeVersion, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cardThemes[themeID] == nil {
		return nil, apperr.NotFound("卡牌主题不存在")
	}
	versions := s.cardThemeVersions[themeID]
	result := make([]cards.ThemeVersion, 0, len(versions))
	for index := len(versions) - 1; index >= 0; index-- {
		result = append(result, copyValue(*versions[index]))
	}
	return result, nil
}

func (s *Service) DeleteCardTheme(actor identity.Actor, themeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "ai.write")
	if permissionErr != nil {
		return permissionErr
	}
	theme := s.cardThemes[themeID]
	if theme == nil {
		return apperr.NotFound("卡牌主题不存在")
	}
	for _, set := range s.cardSets {
		if set.ThemeID == themeID {
			return apperr.Conflict("主题仍被卡牌套组使用，请先停用或迁移套组")
		}
	}
	delete(s.cardThemes, themeID)
	delete(s.cardThemeVersions, themeID)
	s.auditLocked(actor, "admin.card_theme.delete", "card_theme", themeID, "删除卡牌主题《"+theme.Name+"》")
	s.markDirtyLocked()
	return nil
}

func (s *Service) CreateCardSet(userID string, input cards.CreateSetInput) (*WorkDetail, error) {
	s.mu.RLock()
	theme := s.cardThemes[strings.TrimSpace(input.ThemeID)]
	s.mu.RUnlock()
	if theme == nil {
		return nil, apperr.BadRequest("卡牌主题不存在")
	}
	if !theme.Enabled {
		return nil, apperr.BadRequest("卡牌主题已停用")
	}
	count := input.CardCount
	if count <= 0 {
		count = 12
	}
	if count < 6 || count > 16 {
		return nil, apperr.BadRequest("卡组数量需在 6-16 张之间")
	}
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	if mode == "" {
		mode = "preset"
	}
	if mode != "preset" && mode != "custom" {
		return nil, apperr.BadRequest("不支持的卡组模式")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = theme.Name + " · " + fmt.Sprintf("%d 张套组", count)
	}
	detail, err := s.CreateWork(userID, content.CreateWorkInput{
		Type:     content.WorkTypeCard,
		Title:    name,
		Theme:    theme.Name,
		Genre:    "卡牌套组",
		Style:    "卡牌幻想插画",
		Ratio:    content.RatioSquare,
		Language: "zh-CN",
		Tags:     append([]string(nil), theme.Tags...),
	})
	if err != nil {
		return nil, err
	}
	workID := detail.Work.ID
	now := time.Now().UTC()
	set := &cards.Set{
		ID:          workID,
		WorkID:      workID,
		OwnerID:     userID,
		ThemeID:     theme.ID,
		Name:        name,
		Description: strings.TrimSpace(input.Description),
		Mode:        mode,
		CardCount:   count,
		Step:        cards.StepSet,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if set.Description == "" {
		set.Description = theme.Description
	}
	s.mu.Lock()
	s.cardSets[workID] = set
	for index := 0; index < count; index++ {
		card := s.newCardLocked(userID, workID, theme, index)
		s.cardsByID[card.ID] = card
	}
	if work := s.works[workID]; work != nil {
		work.PageCount = count
		work.Subtitle = fmt.Sprintf("%s · %d 张", theme.Faction, count)
		work.UpdatedAt = now
	}
	project := s.cardProjectLocked(workID)
	detail.CardSet = project
	s.mu.Unlock()
	return detail, nil
}

func (s *Service) GetCardSet(userID, workID string) (*cards.Project, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.GetCardSetContext(ctx, userID, workID)
}

func (s *Service) cachedCardProject(userID, workID string) (*cards.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	project := s.cardProjectLocked(workID)
	if project == nil {
		return nil, apperr.NotFound("卡牌套组不存在")
	}
	result := cardProjectCopy(*project)
	return &result, nil
}

func (s *Service) PatchCardSet(userID, workID string, input cards.PatchSetInput) (*cards.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	set := s.cardSets[workID]
	if set == nil {
		return nil, apperr.NotFound("卡牌套组不存在")
	}
	if err := cards.ValidateSetPatch(input); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if err := s.checkUserWriteAllowedLocked(userID); err != nil {
		return nil, err
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		set.Name = name
		work.Title = name
	}
	if input.Description != nil {
		set.Description = truncateRunes(strings.TrimSpace(*input.Description), 600)
	}
	if input.Step != nil {
		set.Step = *input.Step
	}
	now := time.Now().UTC()
	set.UpdatedAt = now
	work.UpdatedAt = now
	s.markDirtyLocked()
	project := s.cardProjectLocked(workID)
	result := cardProjectCopy(*project)
	return &result, nil
}

func (s *Service) PatchCard(userID, workID, cardID string, input cards.PatchCardInput) (*cards.Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	card := s.cardsByID[cardID]
	if card == nil || card.SetID != workID || card.OwnerID != userID {
		return nil, apperr.NotFound("卡牌不存在")
	}
	if err := cards.ValidateCardPatch(input); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if err := s.checkUserWriteAllowedLocked(userID); err != nil {
		return nil, err
	}
	if input.Type != nil {
		card.Type = normalizeCardType(*input.Type)
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		card.Name = name
	}
	if input.Title != nil {
		card.Title = truncateRunes(strings.TrimSpace(*input.Title), 40)
	}
	if input.Rarity != nil {
		card.Rarity = normalizeCardRarity(*input.Rarity)
	}
	if input.Role != nil {
		card.Role = truncateRunes(strings.TrimSpace(*input.Role), 20)
	}
	if input.Cost != nil {
		card.Cost = clampInt(*input.Cost, 0, 12)
	}
	if input.Attack != nil {
		card.Attack = clampInt(*input.Attack, 0, 30)
	}
	if input.Health != nil {
		card.Health = clampInt(*input.Health, 0, 40)
	}
	if input.Element != nil {
		card.Element = truncateRunes(strings.TrimSpace(*input.Element), 12)
	}
	if input.SkillName != nil {
		card.SkillName = truncateRunes(strings.TrimSpace(*input.SkillName), 30)
	}
	if input.SkillDescription != nil {
		card.SkillDescription = truncateRunes(strings.TrimSpace(*input.SkillDescription), 300)
	}
	if input.Backstory != nil {
		card.Backstory = truncateRunes(strings.TrimSpace(*input.Backstory), 1000)
	}
	if input.BackColor != nil {
		card.BackColor = normalizeHexColor(*input.BackColor, card.BackColor)
	}
	if input.BackText != nil {
		card.BackText = truncateRunes(strings.TrimSpace(*input.BackText), 500)
	}
	card.UpdatedAt = time.Now().UTC()
	s.markDirtyLocked()
	if set := s.cardSets[workID]; set != nil {
		set.UpdatedAt = card.UpdatedAt
	}
	if work := s.works[workID]; work != nil {
		work.UpdatedAt = card.UpdatedAt
	}
	result := copyValue(*card)
	return &result, nil
}

func (s *Service) AddCard(userID, workID string) (*cards.Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	set := s.cardSets[workID]
	if set == nil {
		return nil, apperr.NotFound("卡牌套组不存在")
	}
	if set.CardCount >= 24 {
		return nil, apperr.BadRequest("单个套组最多 24 张卡牌")
	}
	theme := s.cardThemes[set.ThemeID]
	if theme == nil {
		return nil, apperr.NotFound("卡牌主题不存在")
	}
	card := s.newCardLocked(userID, workID, theme, set.CardCount)
	s.cardsByID[card.ID] = card
	set.CardCount++
	set.UpdatedAt = card.CreatedAt
	work.PageCount = set.CardCount
	work.UpdatedAt = set.UpdatedAt
	result := copyValue(*card)
	return &result, nil
}

func (s *Service) DeleteCard(userID, workID, cardID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return appErr
	}
	card := s.cardsByID[cardID]
	if card == nil || card.SetID != workID || card.OwnerID != userID {
		return apperr.NotFound("卡牌不存在")
	}
	set := s.cardSets[workID]
	if set == nil {
		return apperr.NotFound("卡牌套组不存在")
	}
	if set.CardCount <= 1 {
		return apperr.BadRequest("套组至少保留一张卡牌")
	}
	delete(s.cardsByID, cardID)
	set.CardCount--
	set.UpdatedAt = time.Now().UTC()
	work.PageCount = set.CardCount
	work.UpdatedAt = set.UpdatedAt
	s.resequenceCardsLocked(workID)
	return nil
}

func (s *Service) GenerateCardArtJob(userID, workID, cardID string, requestIDs ...string) (*ai.Job, error) {
	s.mu.RLock()
	card := s.cardsByID[cardID]
	set := s.cardSets[workID]
	theme := (*cards.Theme)(nil)
	if set != nil {
		theme = s.cardThemes[set.ThemeID]
	}
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		s.mu.RUnlock()
		return nil, appErr
	}
	if card == nil || card.SetID != workID || set == nil || theme == nil {
		s.mu.RUnlock()
		return nil, apperr.NotFound("卡牌或主题不存在")
	}
	prompt := strings.Join([]string{card.Name, card.Title, card.Element, theme.Prompt, theme.Faction, "单张卡牌主图，正面构图，无文字"}, "，")
	s.mu.RUnlock()
	return s.CreateJob(userID, ai.CreateJobInput{
		RequestID:  firstRequestID(requestIDs),
		WorkID:     workID,
		Capability: ai.CapCard,
		Prompt:     prompt,
		Parameters: map[string]any{"cardId": cardID, "style": "卡牌幻想插画", "ratio": "1:1"},
	})
}

func (s *Service) generateCardArtLocked(ownerID, workID string, parameters map[string]any, prepared *gatewayResult) (map[string]any, error) {
	cardID := stringParameter(parameters, "cardId", "")
	card := s.cardsByID[cardID]
	set := s.cardSets[workID]
	if card == nil || card.SetID != workID || card.OwnerID != ownerID || set == nil {
		return nil, fmt.Errorf("卡牌不存在")
	}
	theme := s.cardThemes[set.ThemeID]
	if theme == nil {
		return nil, fmt.Errorf("卡牌主题不存在")
	}
	prompt := strings.Join([]string{card.Name, card.Title, card.Element, theme.Prompt, theme.Faction, "单张卡牌主图，正面构图，无文字"}, "，")
	style := firstNonEmpty(stringParameter(parameters, "style", ""), "卡牌幻想插画")
	imageURL := ""
	if gateway, gatewayErr := decodeGatewayResult(prepared); gatewayErr == nil {
		if urls := gatewayImageURLs(gateway.Images); len(urls) > 0 {
			imageURL = urls[0]
		} else if urls := gatewayImageURLs([]string{gateway.ImageURL}); len(urls) > 0 {
			imageURL = urls[0]
		}
	} else if strings.TrimSpace(s.cfg.AIGatewayURL) != "" {
		s.logger.Warn("AI gateway card generation failed; using local generator", "error", gatewayErr)
	}
	if imageURL == "" {
		imageURL = s.createArtwork(prompt, style, "1:1", ownerID)
	}
	now := time.Now().UTC()
	card.ImageURL = imageURL
	card.Status = "ready"
	card.UpdatedAt = now
	set.UpdatedAt = now
	if work := s.works[workID]; work != nil {
		work.UpdatedAt = now
		if work.CoverURL == "" || card.Index == 1 {
			work.CoverURL = imageURL
		}
	}
	return map[string]any{"images": []string{imageURL}, "imageUrl": imageURL, "cardId": cardID, "workType": "card"}, nil
}

func (s *Service) ExportCardSet(userID, workID string) (*media.Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	project := s.cardProjectLocked(workID)
	if project == nil {
		return nil, apperr.NotFound("卡牌套组不存在")
	}
	manifest := make([]cards.ExportCard, 0, len(project.Cards))
	for _, card := range project.Cards {
		manifest = append(manifest, cards.ExportCard{
			Index: card.Index, Type: card.Type, Name: card.Name, Title: card.Title,
			Rarity: card.Rarity, Role: card.Role, Cost: card.Cost, Attack: card.Attack,
			Health: card.Health, Element: card.Element, SkillName: card.SkillName,
			SkillDescription: card.SkillDescription, Backstory: card.Backstory,
			ImageURL: card.ImageURL, BackColor: card.BackColor, BackText: card.BackText,
		})
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	manifestBody, _ := json.MarshalIndent(map[string]any{
		"schemaVersion": 1,
		"set":           project.Set,
		"theme":         project.Theme,
		"cards":         manifest,
		"exportedAt":    time.Now().UTC(),
	}, "", "  ")
	manifestFile, _ := archive.Create("cards.json")
	_, _ = manifestFile.Write(manifestBody)
	for _, card := range project.Cards {
		body, extension := s.cardImageBodyLocked(card.ImageURL)
		if len(body) == 0 {
			continue
		}
		name := fmt.Sprintf("images/%02d-%s.%s", card.Index, safeFilenamePart(card.Name), extension)
		file, err := archive.Create(name)
		if err != nil {
			continue
		}
		_, _ = file.Write(body)
	}
	readme, _ := archive.Create("README.txt")
	_, _ = readme.Write([]byte("StarPage 卡牌套组导出\n\ncards.json 包含卡牌双面字段和图片相对路径；images/ 为本地生成或上传的卡面素材。\n"))
	if err := archive.Close(); err != nil {
		return nil, apperr.Internal("生成卡牌导出失败")
	}
	now := time.Now().UTC()
	artifactID := idgen.New("art")
	artifact := &artifactRecord{
		Artifact: media.Artifact{
			ID:        artifactID,
			OwnerID:   userID,
			Name:      safeFilenamePart(project.Set.Name) + "-卡牌套组.zip",
			MimeType:  "application/zip",
			Size:      int64(buffer.Len()),
			URL:       s.absoluteURL("/api/v1/artifacts/" + artifactID + "/download"),
			Status:    "ready",
			ExpiresAt: now.Add(7 * 24 * time.Hour),
			CreatedAt: now,
		},
		Body: buffer.Bytes(),
	}
	s.artifacts[artifactID] = artifact
	result := copyValue(artifact.Artifact)
	return &result, nil
}

func (s *Service) cardImageBodyLocked(url string) ([]byte, string) {
	path := strings.TrimPrefix(url, s.absoluteURL(""))
	if strings.HasPrefix(path, "/api/public/v1/artworks/") {
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/public/v1/artworks/"), ".svg")
		if artwork := s.artworks[id]; artwork != nil {
			return append([]byte(nil), artwork.Body...), "svg"
		}
	}
	if strings.HasPrefix(path, "/api/public/v1/assets/") {
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/public/v1/assets/"), "/content")
		if asset := s.assets[id]; asset != nil {
			body, err := s.readStorageKey(asset.StorageKey)
			if err == nil {
				extension := strings.TrimPrefix(filepath.Ext(asset.StorageKey), ".")
				return body, firstNonEmpty(extension, "bin")
			}
		}
	}
	return nil, ""
}

func (s *Service) cardProjectLocked(workID string) *cards.Project {
	set := s.cardSets[workID]
	if set == nil {
		return nil
	}
	theme := s.cardThemes[set.ThemeID]
	if theme == nil {
		return nil
	}
	items := make([]cards.Card, 0)
	for _, card := range s.cardsByID {
		if card.SetID == workID {
			items = append(items, copyValue(*card))
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Index < items[j].Index })
	return &cards.Project{Set: copyValue(*set), Theme: copyValue(*theme), Cards: items}
}

func (s *Service) newCardLocked(ownerID, workID string, theme *cards.Theme, index int) *cards.Card {
	cardType := []string{cards.TypeRole, cards.TypeItem, cards.TypeScene}[index%3]
	names := map[string][]string{
		cards.TypeRole:  {"巡星者", "守灯人", "山岚使者", "拾光少年", "月影祭司", "风语旅人", "云海守卫", "古籍修补师"},
		cards.TypeItem:  {"未寄出的星图", "照夜灯", "旧铜钥匙", "会呼吸的种子", "山海罗盘", "月光墨水", "风铃碎片", "时间信封"},
		cards.TypeScene: {"云上邮局", "星港渡口", "月光森林", "山海裂隙", "沉睡的图书馆", "风之回廊", "雾中灯塔", "屋顶花园"},
	}
	roles := []string{"输出", "防御", "辅助", "干扰"}
	rarity := "R"
	stats := [3]int{2, 1, 3}
	switch {
	case index == 0 || index%7 == 0:
		rarity = "SSR"
		stats = [3]int{4, 5, 8}
	case index%3 == 1:
		rarity = "SR"
		stats = [3]int{3, 3, 6}
	}
	role := "探索"
	if cardType == cards.TypeRole {
		role = roles[index%len(roles)]
	} else if cardType == cards.TypeScene {
		role = "驻留"
	}
	nameList := names[cardType]
	name := nameList[index%len(nameList)]
	if index >= len(nameList) {
		name = fmt.Sprintf("%s·%d", name, index/len(nameList)+1)
	}
	now := time.Now().UTC()
	return &cards.Card{
		ID:               idgen.New("crd"),
		SetID:            workID,
		OwnerID:          ownerID,
		Index:            index + 1,
		Type:             cardType,
		Name:             name,
		Title:            theme.Faction + " · " + map[string]string{cards.TypeRole: "人物", cards.TypeItem: "道具", cards.TypeScene: "场景"}[cardType],
		Rarity:           rarity,
		Role:             role,
		Cost:             stats[0],
		Attack:           stats[1],
		Health:           stats[2],
		Element:          theme.Faction,
		SkillName:        "微光共鸣",
		SkillDescription: "在关键时刻与同阵营卡牌共鸣，改变一次故事走向。",
		Backstory:        theme.Description,
		BackColor:        theme.Color,
		BackText:         theme.Name + " · 星页原创卡牌",
		Status:           "draft",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

func (s *Service) resequenceCardsLocked(workID string) {
	items := make([]*cards.Card, 0)
	for _, card := range s.cardsByID {
		if card.SetID == workID {
			items = append(items, card)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Index < items[j].Index })
	for index, card := range items {
		card.Index = index + 1
	}
}

func cardProjectCopy(project cards.Project) cards.Project {
	return copyValue(project)
}

func normalizeCardType(value string) string {
	switch strings.TrimSpace(value) {
	case cards.TypeRole, cards.TypeItem, cards.TypeScene:
		return strings.TrimSpace(value)
	default:
		return cards.TypeRole
	}
}

func normalizeCardRarity(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "SSR", "SR", "R":
		return strings.ToUpper(strings.TrimSpace(value))
	default:
		return "R"
	}
}

func normalizeHexColor(value, fallback string) string {
	value = strings.TrimSpace(value)
	if len(value) == 7 && strings.HasPrefix(value, "#") {
		return value
	}
	return fallback
}

func safeFilenamePart(value string) string {
	value = strings.TrimSpace(value)
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	value = replacer.Replace(value)
	if value == "" {
		return "starpage"
	}
	return truncateRunes(value, 40)
}

func cardPublicationPages(project *cards.Project) []editor.Page {
	pages := make([]editor.Page, 0, len(project.Cards))
	for index, card := range project.Cards {
		page := editor.Page{
			ID:              card.ID,
			Index:           index,
			Kind:            "card",
			Ratio:           content.RatioSquare,
			Background:      card.ImageURL,
			BackgroundColor: card.BackColor,
			Narration:       firstNonEmpty(card.SkillDescription, card.Backstory, card.Name),
			Objects:         []editor.CanvasObject{},
		}
		page.Objects = append(page.Objects,
			editor.CanvasObject{ID: idgen.New("obj"), Type: "text", X: 70, Y: 70, Width: 800, Height: 100, ZIndex: 2, Visible: true, Locked: false, Name: "卡名", Props: map[string]any{"text": card.Name, "fontSize": 62, "color": "#FFF8E8", "fontFamily": "Microsoft YaHei"}},
			editor.CanvasObject{ID: idgen.New("obj"), Type: "text", X: 70, Y: 180, Width: 760, Height: 80, ZIndex: 2, Visible: true, Locked: false, Name: "副标题", Props: map[string]any{"text": card.Title, "fontSize": 30, "color": "#F2D9A8", "fontFamily": "Microsoft YaHei"}},
		)
		pages = append(pages, page)
	}
	return pages
}
