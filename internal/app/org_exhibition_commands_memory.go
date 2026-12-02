package app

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
)

func (s *Service) orgExhibitionCommandMemoryScope(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.currentStateMutation(ctx) != nil {
		return func() {}, nil
	}
	return s.acquireStateMutation(ctx)
}

func (s *Service) upsertOrgExhibitionCommandMemory(ctx context.Context, actor identity.Actor, id string, input OrgExhibitionInput) (*education.InstitutionExhibitionCommandResult, error) {
	input, err := education.NormalizeInstitutionExhibitionInput(input)
	if err != nil {
		return nil, err
	}
	if id != "" && strings.TrimSpace(id) == "" {
		return nil, apperr.BadRequest("展映标识无效")
	}
	kind := "exhibition.update"
	if id == "" {
		kind = "exhibition.create"
	}
	digest, err := orgInputDigest(education.InstitutionExhibitionDigestValue(kind, id, input))
	if err != nil {
		return nil, err
	}
	release, err := s.orgExhibitionCommandMemoryScope(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	s.mu.RLock()
	actor, err = s.orgActorLocked(actor, "works.write")
	if err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	if original, err := s.orgOperationLocked(actor, input.RequestKey, kind, digest); err != nil {
		s.mu.RUnlock()
		return nil, err
	} else if original != nil {
		if id != "" && original.ResourceID != id {
			s.mu.RUnlock()
			return nil, apperr.Conflict("相同请求标识已用于其他展映，请核对原结果")
		}
		value, err := s.orgExhibitionReceiptMemoryLocked(actor, original)
		s.mu.RUnlock()
		return value, err
	}
	s.mu.RUnlock()
	// 复用既有私有业务入口，外层请求锁把原回执核对、版本、私有用例和冻结结果连成一次内存操作。
	value, err := s.upsertOrgExhibitionMemory(actor, id, input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result := &education.InstitutionExhibitionCommandResult{Kind: kind, RequestKey: input.RequestKey, OrganizationID: actor.OrganizationID, ExhibitionID: value.ID, Exhibition: value, CreatedAt: time.Now().UTC(), UpdatedAt: value.UpdatedAt}
	if err := s.freezeOrgExhibitionReceiptLocked(actor, result, digest); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) deleteOrgExhibitionCommandMemory(ctx context.Context, actor identity.Actor, id string, input education.InstitutionExhibitionDeleteInput) (*education.InstitutionExhibitionCommandResult, error) {
	input, err := education.NormalizeInstitutionExhibitionDelete(input)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(id) == "" {
		return nil, apperr.BadRequest("展映标识无效")
	}
	digest, err := orgInputDigest(education.InstitutionExhibitionDeleteDigestValue(id, input))
	if err != nil {
		return nil, err
	}
	release, err := s.orgExhibitionCommandMemoryScope(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	s.mu.RLock()
	actor, err = s.orgActorLocked(actor, "works.write")
	if err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	if original, err := s.orgOperationLocked(actor, input.RequestKey, "exhibition.delete", digest); err != nil {
		s.mu.RUnlock()
		return nil, err
	} else if original != nil {
		if original.ResourceID != id {
			s.mu.RUnlock()
			return nil, apperr.Conflict("相同请求标识已用于其他展映，请核对原结果")
		}
		value, err := s.orgExhibitionReceiptMemoryLocked(actor, original)
		s.mu.RUnlock()
		return value, err
	}
	current := s.orgExhibitions[id]
	if current == nil || current.OrganizationID != actor.OrganizationID {
		s.mu.RUnlock()
		return nil, apperr.NotFound("校内展映不存在")
	}
	err = education.CheckInstitutionExhibitionVersion(input.ExpectedUpdatedAt, current.UpdatedAt)
	s.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	if err := s.deleteOrgExhibitionMemory(actor, id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	result := &education.InstitutionExhibitionCommandResult{Kind: "exhibition.delete", RequestKey: input.RequestKey, OrganizationID: actor.OrganizationID, ExhibitionID: id, Deleted: true, CreatedAt: now, UpdatedAt: now}
	if err := s.freezeOrgExhibitionReceiptLocked(actor, result, digest); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) freezeOrgExhibitionReceiptLocked(actor identity.Actor, result *education.InstitutionExhibitionCommandResult, digest string) error {
	if result.RequestKey == "" {
		return nil
	}
	original, err := s.orgOperationLocked(actor, result.RequestKey, result.Kind, digest)
	if err != nil {
		return err
	}
	if original == nil {
		s.recordOrgOperationLocked(actor, result.RequestKey, result.Kind, digest, result.ExhibitionID, "", 0)
		original = s.orgOperations[orgOperationKey(actor, result.RequestKey)]
	}
	result.CreatedAt = original.CreatedAt
	if result.Deleted {
		result.UpdatedAt = original.CreatedAt
	}
	body, err := json.Marshal(result)
	if err != nil {
		return apperr.BadRequest("展映原结果无法编码")
	}
	original.Result = body
	return nil
}

func (s *Service) orgExhibitionReceiptMemoryLocked(actor identity.Actor, original *orgadmin.StoredOperation) (*education.InstitutionExhibitionCommandResult, error) {
	if len(original.Result) > 0 {
		var value education.InstitutionExhibitionCommandResult
		if err := json.Unmarshal(original.Result, &value); err != nil {
			return nil, errors.New("institution original exhibition result is invalid")
		}
		if err := education.ValidateInstitutionExhibitionResult(value, actor.OrganizationID, original.RequestKey, original.Kind, original.ResourceID); err != nil {
			return nil, err
		}
		return &value, nil
	}
	current := s.orgExhibitions[original.ResourceID]
	if original.Kind != "exhibition.create" || current == nil || current.OrganizationID != actor.OrganizationID {
		return nil, apperr.Conflict("原展映创建已完成，但当前记录不可读")
	}
	value := copyValue(*current)
	return &education.InstitutionExhibitionCommandResult{Kind: original.Kind, RequestKey: original.RequestKey, OrganizationID: actor.OrganizationID, ExhibitionID: value.ID, Exhibition: &value, CreatedAt: original.CreatedAt, UpdatedAt: value.UpdatedAt, Legacy: true}, nil
}

func (s *Service) loadOrgExhibitionCommandMemory(ctx context.Context, actor identity.Actor, key string) (*education.InstitutionExhibitionCommandResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err = s.orgActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	original := s.orgOperations[orgOperationKey(actor, key)]
	if original == nil {
		return nil, nil
	}
	if original.Kind != "exhibition.create" && original.Kind != "exhibition.update" && original.Kind != "exhibition.delete" {
		return nil, apperr.NotFound("该原请求不是展映操作")
	}
	return s.orgExhibitionReceiptMemoryLocked(actor, original)
}
