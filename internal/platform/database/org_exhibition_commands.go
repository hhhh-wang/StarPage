package database

import (
	"context"
	"strings"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ education.InstitutionExhibitionCommands = (*StateStore)(nil)

func (s *StateStore) UpsertInstitutionExhibition(ctx context.Context, actor identity.Actor, exhibitionID string, input education.InstitutionExhibitionInput) (*education.InstitutionExhibitionCommandResult, error) {
	input, err := education.NormalizeInstitutionExhibitionInput(input)
	if err != nil {
		return nil, err
	}
	if exhibitionID != "" && strings.TrimSpace(exhibitionID) == "" {
		return nil, apperr.BadRequest("展映标识无效")
	}
	kind := "exhibition.update"
	if exhibitionID == "" {
		kind = "exhibition.create"
	}
	digest, err := orgCommandDigest(education.InstitutionExhibitionDigestValue(kind, exhibitionID, input))
	if err != nil {
		return nil, err
	}
	var result *education.InstitutionExhibitionCommandResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgExhibitionCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "works.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, kind, digest); err != nil {
			return nil, err
		} else if original != nil {
			if exhibitionID != "" && original.ResourceID != exhibitionID {
				return nil, apperr.Conflict("相同请求标识已用于其他展映，请核对原结果")
			}
			result, err = orgExhibitionReceiptResult(ctx, tx, actor, original)
			return nil, err
		}
		current := education.OrgExhibition{}
		if exhibitionID != "" {
			value, err := loadOrgCommandExhibition(ctx, tx, actor.OrganizationID, exhibitionID, true)
			if err != nil {
				return nil, err
			}
			current = *value
		}
		eligible, err := orgExhibitionWorkEvidence(ctx, tx, principal, input.WorkIDs)
		if err != nil {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		action := "org.exhibition.update"
		before := orgExhibitionSummary(current)
		if exhibitionID == "" {
			current.ID, current.OrganizationID = idgen.New("exh"), actor.OrganizationID
			current.CreatedAt, current.CreatedBy = now, actor.DisplayName
			if current.CreatedBy == "" {
				current.CreatedBy = orgCommandSubject(actor)
			}
			action, before = "org.exhibition.create", map[string]any{}
		}
		next, err := education.PrepareInstitutionExhibitionCommand(current, input, eligible, now)
		if err != nil {
			return nil, err
		}
		if err := setOrgExhibitionCommandTarget(ctx, tx, next.ID); err != nil {
			return nil, err
		}
		if err := writeOrgCommandExhibition(ctx, tx, next); err != nil {
			return nil, err
		}
		if err := syncOrgCommandMedia(ctx, tx, principal, "orgExhibitions", next.ID, &next, "works.read", nil); err != nil {
			return nil, err
		}
		audit, err := orgCommandAudit(ctx, tx, actor, action, "org_exhibition", next.ID, "保存校内展映《"+next.Title+"》", before, orgExhibitionSummary(next), now)
		if err != nil {
			return nil, err
		}
		value := &education.InstitutionExhibitionCommandResult{
			Kind: kind, RequestKey: input.RequestKey, OrganizationID: actor.OrganizationID,
			ExhibitionID: next.ID, Exhibition: &next, CreatedAt: now, UpdatedAt: next.UpdatedAt,
		}
		patches := []compatibilityPatch{{Path: []string{"orgExhibitions", next.ID}, Value: &next, CreateParent: true}, audit}
		patches, err = completeOrgExhibitionCommand(ctx, tx, principal, value, digest, now, patches)
		if err != nil {
			return nil, err
		}
		result = value
		return patches, nil
	})
	return result, err
}

func (s *StateStore) DeleteInstitutionExhibition(ctx context.Context, actor identity.Actor, exhibitionID string, input education.InstitutionExhibitionDeleteInput) (*education.InstitutionExhibitionCommandResult, error) {
	input, err := education.NormalizeInstitutionExhibitionDelete(input)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(exhibitionID) == "" {
		return nil, apperr.BadRequest("展映标识无效")
	}
	digest, err := orgCommandDigest(education.InstitutionExhibitionDeleteDigestValue(exhibitionID, input))
	if err != nil {
		return nil, err
	}
	var result *education.InstitutionExhibitionCommandResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgExhibitionCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "works.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "exhibition.delete", digest); err != nil {
			return nil, err
		} else if original != nil {
			if original.ResourceID != exhibitionID {
				return nil, apperr.Conflict("相同请求标识已用于其他展映，请核对原结果")
			}
			result, err = orgExhibitionReceiptResult(ctx, tx, actor, original)
			return nil, err
		}
		current, err := loadOrgCommandExhibition(ctx, tx, actor.OrganizationID, exhibitionID, true)
		if err != nil {
			return nil, err
		}
		if err := education.CheckInstitutionExhibitionVersion(input.ExpectedUpdatedAt, current.UpdatedAt); err != nil {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		if err := setOrgExhibitionCommandTarget(ctx, tx, exhibitionID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM org_exhibitions WHERE organization_id=$1 AND id=$2`, actor.OrganizationID, exhibitionID); err != nil {
			return nil, err
		}
		if err := syncOrgCommandMedia(ctx, tx, principal, "orgExhibitions", exhibitionID, nil, "works.read", nil); err != nil {
			return nil, err
		}
		audit, err := orgCommandAudit(ctx, tx, actor, "org.exhibition.delete", "org_exhibition", exhibitionID, "删除校内展映《"+current.Title+"》", orgExhibitionSummary(*current), nil, now)
		if err != nil {
			return nil, err
		}
		value := &education.InstitutionExhibitionCommandResult{Kind: "exhibition.delete", RequestKey: input.RequestKey, OrganizationID: actor.OrganizationID, ExhibitionID: exhibitionID, Deleted: true, CreatedAt: now, UpdatedAt: now}
		patches := []compatibilityPatch{{Path: []string{"orgExhibitions", exhibitionID}, Delete: true}, audit}
		patches, err = completeOrgExhibitionCommand(ctx, tx, principal, value, digest, now, patches)
		if err != nil {
			return nil, err
		}
		result = value
		return patches, nil
	})
	return result, err
}

func (s *StateStore) LoadInstitutionExhibitionCommand(ctx context.Context, actor identity.Actor, key string) (*education.InstitutionExhibitionCommandResult, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	var result *education.InstitutionExhibitionCommandResult
	err = s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := requireOrgExhibitionCommandProjection(ctx, tx); err != nil {
			return err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "works.write", false)
		if err != nil {
			return err
		}
		original, err := readOrgCommandReceipt(ctx, tx, principal.Actor, key, "", "")
		if err != nil || original == nil {
			return err
		}
		if original.Kind != "exhibition.create" && original.Kind != "exhibition.update" && original.Kind != "exhibition.delete" {
			return apperr.NotFound("该原请求不是展映操作")
		}
		result, err = orgExhibitionReceiptResult(ctx, tx, principal.Actor, original)
		return err
	})
	return result, err
}
