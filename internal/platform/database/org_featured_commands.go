package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func (s *StateStore) SetInstitutionFeaturedWork(ctx context.Context, actor identity.Actor, workID string, input education.InstitutionFeaturedInput, active bool) (*education.OrgFeaturedWork, error) {
	var err error
	if active {
		input, err = education.NormalizeInstitutionFeatured(input)
		if err != nil {
			return nil, err
		}
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	kind := "featured.remove"
	if active {
		kind = "featured.set"
	}
	digest, err := orgCommandDigest(education.InstitutionCommandDigest{Kind: kind, Input: education.InstitutionFeaturedDigestInput{WorkID: workID, Input: input, Active: active}})
	if err != nil {
		return nil, err
	}
	var result *education.OrgFeaturedWork
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "works.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, kind, digest); err != nil {
			return nil, err
		} else if original != nil && len(original.Result) > 0 {
			var value education.OrgFeaturedWork
			if err := json.Unmarshal(original.Result, &value); err != nil || value.WorkID != workID || value.OrganizationID != actor.OrganizationID {
				return nil, errors.New("institution original featured result is invalid")
			}
			result = &value
			return nil, nil
		}
		var value education.OrgFeaturedWork
		var before []byte
		err = tx.QueryRow(ctx, `SELECT to_jsonb(f) FROM org_featured_works f WHERE organization_id=$1 AND work_id=$2 FOR UPDATE`, actor.OrganizationID, workID).Scan(&before)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			value, err = decodeDomainRow[education.OrgFeaturedWork](before, nil)
			if err != nil {
				return nil, err
			}
		}
		if !active && value.WorkID == "" {
			return nil, apperr.NotFound("推荐记录不存在")
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		if active {
			subjects, err := loadSchoolSubjects(ctx, tx, actor, principal.Member)
			if err != nil {
				return nil, err
			}
			if err := schoolLibraryScope(ctx, tx, subjects, false); err != nil {
				return nil, err
			}
			var title, ownerID string
			if err := tx.QueryRow(ctx, `SELECT w.title,w.owner_id FROM works w JOIN users u ON u.id=w.owner_id JOIN org_members m ON m.user_id=u.id AND m.organization_id=$1 WHERE w.id=$2 AND w.deleted_at IS NULL AND u.organization_id=$1 AND u.deleted_at IS NULL AND u.status='active' AND m.status='active' AND u.role=m.role FOR SHARE OF u,m`, actor.OrganizationID, workID).Scan(&title, &ownerID); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.Forbidden("只能推荐当前机构的有效成员作品")
			} else if err != nil {
				return nil, err
			}
			if err := setOwnerContext(ctx, tx, ownerID, actor.OrganizationID); err != nil {
				return nil, err
			}
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM works WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL FOR SHARE`, workID, ownerID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.Forbidden("校内作品状态已变化，请重新读取")
			} else if err != nil {
				return nil, err
			}
			value = education.OrgFeaturedWork{WorkID: workID, OrganizationID: actor.OrganizationID, Note: input.Note, Sort: input.Sort, FeaturedBy: actor.DisplayName, FeaturedAt: now}
			if _, err := tx.Exec(ctx, `INSERT INTO org_featured_works(organization_id,work_id,note,sort,featured_by,featured_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,work_id) DO UPDATE SET note=EXCLUDED.note,sort=EXCLUDED.sort,featured_by=EXCLUDED.featured_by,featured_at=EXCLUDED.featured_at`, actor.OrganizationID, workID, value.Note, value.Sort, value.FeaturedBy, value.FeaturedAt); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"orgFeaturedWorks", workID}, Value: &value, CreateParent: true})
			audit, err := orgCommandAudit(ctx, tx, actor, "org.work.feature", "work", workID, "推荐校内作品《"+title+"》", nil, nil, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, audit)
		} else {
			if _, err := tx.Exec(ctx, `DELETE FROM org_featured_works WHERE organization_id=$1 AND work_id=$2`, actor.OrganizationID, workID); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"orgFeaturedWorks", workID}, Delete: true})
			audit, err := orgCommandAudit(ctx, tx, actor, "org.work.unfeature", "work", workID, "取消校内作品推荐", nil, nil, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, audit)
			value = education.OrgFeaturedWork{WorkID: workID, OrganizationID: actor.OrganizationID}
		}
		if input.RequestKey != "" {
			receipt, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, kind, digest, workID, "", 0, now, value)
			if err != nil {
				return nil, err
			}
			patches = append(patches, receipt)
		}
		result = &value
		return patches, nil
	})
	return result, err
}
