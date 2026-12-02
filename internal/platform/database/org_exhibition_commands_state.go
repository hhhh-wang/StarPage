package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func loadOrgCommandExhibition(ctx context.Context, tx pgx.Tx, organizationID, id string, lock bool) (*education.OrgExhibition, error) {
	query := `SELECT to_jsonb(e) FROM org_exhibitions e WHERE organization_id=$1 AND id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	var body []byte
	if err := tx.QueryRow(ctx, query, organizationID, id).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("校内展映不存在")
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[education.OrgExhibition](body, nil)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func orgExhibitionReceiptResult(ctx context.Context, tx pgx.Tx, actor identity.Actor, receipt *orgadmin.StoredOperation) (*education.InstitutionExhibitionCommandResult, error) {
	if len(receipt.Result) > 0 {
		var value education.InstitutionExhibitionCommandResult
		if err := json.Unmarshal(receipt.Result, &value); err != nil {
			return nil, errors.New("institution original exhibition result is invalid")
		}
		if err := education.ValidateInstitutionExhibitionResult(value, actor.OrganizationID, receipt.RequestKey, receipt.Kind, receipt.ResourceID); err != nil {
			return nil, err
		}
		return &value, nil
	}
	if receipt.Kind != "exhibition.create" {
		return nil, apperr.Conflict("原展映操作已完成，但原结果暂不可读，请核对当前展映")
	}
	// 旧创建只记录了目标 ID；读取当前原目标保持既有幂等行为，不回填或声称保存了旧正文。
	value, err := loadOrgCommandExhibition(ctx, tx, actor.OrganizationID, receipt.ResourceID, false)
	if err != nil {
		var business *apperr.Error
		if errors.As(err, &business) && business.Status == 404 {
			return nil, apperr.Conflict("原展映创建已完成，但当前记录不可读")
		}
		return nil, err
	}
	return &education.InstitutionExhibitionCommandResult{
		Kind: receipt.Kind, RequestKey: receipt.RequestKey, OrganizationID: actor.OrganizationID,
		ExhibitionID: receipt.ResourceID, Exhibition: value, CreatedAt: receipt.CreatedAt,
		UpdatedAt: value.UpdatedAt, Legacy: true,
	}, nil
}

func orgExhibitionWorkEvidence(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, values []string) (map[string]string, error) {
	shape := map[string]string{}
	for _, value := range values {
		if id := strings.TrimSpace(value); id != "" {
			shape[id] = ""
		}
	}
	ids, _, err := education.NormalizeInstitutionExhibitionWorks(values, shape)
	if err != nil {
		return nil, err
	}
	subjects, err := loadSchoolSubjects(ctx, tx, principal.Actor, principal.Member)
	if err != nil {
		return nil, err
	}
	if err := schoolLibraryScope(ctx, tx, subjects, false); err != nil {
		return nil, err
	}
	eligible := make(map[string]string, len(ids))
	for _, id := range ids {
		var ownerID string
		err := tx.QueryRow(ctx, `SELECT w.owner_id FROM works w JOIN users u ON u.id=w.owner_id JOIN org_members m ON m.user_id=u.id AND m.organization_id=$1
 WHERE w.id=$2 AND w.deleted_at IS NULL AND u.organization_id=$1 AND u.deleted_at IS NULL AND u.status='active'
 AND m.status='active' AND u.role=m.role AND m.role IN ('student','teacher') FOR SHARE OF u,m`, principal.Actor.OrganizationID, id).Scan(&ownerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.BadRequest("作品 " + id + " 不属于当前机构或已删除")
		} else if err != nil {
			return nil, err
		}
		if err := setOwnerContext(ctx, tx, ownerID, principal.Actor.OrganizationID); err != nil {
			return nil, err
		}
		var cover string
		if err := tx.QueryRow(ctx, `SELECT cover_url FROM works WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL FOR SHARE`, id, ownerID).Scan(&cover); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.BadRequest("作品 " + id + " 不属于当前机构或已删除")
		} else if err != nil {
			return nil, err
		}
		eligible[id] = cover
	}
	kind := identity.PrincipalOrgAdmin
	if principal.Actor.AdminID == "" {
		kind = identity.PrincipalOrgUser
	}
	if err := setIdentityContext(ctx, tx, kind, orgCommandSubject(principal.Actor), principal.Actor.OrganizationID); err != nil {
		return nil, err
	}
	return eligible, nil
}

func setOrgExhibitionCommandTarget(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('app.org_exhibition_command','1',true),set_config('app.org_exhibition_target',$1,true)`, id)
	return err
}

func writeOrgCommandExhibition(ctx context.Context, tx pgx.Tx, value education.OrgExhibition) error {
	return upsertDomainFields(ctx, tx, "org_exhibitions", "id", map[string]any{
		"id": value.ID, "organization_id": value.OrganizationID, "title": value.Title,
		"description": value.Description, "cover_url": value.CoverURL, "work_ids": value.WorkIDs,
		"start_at": value.StartAt, "end_at": value.EndAt, "status": value.Status, "sort": value.Sort,
		"created_by": value.CreatedBy, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt,
	})
}

func orgExhibitionSummary(value education.OrgExhibition) map[string]any {
	return map[string]any{"title": value.Title, "status": value.Status, "workCount": len(value.WorkIDs)}
}

func completeOrgExhibitionCommand(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, result *education.InstitutionExhibitionCommandResult, digest string, now time.Time, patches []compatibilityPatch) ([]compatibilityPatch, error) {
	if result.RequestKey == "" {
		return patches, nil
	}
	if result.Exhibition != nil {
		if err := syncOrgCommandMedia(ctx, tx, principal, "org_operation_results", principal.Actor.OrganizationID+":"+orgCommandSubject(principal.Actor)+":"+result.RequestKey, result.Exhibition, "works.write", nil); err != nil {
			return nil, err
		}
	}
	receipt, err := writeOrgCommandReceipt(ctx, tx, principal.Actor, result.RequestKey, result.Kind, digest, result.ExhibitionID, "", 0, now, result)
	if err != nil {
		return nil, err
	}
	return append(patches, receipt), nil
}
