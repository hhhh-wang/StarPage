package cms

import (
	"slices"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func (a Article) CurrentRevision() int {
	if a.Revision == 0 {
		return 1
	}
	return a.Revision
}

func (a Article) SameContent(other Article) bool {
	return a.Title == other.Title && a.Type == other.Type && a.Slug == other.Slug &&
		a.Summary == other.Summary && a.Content == other.Content && a.CoverURL == other.CoverURL &&
		a.SEOKeywords == other.SEOKeywords && slices.Equal(a.Tags, other.Tags)
}

func (a Article) IsContributor(adminID string) bool {
	return adminID == a.AuthorID || adminID == a.RevisionEditorID || adminID == a.SubmittedBy
}

// 已发布原稿兼作在线版。分出编辑稿时仅复制公开字段，避免带入审核记录或嵌套旧稿。
func (a *Article) Publication() *Article {
	if a == nil {
		return nil
	}
	if a.Status != "published" {
		if a.Live == nil || a.Live.Status != "published" || a.Live.ID != a.ID {
			return nil
		}
		a = a.Live
	}
	author := a.AuthorName
	if author == a.AuthorID {
		author = ""
	}
	return &Article{
		ID: a.ID, Revision: a.CurrentRevision(), Status: "published",
		Type: a.Type, Title: a.Title, Slug: a.Slug, Summary: a.Summary, Content: a.Content,
		CoverURL: a.CoverURL, Tags: slices.Clone(a.Tags), SEOKeywords: a.SEOKeywords,
		AuthorName: author, CreatedAt: a.CreatedAt, PublishedAt: a.PublishedAt, UpdatedAt: a.UpdatedAt,
	}
}

func (a Article) AdminView() Article {
	a.Revision = a.CurrentRevision()
	a.LiveRevision, a.LiveSlug, a.LiveTitle = 0, "", ""
	if live := a.Publication(); live != nil {
		a.LiveRevision, a.LiveSlug, a.LiveTitle = live.Revision, live.Slug, live.Title
	}
	if a.Status == "pending" {
		a.Status = "review"
	}
	a.Live, a.RevisionEditorID, a.SubmittedBy, a.ScheduledRevision = nil, "", "", 0
	return a
}

func (a *Article) Publish(publishedAt, now time.Time) {
	a.Status = "published"
	a.Revision = a.CurrentRevision()
	a.PublishedAt = publishedAt.UTC()
	a.UpdatedAt = timestamp.Next(a.UpdatedAt, now)
	a.Live, a.ScheduledAt, a.ScheduledRevision = nil, nil, 0
}

func (a *Article) Approve(now time.Time) {
	if a.ScheduledAt == nil || !a.ScheduledAt.After(now) {
		a.Publish(now, now)
		return
	}
	a.Status = "scheduled"
	a.Revision = a.CurrentRevision()
	a.ScheduledRevision = a.Revision
	a.UpdatedAt = timestamp.Next(a.UpdatedAt, now)
}

func (a Article) BoundRevision() int {
	// 旧排期没有任何版号。新稿缺少绑定时不能默认批准当前内容。
	if a.Status == "scheduled" && a.Revision == 0 && a.ScheduledRevision == 0 {
		return 1
	}
	return a.ScheduledRevision
}

func (a Article) Due(now time.Time) bool {
	bound := a.BoundRevision()
	return a.Status == "scheduled" && a.ScheduledAt != nil && !a.ScheduledAt.IsZero() &&
		!a.ScheduledAt.After(now) && bound > 0 && bound == a.CurrentRevision()
}

func (a *Article) Withdraw(now time.Time) {
	a.Live, a.ScheduledAt, a.ScheduledRevision = nil, nil, 0
	a.PublishedAt = time.Time{}
	if a.Status == "published" || a.Status == "scheduled" {
		a.Status = "draft"
		a.SubmittedAt, a.ReviewedAt = nil, nil
		a.ReviewedBy, a.ReviewNote = "", ""
	}
	a.Revision = a.CurrentRevision()
	a.UpdatedAt = timestamp.Next(a.UpdatedAt, now)
}
