package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type CreateVersionInput struct {
	Label string `json:"label"`
}

// AIGCPublicationLabel is attached to every publication snapshot so readers and
// exports can show the AIGC mark required for generated content.
const AIGCPublicationLabel = "本作品含 AI 生成内容（AIGC）"

type AddPageInput struct {
	Kind   string `json:"kind"`
	After  string `json:"afterId"`
	Ratio  string `json:"ratio"`
	CopyID string `json:"copyId"`
}

type PublishResult struct {
	Publication editor.Publication `json:"publication"`
	Review      admin.ReviewItem   `json:"review"`
	Message     string             `json:"message"`
}

func (s *Service) GetDocument(userID, workID string) (*editor.Document, error) {
	if s.documentStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.documentStore.LoadDocument(ctx, userID, workID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	document := s.documents[workID]
	if document == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	result := copyValue(*document)
	return &result, nil
}

func (s *Service) SaveDocument(userID, workID string, input editor.Document) (*editor.SaveResult, error) {
	if _, direct := s.documentStore.(editor.DocumentCommandRepository); direct {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.SaveDocumentContext(ctx, identity.Actor{UserID: userID}, workID, input)
	}
	if s.documentStore != nil {
		return s.saveCommittedDocument(userID, workID, input)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	current := s.documents[workID]
	if current == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	now := time.Now().UTC()
	document, err := editor.PrepareSave(*current, input, editor.SavePolicy{
		PageLimit: s.pageLimitLocked(userID), FallbackTitle: work.Title, Now: now, NewID: idgen.New,
	})
	if err != nil {
		var conflict *editor.RevisionConflictError
		if errors.As(err, &conflict) {
			return nil, apperr.Conflict(conflict.Error())
		}
		var validation *editor.ValidationError
		if errors.As(err, &validation) {
			return nil, apperr.BadRequest(validation.Error())
		}
		return nil, apperr.Internal("文档无法保存")
	}
	s.documents[workID] = &document
	work.Title = document.Meta.Title
	work.PageCount = len(document.Pages)
	work.UpdatedAt = now
	work.Ratio = document.Meta.Ratio
	s.addRevisionLocked(&document, "自动保存", true)
	return &editor.SaveResult{Revision: document.Revision, UpdatedAt: now}, nil
}

func (s *Service) ListVersions(userID, workID string) ([]editor.RevisionSummary, error) {
	if s.documentStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		revisions, err := s.documentStore.LoadRevisions(ctx, userID, workID)
		if err != nil {
			return nil, err
		}
		result := []editor.RevisionSummary{}
		for _, revision := range revisions {
			result = append(result, editor.RevisionSummary{ID: revision.ID, Revision: revision.Revision, Label: revision.Label, Automatic: revision.Automatic, CreatedAt: revision.CreatedAt})
			if len(result) >= 40 {
				break
			}
		}
		return result, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	revisions := s.revisions[workID]
	result := make([]editor.RevisionSummary, 0, len(revisions))
	for i := len(revisions) - 1; i >= 0 && len(result) < 40; i-- {
		revision := revisions[i]
		result = append(result, editor.RevisionSummary{
			ID:        revision.ID,
			Revision:  revision.Revision,
			Label:     revision.Label,
			Automatic: revision.Automatic,
			CreatedAt: revision.CreatedAt,
		})
	}
	return result, nil
}

func (s *Service) CreateVersion(userID, workID string, input CreateVersionInput) (*editor.Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	document := s.documents[workID]
	if document == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	label := strings.TrimSpace(input.Label)
	if label == "" {
		label = fmt.Sprintf("手动保存 · 版本 %d", document.Revision)
	}
	revision := s.addRevisionLocked(document, label, false)
	result := copyValue(*revision)
	return &result, nil
}

func (s *Service) GetVersion(userID, workID, revisionID string) (*editor.Revision, error) {
	if s.documentStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		revisions, err := s.documentStore.LoadRevisions(ctx, userID, workID)
		if err != nil {
			return nil, err
		}
		for _, revision := range revisions {
			if revision.ID == revisionID {
				result := revision
				return &result, nil
			}
		}
		return nil, apperr.NotFound("版本不存在")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	for _, revision := range s.revisions[workID] {
		if revision.ID == revisionID {
			result := copyValue(*revision)
			return &result, nil
		}
	}
	return nil, apperr.NotFound("版本不存在")
}

// DiffVersion compares a saved revision with the live document. Page-level
// summaries keep the response bounded even for large books, while object counts
// still tell the author whether a page was added, removed or rewritten.
func (s *Service) DiffVersion(userID, workID, revisionID string) (*editor.VersionDiff, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	var target *editor.Revision
	for _, revision := range s.revisions[workID] {
		if revision.ID == revisionID {
			target = revision
			break
		}
	}
	if target == nil {
		return nil, apperr.NotFound("版本不存在")
	}
	current := s.documents[workID]
	if current == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	diff := &editor.VersionDiff{
		BaseRevision: target.Revision, TargetRevision: current.Revision,
		BaseLabel: target.Label, TargetLabel: fmt.Sprintf("当前草稿 · 版本 %d", current.Revision),
		MetaChanges: make([]editor.VersionFieldChange, 0),
		PagesAdded:  make([]editor.VersionPageChange, 0), PagesRemoved: make([]editor.VersionPageChange, 0),
		PagesModified: make([]editor.VersionPageChange, 0),
	}
	diff.MetaChanges = appendFieldChange(diff.MetaChanges, "标题", target.Document.Meta.Title, current.Meta.Title)
	diff.MetaChanges = appendFieldChange(diff.MetaChanges, "作者", target.Document.Meta.Author, current.Meta.Author)
	diff.MetaChanges = appendFieldChange(diff.MetaChanges, "机构", target.Document.Meta.Institution, current.Meta.Institution)
	diff.MetaChanges = appendFieldChange(diff.MetaChanges, "风格", target.Document.Meta.Style, current.Meta.Style)
	diff.MetaChanges = appendFieldChange(diff.MetaChanges, "比例", target.Document.Meta.Ratio, current.Meta.Ratio)
	diff.MetaChanges = appendFieldChange(diff.MetaChanges, "语言", target.Document.Meta.Language, current.Meta.Language)
	diff.MetaChanges = appendFieldChange(diff.MetaChanges, "题献", target.Document.Meta.Dedication, current.Meta.Dedication)
	basePages := make(map[string]editor.Page, len(target.Document.Pages))
	for _, page := range target.Document.Pages {
		basePages[page.ID] = page
	}
	currentPages := make(map[string]editor.Page, len(current.Pages))
	for _, page := range current.Pages {
		currentPages[page.ID] = page
	}
	for index, page := range target.Document.Pages {
		if _, exists := currentPages[page.ID]; !exists {
			diff.PagesRemoved = append(diff.PagesRemoved, pageChangeSummary(page, index, nil))
		}
	}
	for index, page := range current.Pages {
		base, exists := basePages[page.ID]
		if !exists {
			diff.PagesAdded = append(diff.PagesAdded, pageChangeSummary(page, index, nil))
			continue
		}
		changes, added, removed, changed := comparePages(base, page)
		if len(changes) > 0 {
			diff.PagesModified = append(diff.PagesModified, editor.VersionPageChange{
				PageID: page.ID, Index: index, Kind: page.Kind, Changes: changes,
				ObjectsAdded: added, ObjectsRemoved: removed, ObjectsChanged: changed,
			})
		}
	}
	if len(diff.PagesAdded)+len(diff.PagesRemoved)+len(diff.PagesModified) > 60 {
		diff.Truncated = true
		diff.PagesAdded = truncatePageChanges(diff.PagesAdded, 60)
		diff.PagesRemoved = truncatePageChanges(diff.PagesRemoved, 60)
		diff.PagesModified = truncatePageChanges(diff.PagesModified, 60)
	}
	return diff, nil
}

func appendFieldChange(changes []editor.VersionFieldChange, field, before, after string) []editor.VersionFieldChange {
	if before == after {
		return changes
	}
	return append(changes, editor.VersionFieldChange{
		Field: field, Before: truncateRunes(before, 120), After: truncateRunes(after, 120),
	})
}

func comparePages(before, after editor.Page) ([]string, int, int, int) {
	changes := make([]string, 0)
	changes = appendPageChange(changes, "旁白", before.Narration, after.Narration)
	changes = appendPageChange(changes, "页面类型", before.Kind, after.Kind)
	changes = appendPageChange(changes, "比例", before.Ratio, after.Ratio)
	changes = appendPageChange(changes, "背景", before.Background, after.Background)
	changes = appendPageChange(changes, "背景色", before.BackgroundColor, after.BackgroundColor)
	changes = appendPageChange(changes, "配音", before.AudioURL, after.AudioURL)
	changes = appendPageChange(changes, "背景音乐", before.MusicID, after.MusicID)
	beforeObjects := make(map[string]editor.CanvasObject, len(before.Objects))
	for _, object := range before.Objects {
		beforeObjects[object.ID] = object
	}
	afterObjects := make(map[string]editor.CanvasObject, len(after.Objects))
	for _, object := range after.Objects {
		afterObjects[object.ID] = object
	}
	added, removed, changed := 0, 0, 0
	for id := range afterObjects {
		if _, exists := beforeObjects[id]; !exists {
			added++
		}
	}
	for id, object := range beforeObjects {
		current, exists := afterObjects[id]
		if !exists {
			removed++
			continue
		}
		if !reflect.DeepEqual(object, current) {
			changed++
		}
	}
	if added > 0 {
		changes = append(changes, fmt.Sprintf("新增 %d 个对象", added))
	}
	if removed > 0 {
		changes = append(changes, fmt.Sprintf("删除 %d 个对象", removed))
	}
	if changed > 0 {
		changes = append(changes, fmt.Sprintf("修改 %d 个对象", changed))
	}
	return changes, added, removed, changed
}

func appendPageChange(changes []string, field, before, after string) []string {
	if before == after {
		return changes
	}
	return append(changes, field+"已修改")
}

func pageChangeSummary(page editor.Page, index int, changes []string) editor.VersionPageChange {
	if changes == nil {
		changes = []string{}
	}
	return editor.VersionPageChange{PageID: page.ID, Index: index, Kind: page.Kind, Changes: changes}
}

func truncatePageChanges(items []editor.VersionPageChange, limit int) []editor.VersionPageChange {
	if len(items) <= limit {
		return items
	}
	return items[:limit]
}

func (s *Service) RestoreVersion(userID, workID, revisionID string) (*editor.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	current := s.documents[workID]
	if current == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	var target *editor.Revision
	for _, revision := range s.revisions[workID] {
		if revision.ID == revisionID {
			target = revision
			break
		}
	}
	if target == nil {
		return nil, apperr.NotFound("版本不存在")
	}
	restored := copyValue(target.Document)
	restored.WorkID = workID
	restored.Revision = current.Revision + 1
	restored.UpdatedAt = time.Now().UTC()
	s.documents[workID] = &restored
	work.Title = restored.Meta.Title
	work.PageCount = len(restored.Pages)
	work.UpdatedAt = restored.UpdatedAt
	work.Ratio = normalizeRatio(restored.Meta.Ratio)
	s.addRevisionLocked(&restored, fmt.Sprintf("恢复到版本 %d", target.Revision), false)
	result := copyValue(restored)
	return &result, nil
}

func (s *Service) AddPage(userID, workID string, input AddPageInput) (*editor.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	document := s.documents[workID]
	if document == nil {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	if len(document.Pages) >= 200 {
		return nil, apperr.BadRequest("单个星页最多支持 200 页")
	}
	if limit := s.pageLimitLocked(userID); len(document.Pages) >= limit {
		return nil, apperr.BadRequest(fmt.Sprintf("当前会员权益最多支持 %d 页，升级后可继续增加页面", limit))
	}
	now := time.Now().UTC()
	var page editor.Page
	if input.CopyID != "" {
		for _, existing := range document.Pages {
			if existing.ID == input.CopyID {
				page = copyValue(existing)
				page.ID = idgen.New("pg")
				for i := range page.Objects {
					page.Objects[i].ID = idgen.New("obj")
				}
				break
			}
		}
	}
	if page.ID == "" {
		page = editor.Page{
			ID:              idgen.New("pg"),
			Kind:            firstNonEmpty(input.Kind, "page"),
			Ratio:           normalizeRatio(firstNonEmpty(input.Ratio, work.Ratio)),
			BackgroundColor: "#FFF8EE",
			Objects:         []editor.CanvasObject{},
		}
	}
	insertAt := len(document.Pages)
	if input.After != "" {
		for i, existing := range document.Pages {
			if existing.ID == input.After {
				insertAt = i + 1
				break
			}
		}
	}
	document.Pages = append(document.Pages, editor.Page{})
	copy(document.Pages[insertAt+1:], document.Pages[insertAt:])
	document.Pages[insertAt] = page
	for i := range document.Pages {
		document.Pages[i].Index = i
	}
	document.Revision++
	document.UpdatedAt = now
	work.PageCount = len(document.Pages)
	work.UpdatedAt = now
	s.addRevisionLocked(document, "新增页面", true)
	result := copyValue(page)
	return &result, nil
}

func (s *Service) DeletePage(userID, workID, pageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return appErr
	}
	document := s.documents[workID]
	if document == nil {
		return apperr.NotFound("编辑器文档不存在")
	}
	if len(document.Pages) <= 1 {
		return apperr.BadRequest("星页至少保留一页")
	}
	index := -1
	for i, page := range document.Pages {
		if page.ID == pageID {
			index = i
			break
		}
	}
	if index < 0 {
		return apperr.NotFound("页面不存在")
	}
	document.Pages = append(document.Pages[:index], document.Pages[index+1:]...)
	for i := range document.Pages {
		document.Pages[i].Index = i
	}
	now := time.Now().UTC()
	document.Revision++
	document.UpdatedAt = now
	work.PageCount = len(document.Pages)
	work.UpdatedAt = now
	s.addRevisionLocked(document, "删除页面", true)
	return nil
}

func (s *Service) PublishWork(userID, workID string) (*PublishResult, error) {
	var moderationText string
	s.mu.RLock()
	if work := s.works[workID]; work != nil && work.OwnerID == userID {
		moderationText = work.Title + " " + work.Subtitle + " " + strings.Join(work.Tags, " ")
		if book := s.books[workID]; book != nil {
			moderationText += " " + book.Story + " " + book.Synopsis + " " + book.Moral
		}
		if document := s.documents[workID]; document != nil {
			moderationText += " " + pageText(document.Pages)
		}
	}
	s.mu.RUnlock()
	externalRisk, externalReason := "", ""
	if strings.TrimSpace(moderationText) != "" {
		var moderationErr error
		externalRisk, externalReason, moderationErr = s.moderateExternal("text", moderationText, "", "", nil)
		if moderationErr != nil {
			s.logger.Warn("external publication moderation unavailable", "error", moderationErr, "work_id", workID)
		}
	}
	if externalRisk == "blocked" {
		return nil, apperr.Forbidden("内容安全审核未通过：" + firstNonEmpty(externalReason, "请修改作品后再发布"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	if work.Type != content.WorkTypeBook && work.Type != content.WorkTypeVideo && work.Type != content.WorkTypeCard {
		return nil, apperr.BadRequest("当前作品类型暂不支持发布")
	}
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	if err := s.requireGuardianScopeLocked(user, "publish", "公开作品发布"); err != nil {
		return nil, err
	}
	if protectedMinor(user) && !s.minorPolicyLocked(user).AllowSelfPublish {
		return nil, apperr.Forbidden("学校当前未成年人策略不允许学生自行公开发布作品")
	}
	if protectedMinor(user) && moderationRiskRank(externalRisk) >= moderationRiskRank("high") {
		return nil, apperr.Forbidden("儿童安全审核未通过：" + firstNonEmpty(externalReason, "供应商检测到高风险内容"))
	}
	now := time.Now().UTC()
	var (
		document        *editor.Document
		title           string
		summary         string
		ratio           string
		duration        float64
		publicationKind string
	)
	if work.Type == content.WorkTypeVideo {
		project := s.videos[workID]
		if project == nil || len(project.Shots) == 0 {
			return nil, apperr.BadRequest("请先生成至少一个视频镜头再发布")
		}
		if err := videoAgreementError(project); err != nil {
			return nil, err
		}
		pages := videoPublicationPages(project)
		document = &editor.Document{
			SchemaVersion: editor.DocumentSchemaVersion,
			WorkID:        workID,
			Revision:      1,
			Meta: editor.Meta{
				Title:    work.Title,
				Author:   user.Nickname,
				Style:    work.Style,
				Ratio:    project.Ratio,
				Language: work.Language,
			},
			Pages:     pages,
			UpdatedAt: now,
		}
		title = firstNonEmpty(project.CoverTitle, work.Title)
		summary = firstNonEmpty(project.Summary, truncateRunes(project.Script, 160), "一段等待被播放的原创视频。")
		ratio = project.Ratio
		duration = project.Duration
		publicationKind = "video"
	} else if work.Type == content.WorkTypeCard {
		project := s.cardProjectLocked(workID)
		if project == nil || len(project.Cards) == 0 {
			return nil, apperr.BadRequest("请先完成至少一张卡牌再发布")
		}
		pages := cardPublicationPages(project)
		document = &editor.Document{
			SchemaVersion: editor.DocumentSchemaVersion,
			WorkID:        workID,
			Revision:      1,
			Meta: editor.Meta{
				Title:    work.Title,
				Author:   user.Nickname,
				Style:    work.Style,
				Ratio:    content.RatioSquare,
				Language: work.Language,
			},
			Pages:     pages,
			UpdatedAt: now,
		}
		title = work.Title
		summary = firstNonEmpty(project.Set.Description, "一套等待被看见的原创卡牌。")
		ratio = content.RatioSquare
		publicationKind = "card"
	} else {
		document = s.documents[workID]
		if document == nil || len(document.Pages) == 0 {
			return nil, apperr.BadRequest("请先完成至少一页内容再发布")
		}
		title = document.Meta.Title
		summary = buildSummary(s.books[workID], document)
		ratio = normalizeRatio(document.Meta.Ratio)
		publicationKind = "book"
	}
	if err := s.ensurePublicationAssetsApprovedLocked(work, document.Pages); err != nil {
		return nil, err
	}
	revision := s.addRevisionLocked(document, "发布快照", false)
	publication := &editor.Publication{
		ID:         idgen.New("pub"),
		WorkID:     workID,
		Kind:       publicationKind,
		RevisionID: revision.ID,
		Revision:   document.Revision,
		Title:      title,
		Summary:    summary,
		AuthorID:   user.ID,
		AuthorName: user.Nickname,
		CoverURL:   work.CoverURL,
		Ratio:      ratio,
		Tags:       append([]string(nil), work.Tags...),
		SeriesID:   work.SeriesID,
		Style:      work.Style,
		AgeRange:   work.AgeRange,
		Duration:   duration,
		Pages:      copyValue(document.Pages),
		Status:     content.StatusPending,
		AIGCLabel:  AIGCPublicationLabel,
		CreatedAt:  now,
	}
	for _, existing := range s.publications {
		if existing.WorkID == workID && existing.Status == content.StatusPending {
			existing.Status = "superseded"
		}
	}
	s.retireReviewsLocked(workID, "superseded", "作者已提交新的发布快照", now)
	s.publications[publication.ID] = publication
	work.Status = content.StatusPending
	work.UpdatedAt = now
	risk, _ := assessRiskForUser(user, publication.Title+" "+publication.Summary+" "+pageText(publication.Pages))
	if moderationRiskRank(externalRisk) > moderationRiskRank(risk) {
		risk = externalRisk
	}
	review := &admin.ReviewItem{
		ID:            idgen.New("revw"),
		PublicationID: publication.ID,
		WorkID:        workID,
		Title:         publication.Title,
		CoverURL:      publication.CoverURL,
		AuthorName:    user.Nickname,
		Status:        "pending",
		Risk:          risk,
		SubmittedAt:   now,
	}
	s.reviews[review.ID] = review
	s.addNotificationLocked(userID, "review", "作品已提交审核", "审核通过后即可在广场展示。", "/works")
	result := PublishResult{
		Publication: copyValue(*publication),
		Review:      copyValue(*review),
		Message:     "作品已提交审核，审核通过后将自动发布",
	}
	s.recordUserEventLocked(userID, "publish", work.Type)
	s.markDirtyLocked()
	return &result, nil
}

func (s *Service) ensurePublicationAssetsApprovedLocked(work *content.Work, pages []editor.Page) error {
	urls := map[string]bool{}
	if strings.TrimSpace(work.CoverURL) != "" {
		urls[work.CoverURL] = true
	}
	for _, page := range pages {
		if page.Background != "" {
			urls[page.Background] = true
		}
		if page.AudioURL != "" {
			urls[page.AudioURL] = true
		}
		for _, object := range page.Objects {
			if source, ok := object.Props["src"].(string); ok && strings.TrimSpace(source) != "" {
				urls[source] = true
			}
		}
	}
	for _, asset := range s.assets {
		referenced := false
		for value := range urls {
			if media.ReferencesAsset(value, *asset) {
				referenced = true
				break
			}
		}
		if !referenced {
			continue
		}
		if work.OwnerID != "" && asset.OwnerID != work.OwnerID && !s.mediaPubliclyReferencedLocked(*asset, work.ID) {
			return apperr.Forbidden("作品包含无权公开的私有素材，请重新选择素材")
		}
		switch asset.Status {
		case "pending":
			return apperr.Conflict("素材《" + asset.Name + "》仍在内容审核中，审核通过后才能公开发布")
		case "rejected":
			return apperr.Conflict("素材《" + asset.Name + "》审核未通过，请替换后再发布")
		case "deleted":
			return apperr.Conflict("素材《" + asset.Name + "》已删除，请替换后再发布")
		}
	}
	return nil
}

func (s *Service) UnpublishWork(userID, workID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return appErr
	}
	for _, publication := range s.publications {
		if publication.WorkID == workID && (publication.Status == content.StatusPublished || publication.Status == content.StatusPending) {
			publication.Status = "unpublished"
		}
	}
	work.Status = content.StatusDraft
	work.PublishedAt = nil
	work.UpdatedAt = time.Now().UTC()
	s.retireReviewsLocked(workID, "canceled", "作者已撤回发布", work.UpdatedAt)
	s.markDirtyLocked()
	return nil
}

func buildSummary(book *content.Book, document *editor.Document) string {
	if book != nil && strings.TrimSpace(book.Synopsis) != "" {
		return truncateRunes(book.Synopsis, 160)
	}
	for _, page := range document.Pages {
		if strings.TrimSpace(page.Narration) != "" {
			return truncateRunes(page.Narration, 160)
		}
	}
	return "一个等待被翻开的原创故事。"
}

func pageText(pages []editor.Page) string {
	var builder strings.Builder
	for _, page := range pages {
		builder.WriteString(page.Narration)
		builder.WriteByte(' ')
		for _, object := range page.Objects {
			if object.Type == "text" {
				if text, ok := object.Props["text"].(string); ok {
					builder.WriteString(text)
					builder.WriteByte(' ')
				}
			}
		}
	}
	return builder.String()
}

func assessRisk(text string) string {
	lower := strings.ToLower(text)
	highRisk := []string{"自杀", "恐怖主义", "色情", "毒品教程", "儿童色情"}
	for _, keyword := range highRisk {
		if strings.Contains(lower, keyword) {
			return "high"
		}
	}
	mediumRisk := []string{"暴力", "血腥", "仇恨", "诈骗"}
	for _, keyword := range mediumRisk {
		if strings.Contains(lower, keyword) {
			return "medium"
		}
	}
	return "low"
}

func truncateRunes(value string, max int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max]) + "…"
}
