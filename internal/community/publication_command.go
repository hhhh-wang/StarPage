package community

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

const AIGCPublicationLabel = "本作品含 AI 生成内容（AIGC）"

type PublicationOptions struct {
	RequestKey        string     `json:"requestKey,omitempty"`
	ExpectedRevision  *int64     `json:"expectedRevision,omitempty"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

type ReviewInput struct {
	Note          string `json:"note,omitempty"`
	Reason        string `json:"reason,omitempty"`
	RequestKey    string `json:"requestKey,omitempty"`
	PublicationID string `json:"publicationId,omitempty"`
}

type PublishResult struct {
	Publication editor.Publication `json:"publication"`
	Review      admin.ReviewItem   `json:"review"`
	Message     string             `json:"message"`
	TaskID      string             `json:"taskId,omitempty"`
}

type PublicationCommandResult struct {
	RequestKey  string              `json:"requestKey"`
	WorkID      string              `json:"workId"`
	Operation   string              `json:"operation"`
	Status      string              `json:"status"`
	UpdatedAt   time.Time           `json:"updatedAt"`
	Publication *editor.Publication `json:"publication,omitempty"`
	Review      *admin.ReviewItem   `json:"review,omitempty"`
	Message     string              `json:"message,omitempty"`
	TaskID      string              `json:"taskId,omitempty"`
}

type StoredPublicationCommand struct {
	PublicationCommandResult
	PrincipalKind string `json:"principalKind"`
	ActorID       string `json:"actorId"`
	Digest        string `json:"digest"`
}

type PublicationCommands interface {
	PublishWorkCommand(context.Context, identity.Actor, string, PublicationOptions, bool) (*PublicationCommandResult, error)
	UnpublishWorkCommand(context.Context, identity.Actor, string, PublicationOptions) (*PublicationCommandResult, error)
	ReviewPublicationCommand(context.Context, identity.Actor, string, bool, ReviewInput) (*PublicationCommandResult, error)
	LoadPublicationCommand(context.Context, identity.Actor, string, string) (*PublicationCommandResult, error)
}

type PublicationModerationPlan struct {
	Job           ai.Job
	ReviewID      string
	PublicationID string
	Text          string
	ExecutionKey  string
	Attempt       int
}

type PublicationModerationRepository interface {
	StartPublicationModeration(context.Context, string) (*PublicationModerationPlan, error)
	FinishPublicationModeration(context.Context, PublicationModerationPlan, *ai.ModerationResult, string, bool) (*ai.Job, error)
}

type PreparedPublication struct {
	Publication editor.Publication
	Revision    editor.Revision
	Review      admin.ReviewItem
	Text        string
}

func NormalizePublicationOptions(input PublicationOptions) (PublicationOptions, error) {
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: input.RequestKey, ExpectedRevision: input.ExpectedRevision})
	if err != nil {
		return input, apperr.BadRequest(err.Error())
	}
	input.RequestKey = options.RequestKey
	if input.ExpectedUpdatedAt != nil && input.ExpectedUpdatedAt.IsZero() {
		return input, apperr.BadRequest("作品修改版本无效")
	}
	return input, nil
}

func CheckPublicationVersion(work content.Work, document *editor.Document, input PublicationOptions) error {
	if input.ExpectedUpdatedAt != nil && !work.UpdatedAt.Equal(*input.ExpectedUpdatedAt) {
		return apperr.Conflict("作品已在其他窗口更新，请查询后再发布")
	}
	if input.ExpectedRevision != nil && (document == nil || document.Revision != *input.ExpectedRevision) {
		return apperr.Conflict("文档已在其他窗口更新，请查询后再发布")
	}
	return nil
}

func PublicationText(publication editor.Publication) string {
	parts := []string{publication.Title, publication.Summary, strings.Join(publication.Tags, " ")}
	for _, page := range publication.Pages {
		parts = append(parts, page.Narration)
		for _, object := range page.Objects {
			if value, ok := object.Props["text"].(string); ok {
				parts = append(parts, value)
			}
		}
	}
	return strings.Join(parts, " ")
}

func RequirePublicationRights(user identity.User, consent *identity.GuardianConsent, policy *identity.MinorPolicy, now time.Time) error {
	if user.Status != identity.StatusActive || user.DeletedAt != nil {
		return apperr.Forbidden("作品作者当前不可用")
	}
	if !user.Minor && !user.KidMode {
		return nil
	}
	if consent == nil || consent.Status != "active" || !consent.ExpiresAt.After(now) {
		return apperr.Forbidden("儿童账号公开发布作品前需要有效监护人授权")
	}
	allowed := false
	for _, scope := range consent.Scopes {
		allowed = allowed || scope == "publish"
	}
	if !allowed {
		return apperr.Forbidden("监护人尚未授权公开作品发布")
	}
	if policy != nil && !policy.AllowSelfPublish {
		return apperr.Forbidden("学校当前未成年人策略不允许学生自行公开发布作品")
	}
	return nil
}

func PreparePublication(work content.Work, user identity.User, document editor.Document, title, summary, kind string, duration float64, text string, machineRequired bool, now time.Time, newID func(string) string) (*PreparedPublication, error) {
	if work.ID == "" || work.OwnerID != user.ID || work.ID != document.WorkID || len(document.Pages) == 0 || len(document.Pages) > 200 || document.Revision < 1 || document.SchemaVersion != editor.DocumentSchemaVersion {
		return nil, apperr.BadRequest("发布来源文档不完整或不属于当前作者")
	}
	copy, err := editor.CloneDocument(document)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	seen := map[string]bool{}
	for _, page := range copy.Pages {
		if page.ID == "" || seen[page.ID] {
			return nil, apperr.BadRequest("发布页面标识缺失或重复")
		}
		seen[page.ID] = true
	}
	publication := editor.Publication{ID: newID("pub"), WorkID: work.ID, Kind: kind, RevisionID: newID("rev"), Revision: copy.Revision,
		Title: title, Summary: summary, AuthorID: user.ID, AuthorName: user.Nickname, CoverURL: work.CoverURL, Ratio: copy.Meta.Ratio,
		Tags: append([]string{}, work.Tags...), SeriesID: work.SeriesID, Style: work.Style, AgeRange: work.AgeRange, Duration: duration, Pages: copy.Pages, Status: content.StatusPending, AIGCLabel: AIGCPublicationLabel, CreatedAt: now}
	if publication.Ratio == "" {
		publication.Ratio = "4:3"
	}
	text = PublicationText(publication) + " " + text
	risk, reason := PublicationRisk(user, text)
	if (user.Minor || user.KidMode) && ai.ModerationRiskRank(risk) >= ai.ModerationRiskRank("high") {
		return nil, apperr.Forbidden("儿童安全审核未通过：" + reason)
	}
	review := admin.ReviewItem{ID: newID("revw"), PublicationID: publication.ID, WorkID: work.ID, Title: title, CoverURL: work.CoverURL, AuthorName: user.Nickname, Status: "pending", Risk: risk, SubmittedAt: now}
	if machineRequired {
		review.MachineStatus = ai.JobQueued
	}
	return &PreparedPublication{Publication: publication, Revision: editor.Revision{ID: publication.RevisionID, WorkID: work.ID, Revision: copy.Revision, Document: copy, Label: "发布快照", CreatedAt: now}, Review: review, Text: text}, nil
}

func BookPublicationSummary(book *content.Book, document editor.Document) string {
	if book != nil && strings.TrimSpace(book.Synopsis) != "" {
		return publicationExcerpt(book.Synopsis, 160)
	}
	for _, page := range document.Pages {
		if strings.TrimSpace(page.Narration) != "" {
			return publicationExcerpt(page.Narration, 160)
		}
	}
	return "一个等待被翻开的原创故事。"
}

func CardPublicationDocument(work content.Work, user identity.User, project cards.Project, now time.Time, newID func(string) string) editor.Document {
	pages := []editor.Page{}
	for index, card := range project.Cards {
		page := editor.Page{ID: card.ID, Index: index, Kind: "card", Ratio: "1:1", Background: card.ImageURL, BackgroundColor: card.BackColor, Narration: firstPublicationValue(card.SkillDescription, card.Backstory, card.Name), Objects: []editor.CanvasObject{}}
		for position, text := range []string{card.Name, card.Title} {
			page.Objects = append(page.Objects, editor.CanvasObject{ID: newID("obj"), Type: "text", X: 70, Y: float64(70 + position*110), Width: 800, Height: 100, ZIndex: 2, Visible: true, Name: []string{"卡名", "副标题"}[position], Props: map[string]any{"text": text, "fontSize": []int{62, 30}[position], "color": []string{"#FFF8E8", "#F2D9A8"}[position], "fontFamily": "Microsoft YaHei"}})
		}
		pages = append(pages, page)
	}
	return editor.Document{SchemaVersion: 1, WorkID: work.ID, Revision: 1, Meta: editor.Meta{Title: work.Title, Author: user.Nickname, Style: work.Style, Ratio: "1:1", Language: work.Language}, Pages: pages, UpdatedAt: now}
}

func firstPublicationValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func publicationExcerpt(text string, limit int) string {
	value := []rune(strings.TrimSpace(text))
	if len(value) > limit {
		return string(value[:limit]) + "…"
	}
	return string(value)
}

func PublicationRisk(user identity.User, text string) (string, string) {
	lower := strings.ToLower(text)
	for _, word := range []string{"自杀", "恐怖主义", "色情", "毒品教程", "儿童色情"} {
		if strings.Contains(lower, word) {
			return "high", "内容包含需要严格审核的表达"
		}
	}
	for _, word := range []string{"暴力", "血腥", "仇恨", "诈骗"} {
		if strings.Contains(lower, word) {
			if user.Minor || user.KidMode {
				return "high", "儿童模式对冲突、暴力或诱导性表达使用更严格策略"
			}
			return "medium", "内容需要人工复核"
		}
	}
	if user.Minor || user.KidMode {
		if regexp.MustCompile(`1[3-9][0-9]{9}`).MatchString(text) {
			return "high", "检测到未成年人个人信息"
		}
		for _, word := range []string{"身份证", "家庭住址", "详细地址", "微信号", "加我微信", "班级是", "学校是"} {
			if strings.Contains(lower, word) {
				return "high", "检测到未成年人个人信息"
			}
		}
	}
	return "low", ""
}

func ReviewReady(review admin.ReviewItem, publication editor.Publication, work content.Work, latestID string) error {
	if publication.WorkID != work.ID || publication.AuthorID != work.OwnerID || review.PublicationID != publication.ID || review.WorkID != work.ID {
		return apperr.Conflict("审核记录与作品归属不一致")
	}
	if work.DeletedAt != nil {
		return apperr.NotFound("作品已删除")
	}
	if review.Status != "pending" || publication.Status != content.StatusPending || latestID != publication.ID {
		return apperr.Conflict("快照已处理、撤回或被替代，请重新读取审核队列")
	}
	return nil
}
