package education

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type InstitutionExhibitionCommands interface {
	UpsertInstitutionExhibition(context.Context, identity.Actor, string, InstitutionExhibitionInput) (*InstitutionExhibitionCommandResult, error)
	DeleteInstitutionExhibition(context.Context, identity.Actor, string, InstitutionExhibitionDeleteInput) (*InstitutionExhibitionCommandResult, error)
	LoadInstitutionExhibitionCommand(context.Context, identity.Actor, string) (*InstitutionExhibitionCommandResult, error)
}

type InstitutionExhibitionDeleteInput struct {
	RequestKey        string     `json:"requestKey,omitempty"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

type InstitutionExhibitionCommandResult struct {
	Kind           string         `json:"kind"`
	RequestKey     string         `json:"requestKey,omitempty"`
	OrganizationID string         `json:"organizationId"`
	ExhibitionID   string         `json:"exhibitionId"`
	Exhibition     *OrgExhibition `json:"exhibition,omitempty"`
	Deleted        bool           `json:"deleted"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
	Legacy         bool           `json:"legacy,omitempty"`
}

type InstitutionExhibitionDigestInput struct {
	ExhibitionID string
	Input        InstitutionExhibitionInput
}

type InstitutionExhibitionDeleteDigestInput struct {
	ExhibitionID string
	Input        InstitutionExhibitionDeleteInput
}

func NormalizeInstitutionExhibitionInput(input InstitutionExhibitionInput) (InstitutionExhibitionInput, error) {
	var err error
	input.RequestKey, err = normalizeInstitutionExhibitionRequestKey(input.RequestKey)
	if err != nil {
		return input, apperr.BadRequest(err.Error())
	}
	if input.ExpectedUpdatedAt != nil && input.ExpectedUpdatedAt.IsZero() {
		return input, apperr.BadRequest("展映原版本时间无效")
	}
	input.WorkIDs = append([]string(nil), input.WorkIDs...)
	return input, nil
}

func NormalizeInstitutionExhibitionDelete(input InstitutionExhibitionDeleteInput) (InstitutionExhibitionDeleteInput, error) {
	var err error
	input.RequestKey, err = normalizeInstitutionExhibitionRequestKey(input.RequestKey)
	if err != nil {
		return input, apperr.BadRequest(err.Error())
	}
	if input.ExpectedUpdatedAt != nil && input.ExpectedUpdatedAt.IsZero() {
		return input, apperr.BadRequest("展映原版本时间无效")
	}
	return input, nil
}

func normalizeInstitutionExhibitionRequestKey(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len(value) < 8 || len(value) > 100 {
		return "", errors.New("请求标识需为 8–100 个字符")
	}
	for _, character := range value {
		if !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '-' || character == '_') {
			return "", errors.New("请求标识只能包含字母、数字、短横线和下划线")
		}
	}
	return value, nil
}

func InstitutionExhibitionDigestValue(kind, exhibitionID string, input InstitutionExhibitionInput) any {
	// 旧创建只摘要请求键规范化后的原输入，日期默认值、作品去重和新 ID 都在摘要之后计算。
	if kind == "exhibition.create" {
		return input
	}
	return InstitutionCommandDigest{Kind: kind, Input: InstitutionExhibitionDigestInput{ExhibitionID: exhibitionID, Input: input}}
}

func InstitutionExhibitionDeleteDigestValue(exhibitionID string, input InstitutionExhibitionDeleteInput) any {
	return InstitutionCommandDigest{Kind: "exhibition.delete", Input: InstitutionExhibitionDeleteDigestInput{ExhibitionID: exhibitionID, Input: input}}
}

func NormalizeInstitutionExhibitionWorks(values []string, eligible map[string]string) ([]string, string, error) {
	ids := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		id := strings.TrimSpace(value)
		if id == "" || seen[id] {
			continue
		}
		if _, ok := eligible[id]; !ok {
			return nil, "", apperr.BadRequest(fmt.Sprintf("作品 %s 不属于当前机构或已删除", id))
		}
		ids = append(ids, id)
		seen[id] = true
	}
	if len(ids) == 0 {
		return nil, "", apperr.BadRequest("展映至少选择一部校内作品")
	}
	if len(ids) > 50 {
		return nil, "", apperr.BadRequest("单次展映最多选择 50 部作品")
	}
	return ids, eligible[ids[0]], nil
}

func PrepareInstitutionExhibitionCommand(current OrgExhibition, input InstitutionExhibitionInput, eligible map[string]string, now time.Time) (OrgExhibition, error) {
	ids, fallbackCover, err := NormalizeInstitutionExhibitionWorks(input.WorkIDs, eligible)
	if err != nil {
		return current, err
	}
	if err := CheckInstitutionExhibitionVersion(input.ExpectedUpdatedAt, current.UpdatedAt); err != nil {
		return current, err
	}
	input.WorkIDs = ids
	next, err := PrepareInstitutionExhibition(current, input, now)
	if err != nil {
		return current, apperr.BadRequest(err.Error())
	}
	if next.CoverURL == "" {
		next.CoverURL = fallbackCover
	}
	return next, nil
}

func CheckInstitutionExhibitionVersion(expected *time.Time, actual time.Time) error {
	if expected != nil && !timestamp.Matches(*expected, actual) {
		return apperr.Conflict("展映已被修改，请重新读取后核对")
	}
	return nil
}

func ValidateInstitutionExhibitionResult(result InstitutionExhibitionCommandResult, organizationID, key, kind, resourceID string) error {
	if organizationID == "" || result.OrganizationID != organizationID || result.RequestKey != key || result.Kind != kind || result.ExhibitionID != resourceID || resourceID == "" || result.CreatedAt.IsZero() || result.UpdatedAt.IsZero() {
		return errors.New("institution original exhibition result identity is invalid")
	}
	if kind == "exhibition.delete" {
		if !result.Deleted || result.Exhibition != nil || result.Legacy {
			return errors.New("institution original exhibition delete result is invalid")
		}
		return nil
	}
	if kind != "exhibition.create" && kind != "exhibition.update" || result.Deleted || result.Exhibition == nil || result.Exhibition.ID != resourceID || result.Exhibition.OrganizationID != organizationID || !result.UpdatedAt.Equal(result.Exhibition.UpdatedAt) {
		return errors.New("institution original exhibition result ownership is invalid")
	}
	return nil
}
