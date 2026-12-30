package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func requireContentAdmin(actor identity.Actor) error {
	if actor.AdminID == "" || actor.UserID != "" || actor.OrganizationID != "" {
		return apperr.Forbidden("内容整理需要平台管理员身份")
	}
	return nil
}

func (s *Service) AdminPatchWorkContext(ctx context.Context, actor identity.Actor, workID string, input AdminWorkPatch, key string) (*content.Work, error) {
	if err := requireContentAdmin(actor); err != nil {
		return nil, err
	}
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "curate_work", WorkID: workID, RequestKey: key, ExpectedUpdatedAt: input.ExpectedUpdatedAt, CurationPatch: &input})
	if err != nil {
		return nil, err
	}
	if value == nil || value.Work == nil {
		return nil, apperr.ServiceUnavailable("作品整理结果暂时无法读取，请查询原请求")
	}
	return value.Work, nil
}

func (s *Service) AdminPatchSeriesContext(ctx context.Context, actor identity.Actor, seriesID string, input AdminSeriesPatch, key string) (*content.Series, error) {
	if err := requireContentAdmin(actor); err != nil {
		return nil, err
	}
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "curate_series", SeriesID: seriesID, RequestKey: key, ExpectedUpdatedAt: input.ExpectedUpdatedAt, SeriesCurationPatch: &input})
	if err != nil {
		return nil, err
	}
	if value == nil || value.Series == nil {
		return nil, apperr.ServiceUnavailable("系列整理结果暂时无法读取，请查询原请求")
	}
	return value.Series, nil
}

func (s *Service) AdminRestoreDeletedWorkContext(ctx context.Context, actor identity.Actor, workID, key string, expected *time.Time) (*content.Work, error) {
	if err := requireContentAdmin(actor); err != nil {
		return nil, err
	}
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "restore_work", WorkID: workID, RequestKey: key, ExpectedUpdatedAt: expected})
	if err != nil {
		return nil, err
	}
	if value == nil || value.Work == nil {
		return nil, apperr.ServiceUnavailable("回收站恢复结果暂时无法读取，请查询原请求")
	}
	return value.Work, nil
}

func (s *Service) AdminPurgeWorkContext(ctx context.Context, actor identity.Actor, workID, key string, expected *time.Time) error {
	if err := requireContentAdmin(actor); err != nil {
		return err
	}
	value, err := s.RunContentCommandContext(ctx, actor, content.Command{Operation: "purge_work", WorkID: workID, RequestKey: key, ExpectedUpdatedAt: expected})
	if err != nil {
		return err
	}
	if value == nil || !value.Purged {
		return apperr.ServiceUnavailable("彻底删除结果暂时无法读取，请查询原请求")
	}
	return nil
}

func (s *Service) adminPatchWorkMemory(actor identity.Actor, workID string, input AdminWorkPatch) (*content.Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("作品不存在")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, work.UpdatedAt) {
		return nil, apperr.Conflict("作品资料已变化，请重新读取后核对")
	}
	next, err := content.PrepareCuration(*work, input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if next.SeriesID != "" {
		series := s.series[next.SeriesID]
		if series == nil || series.OwnerID != work.OwnerID {
			return nil, apperr.BadRequest("只能加入同一作者的系列")
		}
	}
	before := adminWorkCurationValues(*work)
	oldSeries := work.SeriesID
	next.UpdatedAt = content.NextContentTime(work.UpdatedAt, time.Now().UTC())
	*work = next
	if oldSeries != "" {
		s.refreshSeriesCountLocked(oldSeries)
	}
	if work.SeriesID != "" && work.SeriesID != oldSeries {
		s.refreshSeriesCountLocked(work.SeriesID)
	}
	s.auditChangeLocked(actor, "admin.work.patch", "work", workID, "更新作品标签与分类", before, adminWorkCurationValues(*work))
	result := copyValue(*work)
	return &result, nil
}

func (s *Service) adminPatchSeriesMemory(actor identity.Actor, seriesID string, input AdminSeriesPatch) (*content.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	series := s.series[seriesID]
	if series == nil {
		return nil, apperr.NotFound("系列不存在")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, series.UpdatedAt) {
		return nil, apperr.Conflict("系列资料已变化，请重新读取后核对")
	}
	next, err := content.PrepareSeriesCuration(*series, input, time.Now().UTC())
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if next.Status == content.StatusPublished && input.Status != nil {
		if err := s.ensurePublicMediaLocked(next.OwnerID, []any{next.CoverURL}); err != nil {
			return nil, err
		}
	}
	before := adminSeriesCurationValues(*series)
	s.series[seriesID] = &next
	s.auditChangeLocked(actor, "admin.series.patch", "series", seriesID, "更新系列「"+next.Title+"」", before, adminSeriesCurationValues(next))
	result := copyValue(next)
	return &result, nil
}

func (s *Service) adminRestoreDeletedWorkMemory(actor identity.Actor, workID string) (*content.Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	work := s.works[workID]
	if work == nil {
		return nil, apperr.NotFound("作品不存在")
	}
	if work.DeletedAt == nil {
		return nil, apperr.Conflict("作品未在回收站中")
	}
	work.DeletedAt, work.PublishedAt, work.Status = nil, nil, content.StatusDraft
	work.UpdatedAt = content.NextContentTime(work.UpdatedAt, time.Now().UTC())
	s.removePublicationsLocked(workID, "archived", "从回收站恢复为草稿，需重新发布")
	if work.SeriesID != "" {
		s.refreshSeriesCountLocked(work.SeriesID)
	}
	s.auditChangeLocked(actor, "admin.work.restore_deleted", "work", workID, "从回收站恢复《"+work.Title+"》", map[string]any{"deleted": true}, map[string]any{"deleted": false, "status": work.Status})
	result := copyValue(*work)
	return &result, nil
}

func (s *Service) adminPurgeWorkMemory(actor identity.Actor, workID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return err
	}
	work := s.works[workID]
	if work == nil {
		return apperr.NotFound("作品不存在")
	}
	if work.DeletedAt == nil {
		return apperr.Conflict("请先将作品移入回收站再彻底删除")
	}
	if err := s.validateWorkRemovalLocked(workID); err != nil {
		return err
	}
	title := work.Title
	s.removeWorkLocked(workID)
	s.auditChangeLocked(actor, "admin.work.purge", "work", workID, "彻底删除《"+title+"》", map[string]any{"title": title, "deleted": true}, nil)
	return nil
}

func adminWorkCurationValues(value content.Work) map[string]any {
	return map[string]any{"tags": append([]string(nil), value.Tags...), "style": value.Style, "ageRange": value.AgeRange, "seriesId": value.SeriesID}
}

func adminSeriesCurationValues(value content.Series) map[string]any {
	return map[string]any{"title": value.Title, "description": value.Description, "status": value.Status, "tags": append([]string(nil), value.Tags...), "featured": value.Featured, "sort": value.Sort}
}
