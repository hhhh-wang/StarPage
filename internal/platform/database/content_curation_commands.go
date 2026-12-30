package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func applyContentCurationCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, input content.Command, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if actor.AdminID == "" || actor.UserID != "" || actor.OrganizationID != "" {
		return nil, nil, apperr.Forbidden("内容整理需要平台管理员身份")
	}
	if input.Operation == "curate_work" {
		owner, work, err := readContentCommandWork(ctx, tx, actor, input.WorkID, false, true)
		if err != nil {
			return nil, nil, err
		}
		if err := checkContentCommandVersion(input.ExpectedUpdatedAt, work.UpdatedAt, "作品资料"); err != nil {
			return nil, nil, err
		}
		next, err := content.PrepareCuration(*work, *input.CurationPatch)
		if err != nil {
			return nil, nil, apperr.BadRequest(err.Error())
		}
		if next.SeriesID != "" {
			if _, err := readContentCommandSeries(ctx, tx, owner.ID, next.SeriesID, true); err != nil {
				var business *apperr.Error
				if errors.As(err, &business) && business.Status >= 400 && business.Status < 500 {
					return nil, nil, apperr.BadRequest("只能加入同一作者的系列")
				}
				return nil, nil, err
			}
		}
		next.UpdatedAt = content.NextContentTime(work.UpdatedAt, now)
		if err := writeContentCommandWork(ctx, tx, next); err != nil {
			return nil, nil, err
		}
		patches := []compatibilityPatch{{Path: []string{"works", next.ID}, Value: next, CreateParent: true}}
		seen := map[string]bool{}
		for _, id := range []string{work.SeriesID, next.SeriesID} {
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			series, err := refreshContentCommandSeries(ctx, tx, owner.ID, id, next.UpdatedAt)
			if err != nil {
				return nil, nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"series", series.ID}, Value: *series, CreateParent: true})
		}
		audit, err := writeContentCurationAudit(ctx, tx, actor, "admin.work.patch", "work", next.ID, "更新作品标签与分类", curationWorkAudit(*work), curationWorkAudit(next), now)
		if err != nil {
			return nil, nil, err
		}
		patches = append(patches, audit)
		return &content.CommandResult{WorkID: next.ID, Work: &next, Changed: true, UpdatedAt: next.UpdatedAt}, patches, nil
	}
	if input.Operation != "curate_series" {
		return nil, nil, apperr.BadRequest("不支持的内容整理操作")
	}
	owner, series, err := readContentCurationSeries(ctx, tx, input.SeriesID, true)
	if err != nil {
		return nil, nil, err
	}
	if err := checkContentCommandVersion(input.ExpectedUpdatedAt, series.UpdatedAt, "系列资料"); err != nil {
		return nil, nil, err
	}
	next, err := content.PrepareSeriesCuration(*series, *input.SeriesCurationPatch, now)
	if err != nil {
		return nil, nil, apperr.BadRequest(err.Error())
	}
	if err := writeContentCommandSeries(ctx, tx, next); err != nil {
		return nil, nil, err
	}
	if input.SeriesCurationPatch.Status != nil && (next.Status != series.Status || next.Status == content.StatusPublished) {
		if err := syncContentCommandMedia(ctx, tx, owner, "series", next.ID, &next); err != nil {
			return nil, nil, err
		}
	}
	audit, err := writeContentCurationAudit(ctx, tx, actor, "admin.series.patch", "series", next.ID, "更新系列「"+next.Title+"」", curationSeriesAudit(*series), curationSeriesAudit(next), now)
	if err != nil {
		return nil, nil, err
	}
	return &content.CommandResult{SeriesID: next.ID, Series: &next, Changed: true, UpdatedAt: next.UpdatedAt}, []compatibilityPatch{{Path: []string{"series", next.ID}, Value: next, CreateParent: true}, audit}, nil
}

func readContentCurationSeries(ctx context.Context, tx pgx.Tx, id string, lock bool) (*identity.User, *content.Series, error) {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','content',true)`); err != nil {
		return nil, nil, err
	}
	var ownerID string
	if err := tx.QueryRow(ctx, `SELECT owner_id FROM series WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&ownerID); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperr.NotFound("系列不存在")
	} else if err != nil {
		return nil, nil, err
	}
	// 主引擎已核验当前管理员；写范围只从 SQL 的实际作者和机构派生。
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, ownerID, ""); err != nil {
		return nil, nil, err
	}
	owner, _, _, err := readIdentityUser(ctx, tx, ownerID)
	if err != nil {
		return nil, nil, err
	}
	if err := setOwnerContext(ctx, tx, owner.ID, owner.OrganizationID); err != nil {
		return nil, nil, err
	}
	series, err := readContentCommandSeries(ctx, tx, owner.ID, id, lock)
	return owner, series, err
}

func curationWorkAudit(value content.Work) map[string]any {
	return map[string]any{"tags": append([]string(nil), value.Tags...), "style": value.Style, "ageRange": value.AgeRange, "seriesId": value.SeriesID}
}

func curationSeriesAudit(value content.Series) map[string]any {
	return map[string]any{"title": value.Title, "description": value.Description, "status": value.Status, "tags": append([]string(nil), value.Tags...), "featured": value.Featured, "sort": value.Sort}
}

func writeContentCurationAudit(ctx context.Context, tx pgx.Tx, actor identity.Actor, action, kind, resourceID, summary string, before, after map[string]any, now time.Time) (compatibilityPatch, error) {
	beforeJSON, err := json.Marshal(before)
	if err != nil {
		return compatibilityPatch{}, err
	}
	afterJSON, err := json.Marshal(after)
	if err != nil {
		return compatibilityPatch{}, err
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": now}))
	if err != nil {
		return compatibilityPatch{}, err
	}
	value := admin.AuditLog{ID: idgen.New("aud"), ActorID: actor.AdminID, ActorName: actor.DisplayName, ActorType: "admin", Action: action, ResourceType: kind, ResourceID: resourceID, Summary: summary, Before: before, After: after, IP: actor.IP, RequestID: actor.RequestID, CreatedAt: now}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(id,actor_id,actor_type,actor_name,action,resource_type,resource_id,summary,before_value,after_value,ip,ip_text,request_id,created_at,source_timestamps) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10::jsonb,$11::inet,$12,$13,$14,$15::jsonb)`, value.ID, value.ActorID, value.ActorType, value.ActorName, action, kind, resourceID, summary, string(beforeJSON), string(afterJSON), identityInet(actor.IP), actor.IP, actor.RequestID, now, string(times)); err != nil {
		return compatibilityPatch{}, err
	}
	return compatibilityPatch{Path: []string{"audits"}, Value: []admin.AuditLog{value}, Prepend: true}, nil
}
