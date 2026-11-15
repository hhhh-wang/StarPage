package app

import (
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

// FeatureEnabledLocked evaluates a flag for one user. Disabled flags are off for
// everyone; enabled flags honour scope and a deterministic rollout percentage so
// the same user always gets the same answer.
func (s *Service) FeatureEnabledLocked(key, userID string) bool {
	flag := s.featureFlags[key]
	if flag == nil || !flag.Enabled {
		return false
	}
	user := s.users[userID]
	switch flag.Scope {
	case "members":
		if user == nil || user.Role != identity.RoleMember {
			return false
		}
	case "tenants":
		if user == nil || user.OrganizationID == "" || !containsString(flag.TenantIDs, user.OrganizationID) {
			return false
		}
	case "environment":
		if !containsString(flag.Environments, normalizeEnvironmentName(s.cfg.Environment)) {
			return false
		}
	case "global", "":
		// allowed for every authenticated user
	default:
		return false
	}
	if flag.Rollout >= 100 {
		return true
	}
	if flag.Rollout <= 0 {
		return false
	}
	return rolloutBucket(key+":"+userID)%100 < flag.Rollout
}

func (s *Service) normalizeFeatureFlagInputLocked(input *FeatureFlagInput) *apperr.Error {
	tenants := input.TenantIDs
	environments := input.Environments
	input.Scope = strings.ToLower(strings.TrimSpace(input.Scope))
	if input.Scope == "" {
		input.Scope = "global"
	}
	input.TenantIDs = nil
	input.Environments = nil
	switch input.Scope {
	case "global", "members":
		return nil
	case "tenants":
		tenants, err := s.normalizeTenantIDsLocked(tenants)
		if err != nil {
			return err
		}
		input.TenantIDs = tenants
		return nil
	case "environment":
		environments, err := normalizeEnvironments(environments, s.cfg.Environment)
		if err != nil {
			return err
		}
		input.Environments = environments
		return nil
	default:
		return apperr.BadRequest("功能开关作用域无效")
	}
}

func (s *Service) normalizeTenantIDsLocked(values []string) ([]string, *apperr.Error) {
	if len(values) > 500 {
		return nil, apperr.BadRequest("租户白名单最多 500 个机构")
	}
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		id := strings.TrimSpace(value)
		if id == "" || seen[id] {
			continue
		}
		if s.organizations[id] == nil || s.organizations[id].Status != identity.StatusActive {
			return nil, apperr.BadRequest("租户不存在：" + id)
		}
		seen[id] = true
		result = append(result, id)
	}
	if len(result) == 0 {
		return nil, apperr.BadRequest("租户级灰度至少选择一个机构")
	}
	return result, nil
}

func normalizeEnvironments(values []string, current string) ([]string, *apperr.Error) {
	if len(values) > 20 {
		return nil, apperr.BadRequest("环境白名单最多 20 项")
	}
	allowed := map[string]bool{
		"development": true, "test": true, "staging": true, "production": true, "demo": true,
	}
	if current = normalizeEnvironmentName(current); current != "" {
		allowed[current] = true
	}
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		environment := normalizeEnvironmentName(value)
		if environment == "" || seen[environment] {
			continue
		}
		if !allowed[environment] {
			return nil, apperr.BadRequest("环境代码无效：" + environment)
		}
		seen[environment] = true
		result = append(result, environment)
	}
	if len(result) == 0 {
		return nil, apperr.BadRequest("环境级灰度至少选择一个环境")
	}
	return result, nil
}

func normalizeEnvironmentName(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func rolloutBucket(value string) int {
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(value))
	return int(hasher.Sum32() % 100)
}

// FeatureEnabled is the read-locked variant used by handlers and use cases.
func (s *Service) FeatureEnabled(key, userID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.FeatureEnabledLocked(key, userID)
}

// requireFeatureLocked rejects a request when the capability is disabled.
func (s *Service) requireFeatureLocked(key, userID, label string) error {
	if s.FeatureEnabledLocked(key, userID) {
		return nil
	}
	return apperr.Forbidden(fmt.Sprintf("%s 当前未开放，请稍后再试", label))
}
