package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
)

type WorkFilter struct {
	Type     string
	Status   string
	SeriesID string
	Query    string
	Sort     string
	Trashed  bool
	Page     int
	PageSize int
}

type WorkList struct {
	Items    []content.Work   `json:"items"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Series   []content.Series `json:"series"`
}

type WorkDetail struct {
	Work     content.Work     `json:"work"`
	Book     *content.Book    `json:"book,omitempty"`
	Video    *video.Project   `json:"video,omitempty"`
	CardSet  *cards.Project   `json:"cardSet,omitempty"`
	Document *editor.Document `json:"document,omitempty"`
	Series   *content.Series  `json:"series,omitempty"`
}

type PatchWorkInput struct {
	Title    *string   `json:"title"`
	Subtitle *string   `json:"subtitle"`
	CoverURL *string   `json:"coverUrl"`
	Tags     *[]string `json:"tags"`
	SeriesID *string   `json:"seriesId"`
	Style    *string   `json:"style"`
	AgeRange *string   `json:"ageRange"`
}

type CreateSeriesInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

func (s *Service) ListWorks(userID string, filter WorkFilter) (*WorkList, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 || filter.PageSize > 100 {
		filter.PageSize = 24
	}
	query := strings.ToLower(strings.TrimSpace(filter.Query))

	s.mu.RLock()
	defer s.mu.RUnlock()
	var searchIndex map[string]searchTokenSet
	if query != "" {
		searchIndex = s.workSearchIndexLocked()
	}
	items := make([]content.Work, 0)
	for _, work := range s.works {
		if work.OwnerID != userID {
			continue
		}
		// 回收站视图只显示已软删除作品，普通列表则排除它们。
		if filter.Trashed != (work.DeletedAt != nil) {
			continue
		}
		if filter.Type != "" && filter.Type != "all" && work.Type != filter.Type {
			continue
		}
		if filter.Status != "" && filter.Status != "all" && work.Status != filter.Status {
			continue
		}
		if filter.SeriesID != "" && work.SeriesID != filter.SeriesID {
			continue
		}
		if query != "" && !matchesSearchIndex(searchIndex, work.ID, query) {
			continue
		}
		items = append(items, copyValue(*work))
	}
	if filter.Trashed {
		sort.SliceStable(items, func(i, j int) bool { return items[i].DeletedAt.After(*items[j].DeletedAt) })
	} else {
		switch filter.Sort {
		case "created":
			sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
		case "title":
			sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Title) < strings.ToLower(items[j].Title) })
		default:
			sort.SliceStable(items, func(i, j int) bool { return items[i].UpdatedAt.After(items[j].UpdatedAt) })
		}
	}
	total := len(items)
	start := (filter.Page - 1) * filter.PageSize
	if start > total {
		start = total
	}
	end := start + filter.PageSize
	if end > total {
		end = total
	}
	series := make([]content.Series, 0)
	for _, item := range s.series {
		if item.OwnerID == userID {
			series = append(series, copyValue(*item))
		}
	}
	sort.SliceStable(series, func(i, j int) bool { return series[i].UpdatedAt.After(series[j].UpdatedAt) })
	return &WorkList{Items: items[start:end], Total: total, Page: filter.Page, PageSize: filter.PageSize, Series: series}, nil
}

func (s *Service) CreateWork(userID string, input content.CreateWorkInput) (*WorkDetail, error) {
	workType := strings.TrimSpace(input.Type)
	if workType == "" {
		workType = content.WorkTypeBook
	}
	switch workType {
	case content.WorkTypeBook, content.WorkTypeVideo, content.WorkTypeImage, content.WorkTypeCard, content.WorkTypeAudio:
	default:
		return nil, apperr.BadRequest("不支持的作品类型")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = defaultWorkTitle(workType)
	}
	ratio := normalizeRatio(input.Ratio)
	style := strings.TrimSpace(input.Style)
	if style == "" {
		style = "治愈手绘"
	}
	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	workID := idgen.New("wrk")
	cover := s.createArtwork(title+" "+input.Theme, style, ratio)
	work := &content.Work{
		ID:        workID,
		OwnerID:   userID,
		OwnerName: user.Nickname,
		Type:      workType,
		Title:     title,
		Subtitle:  strings.TrimSpace(input.Subtitle),
		CoverURL:  cover,
		Style:     style,
		Ratio:     ratio,
		Language:  firstNonEmpty(input.Language, "zh-CN"),
		AgeRange:  firstNonEmpty(input.AgeRange, "3-6岁"),
		Tags:      append([]string(nil), input.Tags...),
		Status:    content.StatusDraft,
		SeriesID:  strings.TrimSpace(input.SeriesID),
		PageCount: 1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.works[work.ID] = work
	if work.SeriesID != "" {
		s.refreshSeriesCountLocked(work.SeriesID)
	}

	detail := &WorkDetail{Work: copyValue(*work)}
	if workType == content.WorkTypeBook {
		book := &content.Book{
			WorkID:      workID,
			Step:        1,
			Theme:       strings.TrimSpace(input.Theme),
			Genre:       firstNonEmpty(input.Genre, "童话"),
			AgeRange:    work.AgeRange,
			Language:    work.Language,
			Perspective: "第三人称",
			WordTarget:  600,
			Characters:  []content.Character{},
			Shots:       []content.Shot{},
			UpdatedAt:   now,
		}
		s.books[workID] = book
		bookCopy := copyValue(*book)
		detail.Book = &bookCopy
		document := s.newDocumentLocked(work, user, book)
		s.documents[workID] = document
		documentCopy := copyValue(*document)
		detail.Document = &documentCopy
		s.addRevisionLocked(document, "创建绘本", false)
	}
	if workType == content.WorkTypeVideo {
		project := &video.Project{
			WorkID:           workID,
			OwnerID:          userID,
			Step:             video.StepStory,
			Theme:            strings.TrimSpace(input.Theme),
			Genre:            firstNonEmpty(input.Genre, "成长故事"),
			Style:            style,
			Ratio:            ratio,
			Voice:            "star-gentle",
			SubtitleStyle:    "candy",
			SubtitleFontSize: 42,
			SubtitlePosition: "bottom",
			CoverTitle:       title,
			CoverURL:         cover,
			Shots:            []video.Shot{},
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		s.videos[workID] = project
		projectCopy := copyValue(*project)
		detail.Video = &projectCopy
	}
	s.recordUserEventLocked(userID, "create_work", workType)
	return detail, nil
}

func (s *Service) GetWork(userID, workID string) (*WorkDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	result := &WorkDetail{Work: copyValue(*work)}
	if book := s.books[workID]; book != nil {
		bookCopy := copyValue(*book)
		result.Book = &bookCopy
	}
	if project := s.videos[workID]; project != nil {
		videoCopy := copyValue(*project)
		result.Video = &videoCopy
	}
	if project := s.cardProjectLocked(workID); project != nil {
		cardCopy := cardProjectCopy(*project)
		result.CardSet = &cardCopy
	}
	if document := s.documents[workID]; document != nil {
		documentCopy := copyValue(*document)
		result.Document = &documentCopy
	}
	if series := s.series[work.SeriesID]; series != nil {
		seriesCopy := copyValue(*series)
		result.Series = &seriesCopy
	}
	return result, nil
}

func (s *Service) PatchWork(userID, workID string, input PatchWorkInput) (*content.Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return nil, apperr.BadRequest("作品标题不能为空")
		}
		work.Title = title
		if document := s.documents[workID]; document != nil {
			document.Meta.Title = title
			document.Revision++
			document.UpdatedAt = time.Now().UTC()
		}
	}
	if input.Subtitle != nil {
		work.Subtitle = strings.TrimSpace(*input.Subtitle)
	}
	if input.CoverURL != nil {
		work.CoverURL = strings.TrimSpace(*input.CoverURL)
	}
	if input.Tags != nil {
		work.Tags = sanitizeTags(*input.Tags)
	}
	if input.Style != nil && strings.TrimSpace(*input.Style) != "" {
		work.Style = strings.TrimSpace(*input.Style)
	}
	if input.AgeRange != nil && strings.TrimSpace(*input.AgeRange) != "" {
		work.AgeRange = strings.TrimSpace(*input.AgeRange)
	}
	if input.SeriesID != nil {
		oldSeries := work.SeriesID
		newSeries := strings.TrimSpace(*input.SeriesID)
		if newSeries != "" {
			series := s.series[newSeries]
			if series == nil || series.OwnerID != userID {
				return nil, apperr.BadRequest("系列不存在")
			}
		}
		work.SeriesID = newSeries
		if oldSeries != "" {
			s.refreshSeriesCountLocked(oldSeries)
		}
		if newSeries != "" {
			s.refreshSeriesCountLocked(newSeries)
		}
	}
	work.UpdatedAt = time.Now().UTC()
	result := copyValue(*work)
	return &result, nil
}

func (s *Service) DeleteWork(userID, workID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return appErr
	}
	now := time.Now().UTC()
	work.DeletedAt = &now
	work.Status = content.StatusArchived
	work.UpdatedAt = now
	for _, publication := range s.publications {
		if publication.WorkID == workID {
			publication.Status = "archived"
		}
	}
	if work.SeriesID != "" {
		s.refreshSeriesCountLocked(work.SeriesID)
	}
	return nil
}

// RestoreWork undoes the author's soft delete and returns the work to draft.
func (s *Service) RestoreWork(userID, workID string) (*content.Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	work := s.works[workID]
	if work == nil || work.OwnerID != userID {
		return nil, apperr.NotFound("作品不存在")
	}
	if work.DeletedAt == nil {
		return nil, apperr.Conflict("作品不在回收站中")
	}
	now := time.Now().UTC()
	work.DeletedAt = nil
	work.Status = content.StatusDraft
	work.PublishedAt = nil
	work.UpdatedAt = now
	if work.SeriesID != "" {
		s.refreshSeriesCountLocked(work.SeriesID)
	}
	result := copyValue(*work)
	return &result, nil
}

// PurgeWork lets the author permanently delete a trashed work. Active works must
// be trashed first so a single click cannot destroy content irreversibly.
func (s *Service) PurgeWork(userID, workID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	work := s.works[workID]
	if work == nil || work.OwnerID != userID {
		return apperr.NotFound("作品不存在")
	}
	if work.DeletedAt == nil {
		return apperr.Conflict("请先将作品移入回收站")
	}
	seriesID := work.SeriesID
	delete(s.works, workID)
	delete(s.books, workID)
	delete(s.documents, workID)
	delete(s.revisions, workID)
	delete(s.videos, workID)
	delete(s.cardSets, workID)
	delete(s.printOrders, workID)
	for publicationID, publication := range s.publications {
		if publication.WorkID == workID {
			delete(s.publications, publicationID)
		}
	}
	for cardID, card := range s.cardsByID {
		if card.SetID == workID {
			delete(s.cardsByID, cardID)
		}
	}
	for reviewID, review := range s.reviews {
		if review.WorkID == workID {
			delete(s.reviews, reviewID)
		}
	}
	if seriesID != "" {
		s.refreshSeriesCountLocked(seriesID)
	}
	return nil
}

func (s *Service) DuplicateWork(userID, workID string) (*WorkDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	original, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	now := time.Now().UTC()
	workCopy := copyValue(*original)
	workCopy.ID = idgen.New("wrk")
	workCopy.Title = original.Title + " · 副本"
	workCopy.Status = content.StatusDraft
	workCopy.PublishedAt = nil
	workCopy.LikeCount = 0
	workCopy.FavoriteCount = 0
	workCopy.ViewCount = 0
	workCopy.DeletedAt = nil
	workCopy.CreatedAt = now
	workCopy.UpdatedAt = now
	s.works[workCopy.ID] = &workCopy
	result := &WorkDetail{Work: copyValue(workCopy)}

	if originalBook := s.books[workID]; originalBook != nil {
		bookCopy := copyValue(*originalBook)
		bookCopy.WorkID = workCopy.ID
		bookCopy.UpdatedAt = now
		for i := range bookCopy.Characters {
			bookCopy.Characters[i].ID = idgen.New("chr")
			bookCopy.Characters[i].CreatedAt = now
		}
		for i := range bookCopy.Shots {
			bookCopy.Shots[i].ID = idgen.New("sht")
		}
		s.books[workCopy.ID] = &bookCopy
		bookView := copyValue(bookCopy)
		result.Book = &bookView
	}
	if originalDocument := s.documents[workID]; originalDocument != nil {
		documentCopy := copyValue(*originalDocument)
		documentCopy.WorkID = workCopy.ID
		documentCopy.Revision = 1
		documentCopy.Meta.Title = workCopy.Title
		documentCopy.UpdatedAt = now
		for i := range documentCopy.Pages {
			documentCopy.Pages[i].ID = idgen.New("pg")
			for j := range documentCopy.Pages[i].Objects {
				documentCopy.Pages[i].Objects[j].ID = idgen.New("obj")
			}
		}
		s.documents[workCopy.ID] = &documentCopy
		documentView := copyValue(documentCopy)
		result.Document = &documentView
		s.addRevisionLocked(&documentCopy, "复制作品", false)
	}
	if originalVideo := s.videos[workID]; originalVideo != nil {
		videoCopy := copyValue(*originalVideo)
		videoCopy.WorkID = workCopy.ID
		videoCopy.CreatedAt = now
		videoCopy.UpdatedAt = now
		for i := range videoCopy.Shots {
			videoCopy.Shots[i].ID = idgen.New("vsh")
		}
		s.videos[workCopy.ID] = &videoCopy
		videoView := copyValue(videoCopy)
		result.Video = &videoView
	}
	if originalSet := s.cardSets[workID]; originalSet != nil {
		setCopy := copyValue(*originalSet)
		setCopy.ID = workCopy.ID
		setCopy.WorkID = workCopy.ID
		setCopy.CreatedAt = now
		setCopy.UpdatedAt = now
		s.cardSets[workCopy.ID] = &setCopy
		items := make([]cards.Card, 0)
		for _, card := range s.cardsByID {
			if card.SetID != workID {
				continue
			}
			cardCopy := copyValue(*card)
			cardCopy.ID = idgen.New("crd")
			cardCopy.SetID = workCopy.ID
			cardCopy.OwnerID = userID
			cardCopy.CreatedAt = now
			cardCopy.UpdatedAt = now
			s.cardsByID[cardCopy.ID] = &cardCopy
			items = append(items, cardCopy)
		}
		if theme := s.cardThemes[setCopy.ThemeID]; theme != nil {
			project := cards.Project{Set: setCopy, Theme: copyValue(*theme), Cards: items}
			result.CardSet = &project
		}
	}
	return result, nil
}

func (s *Service) GetBook(userID, workID string) (*content.Book, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	book := s.books[workID]
	if book == nil {
		return nil, apperr.NotFound("绘本设定不存在")
	}
	result := copyValue(*book)
	return &result, nil
}

func (s *Service) PatchBook(userID, workID string, patch content.BookPatch) (*content.Book, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	book := s.books[workID]
	if book == nil {
		return nil, apperr.NotFound("绘本设定不存在")
	}
	storyChanged := false
	if patch.Step != nil {
		if *patch.Step < 1 || *patch.Step > 4 {
			return nil, apperr.BadRequest("创作步骤必须在 1-4 之间")
		}
		book.Step = *patch.Step
	}
	if patch.Theme != nil {
		book.Theme = strings.TrimSpace(*patch.Theme)
	}
	if patch.Genre != nil {
		book.Genre = strings.TrimSpace(*patch.Genre)
	}
	if patch.AgeRange != nil {
		book.AgeRange = strings.TrimSpace(*patch.AgeRange)
		work.AgeRange = book.AgeRange
	}
	if patch.Language != nil {
		book.Language = strings.TrimSpace(*patch.Language)
		work.Language = book.Language
	}
	if patch.Perspective != nil {
		book.Perspective = strings.TrimSpace(*patch.Perspective)
	}
	if patch.WordTarget != nil {
		if *patch.WordTarget < 100 || *patch.WordTarget > 10000 {
			return nil, apperr.BadRequest("目标字数需在 100-10000 之间")
		}
		book.WordTarget = *patch.WordTarget
	}
	if patch.DeepThink != nil {
		book.DeepThink = *patch.DeepThink
	}
	if patch.WebSearch != nil {
		book.WebSearch = *patch.WebSearch
	}
	if patch.Personification != nil {
		book.Personification = *patch.Personification
	}
	if patch.Story != nil {
		book.Story = strings.TrimSpace(*patch.Story)
		storyChanged = true
	}
	if patch.Synopsis != nil {
		book.Synopsis = strings.TrimSpace(*patch.Synopsis)
	}
	if patch.Moral != nil {
		book.Moral = strings.TrimSpace(*patch.Moral)
	}
	if patch.Characters != nil {
		characters := copyValue(*patch.Characters)
		for i := range characters {
			if characters[i].ID == "" {
				characters[i].ID = idgen.New("chr")
			}
			if characters[i].CreatedAt.IsZero() {
				characters[i].CreatedAt = time.Now().UTC()
			}
		}
		book.Characters = characters
	}
	if patch.Shots != nil {
		shots := copyValue(*patch.Shots)
		for i := range shots {
			if shots[i].ID == "" {
				shots[i].ID = idgen.New("sht")
			}
			shots[i].Index = i + 1
		}
		book.Shots = shots
	}
	if storyChanged {
		book.StoryVersion++
	}
	now := time.Now().UTC()
	book.UpdatedAt = now
	work.UpdatedAt = now
	result := copyValue(*book)
	return &result, nil
}

func (s *Service) AddCharacter(userID, workID string, input content.CreateCharacterInput) (*content.Character, error) {
	if strings.TrimSpace(input.Name) == "" {
		return nil, apperr.BadRequest("角色名称不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	book := s.books[workID]
	if book == nil {
		return nil, apperr.NotFound("绘本设定不存在")
	}
	now := time.Now().UTC()
	style := firstNonEmpty(input.Style, work.Style)
	character := content.Character{
		ID:          idgen.New("chr"),
		Name:        strings.TrimSpace(input.Name),
		Category:    firstNonEmpty(input.Category, "主角"),
		Role:        strings.TrimSpace(input.Role),
		Age:         strings.TrimSpace(input.Age),
		Gender:      strings.TrimSpace(input.Gender),
		Appearance:  strings.TrimSpace(input.Appearance),
		Style:       style,
		Prompt:      strings.TrimSpace(input.Prompt),
		RefImageURL: strings.TrimSpace(input.RefImageURL),
		Actions:     normalizeMotionSelections(input.Actions, characterActionOptions, 4),
		Expressions: normalizeMotionSelections(input.Expressions, characterExpressionOptions, 4),
		ImageURL:    s.createArtwork("角色 "+input.Name+" "+input.Appearance, style, "1:1"),
		Status:      "ready",
		CreatedAt:   now,
	}
	book.Characters = append(book.Characters, character)
	book.UpdatedAt = now
	work.UpdatedAt = now
	s.characters[character.ID] = &content.LibraryCharacter{
		ID:          character.ID,
		OwnerID:     userID,
		Name:        character.Name,
		Category:    character.Category,
		Role:        character.Role,
		Age:         character.Age,
		Gender:      character.Gender,
		Appearance:  character.Appearance,
		Style:       character.Style,
		Prompt:      character.Prompt,
		ImageURL:    character.ImageURL,
		RefImageURL: character.RefImageURL,
		Actions:     append([]string(nil), character.Actions...),
		Expressions: append([]string(nil), character.Expressions...),
		CreatedAt:   now,
	}
	result := copyValue(character)
	return &result, nil
}

func (s *Service) DeleteCharacter(userID, workID, characterID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return appErr
	}
	book := s.books[workID]
	if book == nil {
		return apperr.NotFound("绘本设定不存在")
	}
	for i, character := range book.Characters {
		if character.ID == characterID {
			book.Characters = append(book.Characters[:i], book.Characters[i+1:]...)
			book.UpdatedAt = time.Now().UTC()
			work.UpdatedAt = book.UpdatedAt
			return nil
		}
	}
	return apperr.NotFound("角色不存在")
}

func (s *Service) CharacterLibrary(userID string) []content.LibraryCharacter {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]content.LibraryCharacter, 0)
	for _, character := range s.characters {
		if character.OwnerID == userID {
			item := copyValue(*character)
			if item.Version < 1 {
				item.Version = 1
			}
			if item.UpdatedAt.IsZero() {
				item.UpdatedAt = item.CreatedAt
			}
			result = append(result, item)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) CreateLibraryCharacter(ownerID string, input content.LibraryCharacterInput) (*content.LibraryCharacter, error) {
	if strings.TrimSpace(input.Name) == "" {
		return nil, apperr.BadRequest("角色名称不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentUserLocked(ownerID); appErr != nil {
		return nil, appErr
	}
	now := time.Now().UTC()
	style := firstNonEmpty(input.Style, "柔光水彩")
	character := &content.LibraryCharacter{
		ID:          idgen.New("chr"),
		OwnerID:     ownerID,
		Name:        strings.TrimSpace(input.Name),
		Category:    firstNonEmpty(input.Category, "原创角色"),
		Role:        strings.TrimSpace(input.Role),
		Age:         strings.TrimSpace(input.Age),
		Gender:      strings.TrimSpace(input.Gender),
		Appearance:  strings.TrimSpace(input.Appearance),
		Style:       style,
		Prompt:      strings.TrimSpace(input.Prompt),
		RefImageURL: strings.TrimSpace(input.RefImageURL),
		Actions:     normalizeMotionSelections(input.Actions, characterActionOptions, 4),
		Expressions: normalizeMotionSelections(input.Expressions, characterExpressionOptions, 4),
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	character.ImageURL = s.createArtwork(character.Name+" "+character.Appearance, style, "1:1")
	s.characters[character.ID] = character
	s.recordCharacterVersionLocked(character, "初始版本")
	result := copyValue(*character)
	return &result, nil
}

func (s *Service) UpdateLibraryCharacter(ownerID, characterID string, input content.LibraryCharacterInput) (*content.LibraryCharacter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	character := s.characters[characterID]
	if character == nil || character.OwnerID != ownerID {
		return nil, apperr.NotFound("角色不存在")
	}
	if strings.TrimSpace(input.Name) != "" {
		character.Name = strings.TrimSpace(input.Name)
	}
	if input.Category != "" {
		character.Category = input.Category
	}
	character.Role = strings.TrimSpace(input.Role)
	character.Age = strings.TrimSpace(input.Age)
	character.Gender = strings.TrimSpace(input.Gender)
	character.Appearance = strings.TrimSpace(input.Appearance)
	if input.Style != "" {
		character.Style = input.Style
	}
	character.Prompt = strings.TrimSpace(input.Prompt)
	character.RefImageURL = strings.TrimSpace(input.RefImageURL)
	character.Actions = normalizeMotionSelections(input.Actions, characterActionOptions, 4)
	character.Expressions = normalizeMotionSelections(input.Expressions, characterExpressionOptions, 4)
	if character.Version < 1 {
		character.Version = 1
	}
	character.Version++
	character.UpdatedAt = time.Now().UTC()
	s.recordCharacterVersionLocked(character, fmt.Sprintf("编辑版本 %d", character.Version))
	result := copyValue(*character)
	return &result, nil
}

func (s *Service) DeleteLibraryCharacter(ownerID, characterID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	character := s.characters[characterID]
	if character == nil || character.OwnerID != ownerID {
		return apperr.NotFound("角色不存在")
	}
	if character.UseCount > 0 {
		return apperr.Conflict("角色正在被作品引用，暂时不能删除")
	}
	delete(s.characters, characterID)
	delete(s.characterVersions, characterID)
	return nil
}

func (s *Service) recordCharacterVersionLocked(character *content.LibraryCharacter, label string) *content.CharacterVersion {
	if s.characterVersions == nil {
		s.characterVersions = map[string][]*content.CharacterVersion{}
	}
	if character.Version < 1 {
		character.Version = 1
	}
	if character.UpdatedAt.IsZero() {
		character.UpdatedAt = time.Now().UTC()
	}
	version := &content.CharacterVersion{
		ID:          idgen.New("chv"),
		CharacterID: character.ID,
		Version:     character.Version,
		Label:       label,
		Snapshot:    copyValue(*character),
		CreatedAt:   time.Now().UTC(),
	}
	s.characterVersions[character.ID] = append(s.characterVersions[character.ID], version)
	if len(s.characterVersions[character.ID]) > 20 {
		s.characterVersions[character.ID] = s.characterVersions[character.ID][len(s.characterVersions[character.ID])-20:]
	}
	return version
}

func (s *Service) CharacterVersions(ownerID, characterID string) ([]content.CharacterVersion, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	character := s.characters[characterID]
	if character == nil || character.OwnerID != ownerID {
		return nil, apperr.NotFound("角色不存在")
	}
	versions := s.characterVersions[characterID]
	result := make([]content.CharacterVersion, 0, len(versions))
	for index := len(versions) - 1; index >= 0; index-- {
		result = append(result, copyValue(*versions[index]))
	}
	return result, nil
}

func (s *Service) RestoreCharacterVersion(ownerID, characterID, versionID string) (*content.LibraryCharacter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	character := s.characters[characterID]
	if character == nil || character.OwnerID != ownerID {
		return nil, apperr.NotFound("角色不存在")
	}
	var target *content.CharacterVersion
	for _, version := range s.characterVersions[characterID] {
		if version.ID == versionID {
			target = version
			break
		}
	}
	if target == nil {
		return nil, apperr.NotFound("角色版本不存在")
	}
	restored := copyValue(target.Snapshot)
	restored.ID = character.ID
	restored.OwnerID = character.OwnerID
	restored.UseCount = character.UseCount
	restored.CreatedAt = character.CreatedAt
	restored.Version = maxInt(character.Version, target.Version) + 1
	restored.UpdatedAt = time.Now().UTC()
	s.characters[characterID] = &restored
	s.recordCharacterVersionLocked(&restored, fmt.Sprintf("恢复至版本 %d", target.Version))
	result := copyValue(restored)
	return &result, nil
}

func (s *Service) DuplicateLibraryCharacter(ownerID, characterID string) (*content.LibraryCharacter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	character := s.characters[characterID]
	if character == nil || character.OwnerID != ownerID {
		return nil, apperr.NotFound("角色不存在")
	}
	now := time.Now().UTC()
	duplicate := copyValue(*character)
	duplicate.ID = idgen.New("chr")
	duplicate.Name = truncateRunes(character.Name+" 副本", 30)
	duplicate.UseCount = 0
	duplicate.Version = 1
	duplicate.CreatedAt = now
	duplicate.UpdatedAt = now
	duplicate.ImageURL = s.createArtwork(duplicate.Name+" "+duplicate.Appearance, duplicate.Style, "1:1")
	s.characters[duplicate.ID] = &duplicate
	s.recordCharacterVersionLocked(&duplicate, "复制自 "+character.Name)
	result := copyValue(duplicate)
	return &result, nil
}

func (s *Service) CreateSeries(userID string, input CreateSeriesInput) (*content.Series, error) {
	if strings.TrimSpace(input.Title) == "" {
		return nil, apperr.BadRequest("系列名称不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	series := &content.Series{
		ID:          idgen.New("ser"),
		OwnerID:     userID,
		Title:       strings.TrimSpace(input.Title),
		Description: strings.TrimSpace(input.Description),
		Tags:        sanitizeTags(input.Tags),
		Status:      "draft",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	series.CoverURL = s.createArtwork(series.Title+" 绘本系列", "系列封面", "16:9")
	s.series[series.ID] = series
	result := copyValue(*series)
	return &result, nil
}

func (s *Service) SeriesList(userID string) []content.Series {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]content.Series, 0)
	for _, series := range s.series {
		if series.OwnerID == userID {
			result = append(result, copyValue(*series))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

type SeriesPatch struct {
	Title       *string   `json:"title"`
	Description *string   `json:"description"`
	Tags        *[]string `json:"tags"`
	CoverURL    *string   `json:"coverUrl"`
	Status      *string   `json:"status"`
}

// PatchSeries lets the creator rename or publish a series. Publishing requires
// at least one non-deleted work so an empty series never appears publicly.
func (s *Service) PatchSeries(userID, seriesID string, input SeriesPatch) (*content.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	series := s.series[seriesID]
	if series == nil {
		return nil, apperr.NotFound("系列不存在")
	}
	if series.OwnerID != userID {
		return nil, apperr.Forbidden("无权修改该系列")
	}
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" || len([]rune(title)) > 40 {
			return nil, apperr.BadRequest("系列名称需为 1-40 个字符")
		}
		series.Title = title
	}
	if input.Description != nil {
		series.Description = truncateRunes(strings.TrimSpace(*input.Description), 300)
	}
	if input.Tags != nil {
		series.Tags = sanitizeTags(*input.Tags)
	}
	if input.CoverURL != nil {
		series.CoverURL = strings.TrimSpace(*input.CoverURL)
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != "draft" && status != "published" {
			return nil, apperr.BadRequest("系列状态需为 draft 或 published")
		}
		if status == "published" {
			count := 0
			for _, work := range s.works {
				if work.SeriesID == seriesID && work.DeletedAt == nil {
					count++
				}
			}
			if count == 0 {
				return nil, apperr.BadRequest("系列至少需要一本作品才能发布")
			}
		}
		series.Status = status
	}
	series.UpdatedAt = time.Now().UTC()
	result := copyValue(*series)
	return &result, nil
}

// ReorderSeries persists the creator's chosen work order for the public series
// page. Unknown or foreign work IDs are rejected rather than silently ignored.
func (s *Service) ReorderSeries(userID, seriesID string, workIDs []string) (*content.Series, error) {
	if len(workIDs) == 0 {
		return nil, apperr.BadRequest("请提供系列内作品顺序")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	series := s.series[seriesID]
	if series == nil {
		return nil, apperr.NotFound("系列不存在")
	}
	if series.OwnerID != userID {
		return nil, apperr.Forbidden("无权修改该系列")
	}
	order := make([]string, 0, len(workIDs))
	seen := map[string]bool{}
	for _, workID := range workIDs {
		work := s.works[workID]
		if work == nil || work.DeletedAt != nil || work.SeriesID != seriesID || work.OwnerID != userID {
			return nil, apperr.BadRequest("系列内作品顺序包含无效作品")
		}
		if seen[workID] {
			continue
		}
		seen[workID] = true
		order = append(order, workID)
	}
	for _, work := range s.works {
		if work.SeriesID == seriesID && work.OwnerID == userID && work.DeletedAt == nil && !seen[work.ID] {
			order = append(order, work.ID)
		}
	}
	series.WorkOrder = order
	series.UpdatedAt = time.Now().UTC()
	result := copyValue(*series)
	return &result, nil
}

func (s *Service) refreshSeriesCountLocked(seriesID string) {
	series := s.series[seriesID]
	if series == nil {
		return
	}
	count := 0
	for _, work := range s.works {
		if work.SeriesID == seriesID && work.DeletedAt == nil {
			count++
		}
	}
	series.WorkCount = count
	series.UpdatedAt = time.Now().UTC()
}

func (s *Service) newDocumentLocked(work *content.Work, user *identity.User, book *content.Book) *editor.Document {
	now := time.Now().UTC()
	pageID := idgen.New("pg")
	coverPage := editor.Page{
		ID:              pageID,
		Index:           0,
		Kind:            "cover",
		Ratio:           work.Ratio,
		Background:      work.CoverURL,
		BackgroundColor: "#F3EBDD",
		Narration:       "",
		Objects:         []editor.CanvasObject{},
	}
	return &editor.Document{
		SchemaVersion: editor.DocumentSchemaVersion,
		WorkID:        work.ID,
		Revision:      1,
		Meta: editor.Meta{
			Title:    work.Title,
			Author:   user.Nickname,
			Style:    work.Style,
			Ratio:    work.Ratio,
			Language: book.Language,
		},
		Pages:     []editor.Page{coverPage},
		UpdatedAt: now,
	}
}

func (s *Service) addRevisionLocked(document *editor.Document, label string, automatic bool) *editor.Revision {
	revision := &editor.Revision{
		ID:        idgen.New("rev"),
		WorkID:    document.WorkID,
		Revision:  document.Revision,
		Label:     label,
		Automatic: automatic,
		Document:  copyValue(*document),
		CreatedAt: time.Now().UTC(),
	}
	s.revisions[document.WorkID] = append(s.revisions[document.WorkID], revision)
	if len(s.revisions[document.WorkID]) > 40 {
		s.revisions[document.WorkID] = s.revisions[document.WorkID][len(s.revisions[document.WorkID])-40:]
	}
	return revision
}

func defaultWorkTitle(workType string) string {
	switch workType {
	case content.WorkTypeVideo:
		return "未命名视频"
	case content.WorkTypeImage:
		return "未命名图片"
	case content.WorkTypeCard:
		return "未命名卡组"
	case content.WorkTypeAudio:
		return "未命名音频"
	default:
		return "未命名绘本"
	}
}

func normalizeRatio(ratio string) string {
	switch ratio {
	case content.RatioSquare, content.RatioLandscape, content.RatioPortrait, content.RatioClassic, content.RatioTall:
		return ratio
	default:
		return content.RatioClassic
	}
}

func sanitizeTags(tags []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[strings.ToLower(tag)] || len(result) >= 8 {
			continue
		}
		seen[strings.ToLower(tag)] = true
		result = append(result, tag)
	}
	return result
}

func (s *Service) workTitle(workID string) string {
	if work := s.works[workID]; work != nil {
		return work.Title
	}
	return ""
}

func (s *Service) nextPageIndex(pages []editor.Page) int {
	max := -1
	for _, page := range pages {
		if page.Index > max {
			max = page.Index
		}
	}
	return max + 1
}

func (s *Service) describePage(page editor.Page, index int) string {
	if strings.TrimSpace(page.Narration) != "" {
		return page.Narration
	}
	return fmt.Sprintf("第 %d 页", index+1)
}
