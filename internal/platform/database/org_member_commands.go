package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ identity.OrgMemberCommands = (*StateStore)(nil)
var _ identity.OrgMemberCommandResults = (*StateStore)(nil)

type preparedOrgMemberCommand struct {
	input        identity.OrgMemberInput
	passwordHash string
	digest       string
	err          error
}

func prepareOrgMemberCommand(input identity.OrgMemberInput) preparedOrgMemberCommand {
	value := preparedOrgMemberCommand{}
	normalized, err := identity.NormalizeOrgMemberInput(input)
	if err != nil {
		value.err = apperr.BadRequest(err.Error())
		return value
	}
	normalized.RequestKey, err = orgadmin.ValidateRequestKey(normalized.RequestKey)
	if err != nil {
		value.err = apperr.BadRequest(err.Error())
		return value
	}
	digestInput := normalized
	digestInput.Password = ""
	value.digest, value.err = orgCommandDigest(digestInput)
	if value.err == nil {
		value.passwordHash, value.err = identity.HashPassword(normalized.Password)
		if value.err != nil {
			value.err = apperr.BadRequest(value.err.Error())
		}
	}
	value.input = normalized
	return value
}

func (s *StateStore) createOrgMemberCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, prepared preparedOrgMemberCommand) (*identity.MemberProfile, []compatibilityPatch, error) {
	if prepared.err != nil {
		return nil, nil, prepared.err
	}
	input := prepared.input
	if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "member.create", prepared.digest); err != nil {
		return nil, nil, err
	} else if original != nil {
		member, err := loadOrgMemberCommandProfile(ctx, tx, actor.OrganizationID, original.ResourceID, false)
		if err != nil {
			var failure *apperr.Error
			if errors.As(err, &failure) {
				return nil, nil, apperr.Conflict("原操作已完成，但成员记录不可读，请联系机构管理员核对")
			}
			return nil, nil, err
		}
		if member.User.ID != original.UserID {
			return nil, nil, errors.New("original member creation ownership is invalid")
		}
		return member, nil, nil
	}
	for _, id := range input.ClassIDs {
		if _, err := loadOrgCommandClass(ctx, tx, actor.OrganizationID, id, true); err != nil {
			var failure *apperr.Error
			if errors.As(err, &failure) && failure.Status == 404 {
				return nil, nil, apperr.BadRequest("班级不存在或不属于当前机构")
			}
			return nil, nil, err
		}
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE phone=$1)`, input.Phone).Scan(&exists); err != nil {
		return nil, nil, err
	}
	if exists {
		return nil, nil, apperr.Conflict("手机号已存在")
	}
	now, err := orgCommandTime(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	profile, err := identity.PrepareOrgMemberCreation(actor.OrganizationID, idgen.New("usr"), idgen.New("mem"), input, now)
	if err != nil {
		return nil, nil, err
	}
	if err := insertOrgMemberCommandUser(ctx, tx, profile.User, prepared.passwordHash); err != nil {
		return nil, nil, err
	}
	var accounts orgMemberBillingInitializer = orgMemberBillingAccounts{}
	account, err := accounts.Initialize(ctx, tx, actor.OrganizationID, profile.User.ID, now)
	if err != nil {
		return nil, nil, err
	}
	if err := insertOrgMemberCommandMember(ctx, tx, profile.Member); err != nil {
		return nil, nil, err
	}
	if err := syncIdentityClasses(ctx, tx, profile.Member, false); err != nil {
		return nil, nil, err
	}
	for _, id := range profile.Member.ClassIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO class_members(class_id,user_id,role) VALUES($1,$2,$3)`, id, profile.User.ID, profile.Member.Role); err != nil {
			return nil, nil, err
		}
	}
	if err := syncOrgCourseMediaUsersForMember(ctx, tx, actor.OrganizationID, profile.User.ID); err != nil {
		return nil, nil, err
	}
	if err := insertOrgMemberCommandAliases(ctx, tx, profile); err != nil {
		return nil, nil, err
	}
	patches := []compatibilityPatch{
		{Path: []string{"users", profile.User.ID}, Value: profile.User, CreateParent: true},
		{Path: []string{"userCredentials", profile.User.ID}, Value: struct{ Hash string }{prepared.passwordHash}, CreateParent: true},
		{Path: []string{"userSecurity", profile.User.ID}, Value: struct {
			PasswordChangeRequired bool `json:"passwordChangeRequired"`
			FailedLoginAttempts    int  `json:"failedLoginAttempts"`
		}{true, 0}, CreateParent: true},
		{Path: []string{"accounts", profile.User.ID}, Value: account, CreateParent: true},
		{Path: []string{"orgMembers", profile.Member.ID}, Value: profile.Member, CreateParent: true},
	}
	counts, err := refreshOrgMemberCommandCounts(ctx, tx, actor.OrganizationID, profile.Member.ClassIDs)
	if err != nil {
		return nil, nil, err
	}
	patches = append(patches, counts...)
	audit, err := orgCommandAudit(ctx, tx, actor, "org.member.create", "member", profile.User.ID, "新增机构成员 "+profile.User.Nickname, nil, nil, now)
	if err != nil {
		return nil, nil, err
	}
	patches = append(patches, audit)
	if input.RequestKey != "" {
		receipt, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "member.create", prepared.digest, profile.Member.ID, profile.User.ID, 0, now)
		if err != nil {
			return nil, nil, err
		}
		patches = append(patches, receipt)
	}
	return &profile, patches, nil
}

func (s *StateStore) CreateOrgMemberCommand(ctx context.Context, actor identity.Actor, input identity.OrgMemberInput) (*identity.MemberProfile, error) {
	prepared := prepareOrgMemberCommand(input)
	var result *identity.MemberProfile
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "members.write", true)
		if err != nil {
			return nil, err
		}
		var patches []compatibilityPatch
		result, patches, err = s.createOrgMemberCommand(ctx, tx, principal.Actor, prepared)
		if err != nil {
			return nil, err
		}
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) ImportOrgMembersCommand(ctx context.Context, actor identity.Actor, inputs []identity.OrgMemberInput) (*identity.OrgMemberImportResult, error) {
	if len(inputs) == 0 || len(inputs) > 100 {
		return nil, apperr.BadRequest("批量导入需为 1–100 行")
	}
	prepared := make([]preparedOrgMemberCommand, len(inputs))
	for i, input := range inputs {
		prepared[i] = prepareOrgMemberCommand(input)
	}
	result := &identity.OrgMemberImportResult{Created: []identity.MemberProfile{}, Failed: []string{}}
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "members.write", true)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		for i, input := range prepared {
			savepoint, err := tx.Begin(ctx)
			if err != nil {
				return nil, err
			}
			member, changes, createErr := s.createOrgMemberCommand(ctx, savepoint, principal.Actor, input)
			if createErr != nil {
				if err := savepoint.Rollback(ctx); err != nil {
					return nil, err
				}
				var business *apperr.Error
				if !errors.As(createErr, &business) || business.Status >= 500 {
					return nil, createErr
				}
				result.Failed = append(result.Failed, fmt.Sprintf("第 %d 行：%s", i+1, business.Message))
				continue
			}
			if err := savepoint.Commit(ctx); err != nil {
				return nil, err
			}
			patches, err = mergeOrgMemberCommandPatches(patches, changes)
			if err != nil {
				return nil, err
			}
			result.Created = append(result.Created, *member)
		}
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func orgMemberMutationDigest(kind, memberID string, input any) (string, error) {
	return orgCommandDigest(struct {
		Kind  string
		Input any
	}{kind, struct {
		MemberID string
		Input    any
	}{memberID, input}})
}

func frozenOrgMemberCommandResult(ctx context.Context, tx pgx.Tx, actor identity.Actor, original *orgadmin.StoredOperation) (*identity.MemberProfile, error) {
	current, err := loadOrgMemberCommandProfile(ctx, tx, actor.OrganizationID, original.ResourceID, false)
	if err != nil {
		return nil, err
	}
	var result identity.MemberProfile
	if len(original.Result) == 0 || json.Unmarshal(original.Result, &result) != nil || identity.ValidateOrgMemberProfile(result) != nil || result.Member.OrganizationID != actor.OrganizationID || result.Member.ID != original.ResourceID || result.User.ID != original.UserID || current.User.ID != result.User.ID {
		return nil, errors.New("original member command result evidence is invalid")
	}
	return &result, nil
}

func (s *StateStore) SetOrgMemberStatusCommand(ctx context.Context, actor identity.Actor, memberID string, input identity.OrgMemberStatusInput) (*identity.MemberProfile, error) {
	key, err := orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.RequestKey = key
	digest, err := orgMemberMutationDigest("member.status", memberID, input)
	if err != nil {
		return nil, err
	}
	var result *identity.MemberProfile
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "members.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, key, "member.status", digest); err != nil {
			return nil, err
		} else if original != nil {
			result, err = frozenOrgMemberCommandResult(ctx, tx, actor, original)
			return nil, err
		}
		current, err := loadOrgMemberCommandProfile(ctx, tx, actor.OrganizationID, memberID, true)
		if err != nil {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		next, changed, err := identity.PrepareOrgMemberStatusChange(*current, input, now)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		if changed {
			times, err := json.Marshal(timestampsFromFields(map[string]any{"updated_at": next.User.UpdatedAt}))
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET status=$3,updated_at=$4,source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($5::jsonb->'values')) WHERE id=$1 AND organization_id=$2`, next.User.ID, actor.OrganizationID, input.Status, next.User.UpdatedAt, string(times)); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE org_members SET status=$3 WHERE id=$1 AND organization_id=$2`, next.Member.ID, actor.OrganizationID, input.Status); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"users", next.User.ID}, Value: next.User, CreateParent: true}, compatibilityPatch{Path: []string{"orgMembers", next.Member.ID}, Value: next.Member, CreateParent: true})
			revoked, err := revokeOrgMemberCommandSessions(ctx, tx, next, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, revoked...)
			counts, err := refreshOrgMemberCommandCounts(ctx, tx, actor.OrganizationID, next.Member.ClassIDs)
			if err != nil {
				return nil, err
			}
			patches = append(patches, counts...)
			audit, err := orgCommandAudit(ctx, tx, actor, "org.member.status", "member", memberID, "调整成员状态为 "+input.Status, nil, nil, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, audit)
		}
		if input.Status == identity.StatusActive {
			if err := syncOrgCourseMediaUsersForMember(ctx, tx, actor.OrganizationID, next.User.ID); err != nil {
				return nil, err
			}
		}
		if key != "" {
			receipt, err := writeOrgCommandReceipt(ctx, tx, actor, key, "member.status", digest, next.Member.ID, next.User.ID, 0, now, next)
			if err != nil {
				return nil, err
			}
			patches = append(patches, receipt)
		}
		result = &next
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) UpdateOrgMemberGuardianCommand(ctx context.Context, actor identity.Actor, memberID string, input identity.OrgGuardianInput) (*identity.MemberProfile, error) {
	input, err := identity.NormalizeOrgGuardianInput(input, true)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgMemberMutationDigest("member.guardian", memberID, input)
	if err != nil {
		return nil, err
	}
	var result *identity.MemberProfile
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "members.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "member.guardian", digest); err != nil {
			return nil, err
		} else if original != nil {
			result, err = frozenOrgMemberCommandResult(ctx, tx, actor, original)
			return nil, err
		}
		current, err := loadOrgMemberCommandProfile(ctx, tx, actor.OrganizationID, memberID, true)
		if err != nil {
			return nil, err
		}
		next, _, err := identity.PrepareOrgMemberGuardianChange(*current, input)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE org_members SET guardian_name=$3,guardian_phone=$4,guardian_relation=$5 WHERE id=$1 AND organization_id=$2`, memberID, actor.OrganizationID, next.Member.GuardianName, next.Member.GuardianPhone, next.Member.GuardianRelation); err != nil {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		before := map[string]any{"guardianName": current.Member.GuardianName, "guardianPhone": current.Member.GuardianPhone, "guardianRelation": current.Member.GuardianRelation}
		after := map[string]any{"guardianName": next.Member.GuardianName, "guardianPhone": next.Member.GuardianPhone, "guardianRelation": next.Member.GuardianRelation}
		audit, err := orgCommandAudit(ctx, tx, actor, "org.member.guardian", "member", memberID, "更新学生家长信息", before, after, now)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{{Path: []string{"orgMembers", memberID}, Value: next.Member, CreateParent: true}, audit}
		if input.RequestKey != "" {
			receipt, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "member.guardian", digest, memberID, next.User.ID, 0, now, next)
			if err != nil {
				return nil, err
			}
			patches = append(patches, receipt)
		}
		result = &next
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) LoadOrgMemberCommandResult(ctx context.Context, actor identity.Actor, key string) (*identity.MemberProfile, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("机构原请求标识无效")
	}
	var result *identity.MemberProfile
	err = s.readIdentity(ctx, func(tx pgx.Tx) error {
		principal, err := authorizeOrgCommand(ctx, tx, actor, "members.write", false)
		if err != nil {
			return err
		}
		actor = principal.Actor
		original, err := readOrgCommandReceipt(ctx, tx, actor, key, "", "")
		if err != nil {
			return err
		}
		if original == nil {
			return apperr.NotFound("机构原操作不存在")
		}
		switch original.Kind {
		case "member.create":
			result, err = loadOrgMemberCommandProfile(ctx, tx, actor.OrganizationID, original.ResourceID, false)
			if err == nil && result.User.ID != original.UserID {
				return errors.New("original member creation ownership is invalid")
			}
		case "member.status", "member.guardian":
			result, err = frozenOrgMemberCommandResult(ctx, tx, actor, original)
		default:
			return apperr.NotFound("原请求不是成员操作")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
