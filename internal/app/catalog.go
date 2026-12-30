package app

import (
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type VoiceOption = ai.VoiceOption
type MusicOption = ai.MusicOption
type StyleOption = ai.StyleOption

type CharacterMotionCatalog struct {
	Actions     []string `json:"actions"`
	Expressions []string `json:"expressions"`
}

var characterActionOptions = []string{"站立", "奔跑", "伸手", "拥抱", "回头", "坐下", "跳跃", "挥手", "阅读", "沉思"}
var characterExpressionOptions = []string{"微笑", "惊喜", "难过", "生气", "好奇", "害羞", "坚定", "困倦", "大笑", "担忧"}

func (s *Service) CharacterMotionCatalog() CharacterMotionCatalog {
	return CharacterMotionCatalog{
		Actions:     append([]string(nil), characterActionOptions...),
		Expressions: append([]string(nil), characterExpressionOptions...),
	}
}

func normalizeMotionSelections(values, allowed []string, limit int) []string {
	allowedSet := make(map[string]bool, len(allowed))
	for _, value := range allowed {
		allowedSet[value] = true
	}
	seen := map[string]bool{}
	result := make([]string, 0, min(limit, len(values)))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if !allowedSet[value] || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
		if len(result) >= limit {
			break
		}
	}
	return result
}

type CardTheme = cards.Theme

func (s *Service) studioToolLocked(tool ai.ToolDefinition) ai.ToolDefinition {
	if ai.UsesImageCanvas(tool.Key) && s.localImagePreview() {
		tool.RunMode = "local-preview"
		tool.Points, tool.MemberPoints = 0, 0
	} else if tool.Key == "voice-clone" && (!tool.Enabled || s.voiceGateway == nil || s.speechProvider == nil) ||
		ai.UsesImageCanvas(tool.Key) && strings.TrimSpace(s.cfg.AIGatewayURL) == "" {
		tool.RunMode = "unavailable"
	}
	return tool
}

func (s *Service) Tools() []ai.ToolDefinition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]ai.ToolDefinition, 0, len(s.tools))
	for _, tool := range s.tools {
		if tool.Enabled {
			result = append(result, s.studioToolLocked(tool))
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Category == result[j].Category {
			return result[i].Name < result[j].Name
		}
		return result[i].Category < result[j].Category
	})
	return result
}

func (s *Service) Tool(toolKey string) (*ai.ToolDefinition, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tool, ok := s.tools[toolKey]
	if !ok || !tool.Enabled && toolKey != "voice-clone" {
		return nil, apperr.NotFound("AI 工具不存在")
	}
	tool = s.studioToolLocked(tool)
	return &tool, nil
}

func (s *Service) Presets(ownerID string) []ai.Preset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]ai.Preset, 0)
	for _, preset := range s.presets {
		if preset.Official || preset.OwnerID == ownerID {
			result = append(result, copyValue(*preset))
		}
	}
	ai.SortPresets(result, true)
	return result
}

func (s *Service) CreatePreset(ownerID, name, prompt string) (*ai.Preset, error) {
	return s.CreatePresetForTool(ownerID, name, prompt, "")
}

func (s *Service) CreatePresetForTool(ownerID, name, prompt, toolKey string) (*ai.Preset, error) {
	name, prompt = strings.TrimSpace(name), strings.TrimSpace(prompt)
	if name == "" || len([]rune(name)) > 40 || prompt == "" || len([]rune(prompt)) > 2000 {
		return nil, apperr.BadRequest("预设名称需为 1-40 个字符，提示词需为 1-2000 个字符")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if user := s.users[ownerID]; user == nil || user.Status != identity.StatusActive || user.DeletedAt != nil {
		return nil, apperr.Unauthorized("用户不可用")
	}
	toolKey = strings.TrimSpace(toolKey)
	if toolKey != "" {
		tool, ok := s.tools[toolKey]
		if !ok || !tool.Enabled {
			return nil, apperr.BadRequest("关联的 AI 工具不存在或已停用")
		}
	}
	preset := &ai.Preset{
		ID:          idgen.New("pre"),
		OwnerID:     ownerID,
		Name:        strings.TrimSpace(name),
		Description: truncateRunes(prompt, 60),
		Prompt:      strings.TrimSpace(prompt),
		ToolKey:     toolKey,
		CreatedAt:   time.Now().UTC(),
	}
	s.presets[preset.ID] = preset
	s.markDirtyLocked()
	result := copyValue(*preset)
	return &result, nil
}

// MarkPresetUsed records recency for the "recently used" section. Official
// presets are shared, so only a user's own preset can be marked by that user.
func (s *Service) MarkPresetUsed(ownerID, presetID string) (*ai.Preset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if user := s.users[ownerID]; user == nil || user.Status != identity.StatusActive || user.DeletedAt != nil {
		return nil, apperr.Unauthorized("用户不可用")
	}
	preset := s.presets[presetID]
	if preset == nil {
		return nil, apperr.NotFound("预设不存在")
	}
	if !preset.Official && preset.OwnerID != ownerID {
		return nil, apperr.Forbidden("无权使用该预设")
	}
	now := time.Now().UTC()
	preset.LastUsedAt = &now
	s.markDirtyLocked()
	result := copyValue(*preset)
	return &result, nil
}

func (s *Service) AdminOfficialPresets() []ai.Preset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]ai.Preset, 0)
	for _, preset := range s.presets {
		if preset.Official {
			result = append(result, copyValue(*preset))
		}
	}
	ai.SortPresets(result, false)
	return result
}

func (s *Service) UpsertOfficialPreset(actor identity.Actor, presetID string, input ai.Preset) (*ai.Preset, error) {
	name := strings.TrimSpace(input.Name)
	prompt := strings.TrimSpace(input.Prompt)
	if name == "" || len([]rune(name)) > 40 {
		return nil, apperr.BadRequest("模板名称需为 1-40 个字符")
	}
	if prompt == "" || len([]rune(prompt)) > 2000 {
		return nil, apperr.BadRequest("模板提示词需为 1-2000 个字符")
	}
	toolKey := strings.TrimSpace(input.ToolKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "ai.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if toolKey != "" {
		if tool, ok := s.tools[toolKey]; !ok || !tool.Enabled {
			return nil, apperr.BadRequest("关联工具不存在或已停用")
		}
	}
	var preset *ai.Preset
	if presetID != "" {
		preset = s.presets[presetID]
		if preset == nil {
			for _, candidate := range s.presets {
				if candidate.ID == presetID {
					preset = candidate
					break
				}
			}
		}
		if preset == nil || !preset.Official {
			return nil, apperr.NotFound("官方模板不存在")
		}
	}
	action := "admin.ai.preset.update"
	if preset == nil {
		preset = &ai.Preset{ID: idgen.New("pre"), CreatedAt: time.Now().UTC()}
		action = "admin.ai.preset.create"
	}
	preset.Name = name
	preset.Description = truncateRunes(firstNonEmpty(input.Description, prompt), 120)
	preset.Prompt = prompt
	preset.ToolKey = toolKey
	preset.Official = true
	preset.OwnerID = ""
	s.presets[preset.ID] = preset
	s.auditLocked(actor, action, "preset", preset.ID, "保存官方提示词模板《"+preset.Name+"》")
	s.markDirtyLocked()
	result := copyValue(*preset)
	return &result, nil
}

func (s *Service) DeleteOfficialPreset(actor identity.Actor, presetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "ai.write")
	if permissionErr != nil {
		return permissionErr
	}
	preset := s.presets[presetID]
	if preset == nil || !preset.Official {
		return apperr.NotFound("官方模板不存在")
	}
	delete(s.presets, presetID)
	s.auditLocked(actor, "admin.ai.preset.delete", "preset", presetID, "删除官方提示词模板《"+preset.Name+"》")
	s.markDirtyLocked()
	return nil
}

func (s *Service) Voices() []VoiceOption {
	s.mu.RLock()
	defer s.mu.RUnlock()
	voices := make([]VoiceOption, 0, len(s.voices))
	for _, voice := range s.voices {
		if voice.Enabled {
			voices = append(voices, copyValue(voice))
		}
	}
	sort.SliceStable(voices, func(i, j int) bool { return voices[i].ID < voices[j].ID })
	return voices
}

func (s *Service) MusicLibrary() []MusicOption {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tracks := make([]MusicOption, 0, len(s.music))
	for _, track := range s.music {
		if track.Enabled {
			tracks = append(tracks, copyValue(track))
		}
	}
	sort.SliceStable(tracks, func(i, j int) bool { return tracks[i].ID < tracks[j].ID })
	return tracks
}

func (s *Service) Styles() []StyleOption {
	s.mu.RLock()
	defer s.mu.RUnlock()
	styles := make([]StyleOption, 0, len(s.styles))
	for _, style := range s.styles {
		if style.Enabled {
			styles = append(styles, copyValue(style))
		}
	}
	sort.SliceStable(styles, func(i, j int) bool { return styles[i].Name < styles[j].Name })
	return styles
}

// seedCreativeCatalog installs the built-in voice, music and style catalogs.
// Operators can later change copyright, availability and style versions without
// editing code; public endpoints only expose enabled entries.
func (s *Service) seedCreativeCatalog() {
	if len(s.voices) == 0 {
		for _, voice := range []VoiceOption{
			{ID: "star-gentle", Name: "星野 · 温柔女声", Description: "适合睡前故事和低龄儿童阅读。", Gender: "女", Age: "青年", Style: "温柔、慢速", PreviewText: "月亮升起来的时候，云朵邮局才真正开始营业。"},
			{ID: "storyteller", Name: "阿川 · 故事叔叔", Description: "富有角色感，适合冒险与童话。", Gender: "男", Age: "中年", Style: "温暖、叙事感", PreviewText: "在很远很远的山里，住着一只会修云朵的小狐狸。"},
			{ID: "childlike", Name: "小铃铛 · 童声", Description: "清亮自然，适合儿童视角。", Gender: "女", Age: "儿童", Style: "天真、轻快", PreviewText: "我把一颗星星种在花盆里，它会发芽吗？"},
			{ID: "calm", Name: "闻溪 · 沉静女声", Description: "克制、克制，适合散文与成长故事。", Gender: "女", Age: "青年", Style: "沉静、克制", PreviewText: "有些话没有说出口，却一直在心里发光。"},
			{ID: "narrator", Name: "衡远 · 纪录片旁白", Description: "稳定、清晰，适合科普与教育。", Gender: "男", Age: "中年", Style: "清晰、稳重", PreviewText: "每一个故事，都从一次认真的观察开始。", Premium: true},
		} {
			voice.Enabled = true
			s.voices[voice.ID] = voice
		}
	}
	if len(s.music) == 0 {
		for _, track := range []MusicOption{
			{ID: "music-starlight", Title: "穿过星光的信", Mood: "温柔、梦幻", Duration: 126, Tags: []string{"钢琴", "弦乐", "睡前"}, Copyright: "星页原创授权"},
			{ID: "music-rain", Title: "雨落在玻璃窗", Mood: "安静、治愈", Duration: 148, Tags: []string{"环境音", "钢琴"}, Copyright: "星页原创授权"},
			{ID: "music-adventure", Title: "出发去云朵尽头", Mood: "轻快、冒险", Duration: 112, Tags: []string{"木琴", "弦乐", "节奏"}, Copyright: "星页原创授权"},
			{ID: "music-forest", Title: "森林里的小路", Mood: "神秘、好奇", Duration: 160, Tags: []string{"长笛", "自然声"}, Copyright: "星页原创授权"},
			{ID: "music-goodnight", Title: "晚安，小星球", Mood: "安静、舒缓", Duration: 180, Tags: []string{"八音盒", "氛围"}, Copyright: "星页原创授权"},
		} {
			track.Enabled = true
			s.music[track.ID] = track
		}
	}
	if len(s.styles) == 0 {
		for _, style := range []StyleOption{
			{Name: "柔光水彩", Category: "星页", Prompt: "柔光水彩、纸纤维纹理、低饱和暖色、诗意的儿童故事插画", PreviewURL: s.seedIllustration("style-watercolor"), Tags: []string{"治愈", "水彩"}},
			{Name: "东方剪纸", Category: "星页", Prompt: "东方剪纸、层叠纸张、留白构图、朱红与靛蓝", PreviewURL: s.seedIllustration("style-papercut"), Tags: []string{"东方", "拼贴"}},
			{Name: "电影感插画", Category: "专业", Prompt: "电影感构图、体积光、细腻材质、儿童故事跨页", PreviewURL: s.seedIllustration("style-cinematic"), Tags: []string{"光影", "叙事"}},
			{Name: "蜡笔童话", Category: "儿童", Prompt: "蜡笔质感、柔软边缘、明亮配色、充满童趣", PreviewURL: s.seedIllustration("style-crayon"), Tags: []string{"童趣", "蜡笔"}},
			{Name: "数字拼贴", Category: "现代", Prompt: "现代数字拼贴、几何色块、纸张肌理、编辑设计感", PreviewURL: s.seedIllustration("style-collage"), Tags: []string{"现代", "拼贴"}},
		} {
			style.ID = idgen.New("sty")
			style.Version = 1
			style.Enabled = true
			s.styles[style.ID] = style
		}
	}
}

func (s *Service) AdminCreativeCatalog() *ai.CreativeCatalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	voices := make([]VoiceOption, 0, len(s.voices))
	for _, voice := range s.voices {
		voices = append(voices, copyValue(voice))
	}
	music := make([]MusicOption, 0, len(s.music))
	for _, track := range s.music {
		music = append(music, copyValue(track))
	}
	styles := make([]StyleOption, 0, len(s.styles))
	for _, style := range s.styles {
		styles = append(styles, copyValue(style))
	}
	result := &ai.CreativeCatalog{Voices: voices, Music: music, Styles: styles}
	ai.SortCreativeCatalog(result)
	return result
}

type VoiceUpdateInput struct {
	Name             *string `json:"name"`
	Description      *string `json:"description"`
	Style            *string `json:"style"`
	CopyrightFileURL *string `json:"copyrightFileUrl"`
	ProviderVoiceID  *string `json:"providerVoiceId"`
	Premium          *bool   `json:"premium"`
	Enabled          *bool   `json:"enabled"`
}

func (s *Service) UpdateVoice(actor identity.Actor, voiceID string, input VoiceUpdateInput) (*VoiceOption, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "ai.write")
	if err != nil {
		return nil, err
	}
	for _, err := range []error{catalogText(input.Name, 40, true), catalogText(input.Description, 200, false), catalogText(input.Style, 40, false), catalogText(input.ProviderVoiceID, 80, false), catalogURL(input.CopyrightFileURL)} {
		if err != nil {
			return nil, err
		}
	}
	voice, ok := s.voices[voiceID]
	if !ok {
		return nil, apperr.NotFound("音色不存在")
	}
	before := copyValue(voice)
	if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
		voice.Name = truncateRunes(strings.TrimSpace(*input.Name), 40)
	}
	if input.Description != nil {
		voice.Description = truncateRunes(strings.TrimSpace(*input.Description), 200)
	}
	if input.Style != nil {
		voice.Style = truncateRunes(strings.TrimSpace(*input.Style), 40)
	}
	if input.CopyrightFileURL != nil {
		voice.CopyrightFileURL = truncateRunes(strings.TrimSpace(*input.CopyrightFileURL), 300)
	}
	if input.ProviderVoiceID != nil {
		voice.ProviderVoiceID = truncateRunes(strings.TrimSpace(*input.ProviderVoiceID), 80)
	}
	if input.Premium != nil {
		voice.Premium = *input.Premium
	}
	if input.Enabled != nil {
		voice.Enabled = *input.Enabled
	}
	s.voices[voiceID] = voice
	s.auditChangeLocked(actor, "admin.catalog.voice", "voice", voiceID, "更新音色配置",
		map[string]any{"name": before.Name, "enabled": before.Enabled, "premium": before.Premium},
		map[string]any{"name": voice.Name, "enabled": voice.Enabled, "premium": voice.Premium})
	result := copyValue(voice)
	return &result, nil
}

type MusicUpdateInput struct {
	Title            *string `json:"title"`
	Mood             *string `json:"mood"`
	Copyright        *string `json:"copyright"`
	CopyrightFileURL *string `json:"copyrightFileUrl"`
	ProviderTrackID  *string `json:"providerTrackId"`
	Premium          *bool   `json:"premium"`
	Enabled          *bool   `json:"enabled"`
}

func (s *Service) UpdateMusic(actor identity.Actor, musicID string, input MusicUpdateInput) (*MusicOption, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "ai.write")
	if err != nil {
		return nil, err
	}
	for _, err := range []error{catalogText(input.Title, 60, true), catalogText(input.Mood, 40, false), catalogText(input.Copyright, 80, false), catalogText(input.ProviderTrackID, 80, false), catalogURL(input.CopyrightFileURL)} {
		if err != nil {
			return nil, err
		}
	}
	track, ok := s.music[musicID]
	if !ok {
		return nil, apperr.NotFound("音乐不存在")
	}
	before := copyValue(track)
	if input.Title != nil && strings.TrimSpace(*input.Title) != "" {
		track.Title = truncateRunes(strings.TrimSpace(*input.Title), 60)
	}
	if input.Mood != nil {
		track.Mood = truncateRunes(strings.TrimSpace(*input.Mood), 40)
	}
	if input.Copyright != nil {
		track.Copyright = truncateRunes(strings.TrimSpace(*input.Copyright), 80)
	}
	if input.CopyrightFileURL != nil {
		track.CopyrightFileURL = truncateRunes(strings.TrimSpace(*input.CopyrightFileURL), 300)
	}
	if input.ProviderTrackID != nil {
		track.ProviderTrackID = truncateRunes(strings.TrimSpace(*input.ProviderTrackID), 80)
	}
	if input.Premium != nil {
		track.Premium = *input.Premium
	}
	if input.Enabled != nil {
		track.Enabled = *input.Enabled
	}
	s.music[musicID] = track
	s.auditChangeLocked(actor, "admin.catalog.music", "music", musicID, "更新音乐版权与启用状态",
		map[string]any{"title": before.Title, "copyright": before.Copyright, "enabled": before.Enabled},
		map[string]any{"title": track.Title, "copyright": track.Copyright, "enabled": track.Enabled})
	result := copyValue(track)
	return &result, nil
}

type StyleUpdateInput struct {
	Name    *string   `json:"name"`
	Prompt  *string   `json:"prompt"`
	Tags    *[]string `json:"tags"`
	Enabled *bool     `json:"enabled"`
}

func (s *Service) UpdateStyle(actor identity.Actor, styleID string, input StyleUpdateInput) (*StyleOption, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "ai.write")
	if err != nil {
		return nil, err
	}
	for _, err := range []error{catalogText(input.Name, 40, true), catalogText(input.Prompt, 500, true)} {
		if err != nil {
			return nil, err
		}
	}
	style, ok := s.styles[styleID]
	if !ok {
		return nil, apperr.NotFound("风格不存在")
	}
	before := copyValue(style)
	if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
		style.Name = truncateRunes(strings.TrimSpace(*input.Name), 40)
	}
	if input.Prompt != nil && strings.TrimSpace(*input.Prompt) != "" {
		style.Prompt = truncateRunes(strings.TrimSpace(*input.Prompt), 500)
	}
	if input.Tags != nil {
		style.Tags = sanitizeTags(*input.Tags)
	}
	if input.Enabled != nil {
		style.Enabled = *input.Enabled
	}
	if input.Name != nil || input.Prompt != nil || input.Tags != nil {
		style.Version++
		style.PreviewURL = s.artworkPreviewLocked(style.Prompt, style.Name)
	}
	s.styles[styleID] = style
	s.auditChangeLocked(actor, "admin.catalog.style", "style", styleID, "更新风格提示词",
		map[string]any{"name": before.Name, "prompt": before.Prompt, "version": before.Version, "enabled": before.Enabled},
		map[string]any{"name": style.Name, "prompt": style.Prompt, "version": style.Version, "enabled": style.Enabled})
	result := copyValue(style)
	return &result, nil
}

func (s *Service) artworkPreviewLocked(prompt, style string) string {
	return s.createArtwork(prompt, style, "4:3")
}
