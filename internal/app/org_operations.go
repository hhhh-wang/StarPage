package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func orgOperationKey(actor identity.Actor, key string) string {
	return actor.OrganizationID + ":" + firstNonEmpty(actor.AdminID, actor.UserID) + ":" + key
}

func orgInputDigest(value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", apperr.BadRequest("操作内容无法编码")
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) orgOperationLocked(actor identity.Actor, key, kind, digest string) (*orgadmin.StoredOperation, error) {
	if key == "" {
		return nil, nil
	}
	operation := s.orgOperations[orgOperationKey(actor, key)]
	if operation == nil {
		return nil, nil
	}
	if operation.Kind != kind || operation.Digest != digest {
		return nil, apperr.Conflict("相同请求标识已用于其他操作，请先核对原结果")
	}
	return operation, nil
}

func (s *Service) recordOrgOperationLocked(actor identity.Actor, key, kind, digest, resourceID, userID string, points int64) {
	if key == "" {
		return
	}
	if s.orgOperations == nil {
		s.orgOperations = map[string]*orgadmin.StoredOperation{}
	}
	s.orgOperations[orgOperationKey(actor, key)] = &orgadmin.StoredOperation{Operation: orgadmin.Operation{
		RequestKey: key, OrganizationID: actor.OrganizationID, ActorID: firstNonEmpty(actor.AdminID, actor.UserID),
		Kind: kind, ResourceID: resourceID, UserID: userID, Points: points, Status: "succeeded", CreatedAt: time.Now().UTC(),
	}, Digest: digest}
	s.markDirtyLocked()
}

func (s *Service) OrgOperation(actor identity.Actor, key string) (*orgadmin.Operation, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err = s.orgActorLocked(actor, "")
	if err != nil {
		return nil, err
	}
	stored := s.orgOperations[orgOperationKey(actor, key)]
	if stored == nil {
		return nil, apperr.NotFound("尚未找到该请求记录，请继续核对当前结果")
	}
	permission := orgadmin.OperationPermission(stored.Kind)
	if permission == "" || !identity.HasOrgPermission(actor.Role, permission) {
		return nil, apperr.Forbidden("当前角色无此操作记录权限")
	}
	if err := s.verifyInstitutionMemoryReceiptLocked(actor, stored); err != nil {
		return nil, err
	}
	result := copyValue(stored.Operation)
	return &result, nil
}

func (s *Service) RequireOrgPermission(actor identity.Actor, permission string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, err := s.orgActorLocked(actor, strings.TrimSpace(permission))
	return err
}
