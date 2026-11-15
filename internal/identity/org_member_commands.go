package identity

import (
	"context"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type OrgMemberStatusInput struct {
	Status         string `json:"status"`
	ExpectedStatus string `json:"expectedStatus,omitempty"`
	RequestKey     string `json:"requestKey,omitempty"`
}

type OrgMemberImportResult struct {
	Created []MemberProfile `json:"created"`
	Failed  []string        `json:"failed"`
}

type OrgMemberCommands interface {
	CreateOrgMemberCommand(context.Context, Actor, OrgMemberInput) (*MemberProfile, error)
	ImportOrgMembersCommand(context.Context, Actor, []OrgMemberInput) (*OrgMemberImportResult, error)
	SetOrgMemberStatusCommand(context.Context, Actor, string, OrgMemberStatusInput) (*MemberProfile, error)
	UpdateOrgMemberGuardianCommand(context.Context, Actor, string, OrgGuardianInput) (*MemberProfile, error)
}

type OrgMemberCommandResults interface {
	LoadOrgMemberCommandResult(context.Context, Actor, string) (*MemberProfile, error)
}

func PrepareOrgMemberCreation(organizationID, userID, memberID string, input OrgMemberInput, now time.Time) (MemberProfile, error) {
	input, err := NormalizeOrgMemberInput(input)
	if err != nil {
		return MemberProfile{}, apperr.BadRequest(err.Error())
	}
	for _, value := range []string{organizationID, userID, memberID} {
		if value == "" || strings.TrimSpace(value) != value || len(value) > 200 {
			return MemberProfile{}, apperr.BadRequest("机构成员标识无效")
		}
	}
	if now.IsZero() {
		return MemberProfile{}, apperr.BadRequest("机构成员创建时间无效")
	}
	now = now.UTC().Truncate(time.Microsecond)
	user := User{ID: userID, Phone: input.Phone, Nickname: input.Name, Role: input.Role, Status: StatusActive, OrganizationID: organizationID,
		AgreementVersion: AgreementVersion, AgreementAcceptedAt: &now, CreatedAt: now, UpdatedAt: now, PasswordChangeRequired: true, PreferredContentLanguage: "zh-CN"}
	member := OrgMember{ID: memberID, OrganizationID: organizationID, UserID: userID, Role: input.Role, Status: StatusActive, ClassIDs: append([]string(nil), input.ClassIDs...),
		Title: input.Title, GuardianName: input.GuardianName, GuardianPhone: input.GuardianPhone, GuardianRelation: input.GuardianRelation, CreatedAt: now}
	return MemberProfile{Member: member, User: user}, nil
}

func ValidateOrgMemberProfile(value MemberProfile) error {
	if value.Member.ID == "" || value.Member.OrganizationID == "" || value.User.ID == "" || value.Member.UserID != value.User.ID || value.User.OrganizationID != value.Member.OrganizationID || value.User.Role != value.Member.Role {
		return apperr.NotFound("成员账号不存在或归属不一致")
	}
	if value.Member.Role != RoleStudent && value.Member.Role != RoleTeacher {
		return apperr.NotFound("成员账号角色不可用")
	}
	return nil
}

func PrepareOrgMemberStatusChange(current MemberProfile, input OrgMemberStatusInput, now time.Time) (MemberProfile, bool, error) {
	if input.Status != StatusActive && input.Status != StatusDisabled {
		return MemberProfile{}, false, apperr.BadRequest("成员状态无效")
	}
	if err := ValidateOrgMemberProfile(current); err != nil {
		return MemberProfile{}, false, err
	}
	if current.User.Status == "deleted" || current.User.DeletedAt != nil {
		return MemberProfile{}, false, apperr.Conflict("已注销账号不能恢复或停用")
	}
	unchanged := current.Member.Status == input.Status && current.User.Status == input.Status
	if input.ExpectedStatus != "" && current.Member.Status != input.ExpectedStatus && !unchanged {
		return MemberProfile{}, false, apperr.Conflict("成员状态已变化，请重新读取核对")
	}
	next := cloneOrgMemberProfile(current)
	if unchanged {
		return next, false, nil
	}
	next.Member.Status, next.User.Status = input.Status, input.Status
	next.User.UpdatedAt = timestamp.Next(current.User.UpdatedAt, now)
	return next, true, nil
}

func PrepareOrgMemberGuardianChange(current MemberProfile, input OrgGuardianInput) (MemberProfile, bool, error) {
	input, err := NormalizeOrgGuardianInput(input, true)
	if err != nil {
		return MemberProfile{}, false, apperr.BadRequest(err.Error())
	}
	if err := ValidateOrgMemberProfile(current); err != nil {
		return MemberProfile{}, false, err
	}
	if current.Member.Role != RoleStudent {
		return MemberProfile{}, false, apperr.BadRequest("仅学生成员可维护家长信息")
	}
	if original := input.ExpectedGuardian; original != nil && (current.Member.GuardianName != original.GuardianName || current.Member.GuardianPhone != original.GuardianPhone || current.Member.GuardianRelation != original.GuardianRelation) {
		return MemberProfile{}, false, apperr.Conflict("监护资料已被修改，请重新读取后核对")
	}
	next := cloneOrgMemberProfile(current)
	changed := next.Member.GuardianName != input.GuardianName || next.Member.GuardianPhone != input.GuardianPhone || next.Member.GuardianRelation != input.GuardianRelation
	next.Member.GuardianName, next.Member.GuardianPhone, next.Member.GuardianRelation = input.GuardianName, input.GuardianPhone, input.GuardianRelation
	return next, changed, nil
}

func cloneOrgMemberProfile(value MemberProfile) MemberProfile {
	value.Member.ClassIDs = append([]string(nil), value.Member.ClassIDs...)
	copyTime := func(value *time.Time) *time.Time {
		if value == nil {
			return nil
		}
		copy := *value
		return &copy
	}
	value.User.AgreementAcceptedAt = copyTime(value.User.AgreementAcceptedAt)
	value.User.LastDailyCheckinAt = copyTime(value.User.LastDailyCheckinAt)
	value.User.LastLoginAt = copyTime(value.User.LastLoginAt)
	value.User.LockedUntil = copyTime(value.User.LockedUntil)
	value.User.RateLimitedUntil = copyTime(value.User.RateLimitedUntil)
	value.User.DeletedAt = copyTime(value.User.DeletedAt)
	return value
}
