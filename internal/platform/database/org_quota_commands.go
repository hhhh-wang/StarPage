package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ billing.OrgQuotaCommandRepository = (*StateStore)(nil)

type orgQuotaTarget struct {
	UserID string
	Name   string
	Role   string
}

func loadOrgQuotaTarget(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, userID string, lock bool) (*orgQuotaTarget, error) {
	subjects, err := loadSchoolSubjects(ctx, tx, principal.Actor, principal.Member)
	if err != nil {
		return nil, err
	}
	visible := false
	for _, id := range subjects {
		if id == userID {
			visible = true
		}
	}
	if !visible || userID == "" {
		return nil, apperr.Forbidden("目标成员不属于当前机构或已停用")
	}
	if err := schoolLibraryScope(ctx, tx, subjects, false); err != nil {
		return nil, err
	}
	if lock {
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND organization_id=$2 FOR SHARE`, userID, principal.Actor.OrganizationID).Scan(&id); err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM org_members WHERE user_id=$1 AND organization_id=$2 FOR SHARE`, userID, principal.Actor.OrganizationID).Scan(&id); err != nil {
			return nil, err
		}
	}
	target := &orgQuotaTarget{}
	if err := tx.QueryRow(ctx, `SELECT u.id,u.nickname,m.role FROM users u JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id WHERE u.id=$1 AND u.organization_id=$2 AND u.status='active' AND u.deleted_at IS NULL AND m.status='active' AND m.role=u.role AND m.role IN ('teacher','student')`, userID, principal.Actor.OrganizationID).Scan(&target.UserID, &target.Name, &target.Role); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Forbidden("目标成员不属于当前机构或已停用")
	} else if err != nil {
		return nil, err
	}
	if principal.Member != nil {
		if target.Role != identity.RoleStudent || target.UserID == principal.Actor.UserID {
			return nil, apperr.Forbidden("教师只能向自己班级的学生分配积分")
		}
		classes, err := orgTeacherClassIDs(ctx, tx, principal.Actor.OrganizationID, principal.Member)
		if err != nil {
			return nil, err
		}
		query := `SELECT c.id FROM classes c JOIN org_member_classes mc ON mc.class_id=c.id AND mc.organization_id=c.organization_id JOIN org_members m ON m.id=mc.member_id AND m.organization_id=mc.organization_id WHERE c.organization_id=$1 AND c.id=ANY($2::text[]) AND m.user_id=$3 ORDER BY c.id LIMIT 1`
		if lock {
			query += ` FOR SHARE OF c,mc`
		}
		var classID string
		if err := tx.QueryRow(ctx, query, principal.Actor.OrganizationID, classes, target.UserID).Scan(&classID); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Forbidden("目标学生不属于教师负责的班级")
		} else if err != nil {
			return nil, err
		}
	}
	return target, nil
}

func loadOrgQuotaAccount(ctx context.Context, tx pgx.Tx, organizationID, userID string) (billing.Account, bool, error) {
	if err := setOwnerContext(ctx, tx, userID, organizationID); err != nil {
		return billing.Account{}, false, err
	}
	account := billing.Account{UserID: userID, Lots: []billing.PointLot{}}
	var lots []byte
	err := tx.QueryRow(ctx, `SELECT balance,held,lifetime_earned,lifetime_spent,expiring_soon,lots,updated_at FROM point_accounts WHERE user_id=$1 FOR UPDATE`, userID).Scan(&account.Balance, &account.Held, &account.LifetimeEarned, &account.LifetimeSpent, &account.ExpiringSoon, &lots, &account.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account, false, nil
	}
	if err != nil {
		return billing.Account{}, false, err
	}
	if err := json.Unmarshal(lots, &account.Lots); err != nil {
		return billing.Account{}, false, err
	}
	return account, true, nil
}

func writeOrgQuotaAccount(ctx context.Context, tx pgx.Tx, organizationID string, account billing.Account, exists bool) (compatibilityPatch, error) {
	if err := setOwnerContext(ctx, tx, account.UserID, organizationID); err != nil {
		return compatibilityPatch{}, err
	}
	lots, err := json.Marshal(account.Lots)
	if err != nil {
		return compatibilityPatch{}, err
	}
	query := `UPDATE point_accounts SET balance=$2,held=$3,lifetime_earned=$4,lifetime_spent=$5,expiring_soon=$6,lots=$7::jsonb,updated_at=$8 WHERE user_id=$1`
	if !exists {
		query = `INSERT INTO point_accounts(user_id,balance,held,lifetime_earned,lifetime_spent,expiring_soon,lots,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`
	}
	command, err := tx.Exec(ctx, query, account.UserID, account.Balance, account.Held, account.LifetimeEarned, account.LifetimeSpent, account.ExpiringSoon, string(lots), account.UpdatedAt)
	if err != nil {
		return compatibilityPatch{}, err
	}
	if command.RowsAffected() != 1 {
		return compatibilityPatch{}, errors.New("institution quota account no longer matches its locked target")
	}
	return compatibilityPatch{Path: []string{"accounts", account.UserID}, Value: account, CreateParent: true}, nil
}

func loadOrgQuotaInTx(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal) (*billing.OrgQuota, error) {
	subjects, err := loadSchoolSubjects(ctx, tx, principal.Actor, principal.Member)
	if err != nil {
		return nil, err
	}
	if err := schoolLibraryScope(ctx, tx, subjects, false); err != nil {
		return nil, err
	}
	organization := principal.Organization
	quota := &billing.OrgQuota{OrganizationID: organization.ID, Scope: "organization", QuotaPoints: organization.QuotaPoints, UsedPoints: organization.UsedPoints, Remaining: organization.QuotaPoints - organization.UsedPoints, StorageQuotaMB: organization.StorageQuota, Allocations: []billing.OrgQuotaAllocation{}}
	accounts, err := queryDomainRows[billing.Account](ctx, tx, `SELECT to_jsonb(a) FROM point_accounts a WHERE user_id=ANY($1::text[])`, nil, subjects)
	if err != nil {
		return nil, err
	}
	byID := map[string]billing.Account{}
	for _, account := range accounts {
		byID[account.UserID] = account
	}
	if principal.Member != nil {
		balance := byID[principal.Actor.UserID].Balance
		quota.Scope, quota.QuotaPoints, quota.UsedPoints, quota.Remaining = "teacher", balance, 0, balance
	}
	users, err := queryDomainRows[identity.User](ctx, tx, `SELECT jsonb_build_object('id',id,'nickname',nickname,'role',role) FROM users WHERE id=ANY($1::text[]) AND organization_id=$2 ORDER BY id`, nil, subjects, organization.ID)
	if err != nil {
		return nil, err
	}
	for _, user := range users {
		if principal.Member != nil && (user.ID == principal.Actor.UserID || user.Role != identity.RoleStudent) {
			continue
		}
		account := byID[user.ID]
		quota.Allocations = append(quota.Allocations, billing.OrgQuotaAllocation{UserID: user.ID, Name: user.Nickname, Role: user.Role, Balance: account.Balance, Lifetime: account.LifetimeSpent})
	}
	return quota, nil
}

func orgQuotaReceipt(stored *orgadmin.StoredOperation) (*billing.OrgQuotaCommandReceipt, error) {
	if stored == nil || stored.Kind != "quota.allocate" || stored.Status != "succeeded" || stored.UserID == "" || stored.ResourceID != stored.UserID || stored.Points <= 0 {
		return nil, apperr.Conflict("原操作记录与积分分配不一致，请通过对应入口核对")
	}
	if len(stored.Result) == 0 {
		receipt := &billing.OrgQuotaCommandReceipt{SchemaVersion: 1, RequestKey: stored.RequestKey, OrganizationID: stored.OrganizationID, ActorID: stored.ActorID, Kind: stored.Kind, ResourceID: stored.ResourceID, UserID: stored.UserID, Points: stored.Points, Status: stored.Status, CreatedAt: stored.CreatedAt, Legacy: true}
		if err := billing.ValidateOrgQuotaCommandReceipt(*receipt); err != nil {
			return nil, apperr.Conflict("原操作记录与积分分配不一致，请通过对应入口核对")
		}
		return receipt, nil
	}
	var receipt billing.OrgQuotaCommandReceipt
	if err := json.Unmarshal(stored.Result, &receipt); err != nil {
		return nil, err
	}
	if receipt.SchemaVersion != 1 || receipt.RequestKey != stored.RequestKey || receipt.OrganizationID != stored.OrganizationID || receipt.ActorID != stored.ActorID || receipt.Kind != stored.Kind || receipt.ResourceID != stored.ResourceID || receipt.UserID != stored.UserID || receipt.Points != stored.Points || receipt.Status != stored.Status || !receipt.CreatedAt.Equal(stored.CreatedAt) {
		return nil, apperr.Conflict("原操作记录与积分分配不一致，请通过对应入口核对")
	}
	if err := billing.ValidateOrgQuotaCommandReceipt(receipt); err != nil {
		return nil, apperr.Conflict("原操作记录与积分分配不一致，请通过对应入口核对")
	}
	return &receipt, nil
}

func (s *StateStore) AllocateOrgPoints(ctx context.Context, actor identity.Actor, input billing.OrgAllocatePointsInput) (*billing.OrgQuotaCommandResult, error) {
	input, err := billing.NormalizeOrgAllocatePoints(input)
	if err != nil {
		return nil, err
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgCommandDigest(input)
	if err != nil {
		return nil, err
	}
	var result *billing.OrgQuotaCommandResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if err := requireOrgCommandProjection(ctx, tx); err != nil {
			return nil, err
		}
		principal, err := authorizeOrgCommand(ctx, tx, actor, "quota.write", true)
		if err != nil {
			return nil, err
		}
		actor = principal.Actor
		if original, err := readOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "quota.allocate", digest); err != nil {
			return nil, err
		} else if original != nil {
			receipt, err := orgQuotaReceipt(original)
			if err != nil {
				return nil, err
			}
			quota, err := loadOrgQuotaInTx(ctx, tx, principal)
			if err != nil {
				return nil, err
			}
			result = &billing.OrgQuotaCommandResult{Quota: *quota, Receipt: *receipt}
			return nil, nil
		}
		// Target membership and class responsibility gate first execution only.
		// A committed receipt remains recoverable after that relationship changes.
		target, err := loadOrgQuotaTarget(ctx, tx, principal, input.UserID, true)
		if err != nil {
			return nil, err
		}
		if _, err := readPointLedgerPosition(ctx, tx); err != nil {
			return nil, err
		}
		if principal.Member == nil {
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM organizations WHERE id=$1 FOR UPDATE`, actor.OrganizationID).Scan(&id); err != nil {
				return nil, err
			}
		}
		ids := []string{target.UserID}
		if principal.Member != nil {
			ids = append(ids, actor.UserID)
			if ids[0] > ids[1] {
				ids[0], ids[1] = ids[1], ids[0]
			}
		}
		accounts, exists := map[string]billing.Account{}, map[string]bool{}
		for _, id := range ids {
			account, present, err := loadOrgQuotaAccount(ctx, tx, actor.OrganizationID, id)
			if err != nil {
				return nil, err
			}
			accounts[id], exists[id] = account, present
		}
		var validity int
		if err := tx.QueryRow(ctx, `SELECT COALESCE((payload->>'pointsValidityDays')::integer,0) FROM site_settings WHERE id='site'`).Scan(&validity); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		now, err := orgCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		state := billing.OrgAllocationState{OrganizationID: actor.OrganizationID, QuotaPoints: principal.Organization.QuotaPoints, UsedPoints: principal.Organization.UsedPoints, MemberAccount: accounts[target.UserID], ValidityDays: validity}
		if principal.Member != nil {
			teacher := accounts[actor.UserID]
			state.TeacherAccount = &teacher
		}
		change, err := billing.PrepareOrgAllocation(state, input, billing.OrgAllocationRuntime{Now: now, GrantLedgerID: idgen.New("led"), DebitLedgerID: idgen.New("led"), TeacherExpireLedgerID: idgen.New("led"), LotID: idgen.New("lot")})
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		if change.Teacher != nil {
			patch, err := writeOrgQuotaAccount(ctx, tx, actor.OrganizationID, *change.Teacher, exists[actor.UserID])
			if err != nil {
				return nil, err
			}
			patches = append(patches, patch)
		} else {
			command, err := tx.Exec(ctx, `UPDATE organizations SET used_points=$2 WHERE id=$1`, actor.OrganizationID, change.UsedPoints)
			if err != nil || command.RowsAffected() != 1 {
				if err == nil {
					err = errors.New("institution quota pool no longer matches its locked row")
				}
				return nil, err
			}
			principal.Organization.UsedPoints = change.UsedPoints
			patches = append(patches, compatibilityPatch{Path: []string{"organizations", actor.OrganizationID}, Value: principal.Organization, CreateParent: true})
		}
		accountPatch, err := writeOrgQuotaAccount(ctx, tx, actor.OrganizationID, change.Member, exists[target.UserID])
		if err != nil {
			return nil, err
		}
		patches = append(patches, accountPatch)
		ledgerPatch, err := appendPointLedgerRows(ctx, tx, actor.OrganizationID, change.Ledger)
		if err != nil {
			return nil, err
		}
		patches = append(patches, ledgerPatch)
		title, body := "机构积分已到账", fmt.Sprintf("学校为你分配了 %d 积分：%s", input.Points, input.Reason)
		if change.Teacher != nil {
			title, body = "教师发放课堂积分", fmt.Sprintf("老师为你分配了 %d 积分：%s", input.Points, input.Reason)
		}
		notification := identity.Notification{ID: idgen.New("ntf"), UserID: target.UserID, Kind: "billing", Title: title, Body: body, Link: "/billing", CreatedAt: now}
		if _, err := tx.Exec(ctx, `INSERT INTO user_notifications(id,user_id,kind,title,body,link,is_read,created_at) VALUES($1,$2,$3,$4,$5,$6,false,$7)`, notification.ID, notification.UserID, notification.Kind, notification.Title, notification.Body, notification.Link, now); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"notifications", notification.ID}, Value: notification, CreateParent: true})
		if change.ExpiredTeacherPoints > 0 {
			expiredNotification := identity.Notification{ID: idgen.New("ntf"), UserID: actor.UserID, Kind: "billing", Title: "课堂积分已到期", Body: fmt.Sprintf("%d 积分已超过有效期并在本次分配前回收。", change.ExpiredTeacherPoints), Link: "/billing", CreatedAt: now}
			if _, err := tx.Exec(ctx, `INSERT INTO user_notifications(id,user_id,kind,title,body,link,is_read,created_at) VALUES($1,$2,$3,$4,$5,$6,false,$7)`, expiredNotification.ID, expiredNotification.UserID, expiredNotification.Kind, expiredNotification.Title, expiredNotification.Body, expiredNotification.Link, now); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"notifications", expiredNotification.ID}, Value: expiredNotification, CreateParent: true})
		}
		action, resourceType, resourceID := "org.quota.allocate", "organization", actor.OrganizationID
		before := map[string]any{"usedPoints": state.UsedPoints, "memberBalance": change.MemberBalanceBefore}
		after := map[string]any{"usedPoints": change.UsedPoints, "memberBalance": change.Member.Balance, "userId": target.UserID}
		summary := fmt.Sprintf("向 %s 分配 %d 积分：%s", target.Name, input.Points, input.Reason)
		if change.Teacher != nil {
			action, resourceType, resourceID = "org.quota.teacher_allocate", "member", target.UserID
			before = map[string]any{"teacherBalance": *change.TeacherBalanceBefore, "teacherExpired": change.ExpiredTeacherPoints}
			after = map[string]any{"teacherBalance": change.Teacher.Balance, "studentBalance": change.Member.Balance, "userId": target.UserID}
			summary = fmt.Sprintf("向 %s 分配 %d 积分：%s", target.UserID, input.Points, input.Reason)
		}
		auditPatch, err := orgCommandAudit(ctx, tx, actor, action, resourceType, resourceID, summary, before, after, now)
		if err != nil {
			return nil, err
		}
		patches = append(patches, auditPatch)
		quota, err := loadOrgQuotaInTx(ctx, tx, principal)
		if err != nil {
			return nil, err
		}
		memberBalance, remaining := change.Member.Balance, quota.Remaining
		receipt := billing.OrgQuotaCommandReceipt{SchemaVersion: 1, RequestKey: input.RequestKey, OrganizationID: actor.OrganizationID, ActorID: orgCommandSubject(actor), Kind: "quota.allocate", ResourceID: target.UserID, UserID: target.UserID, Points: input.Points, Scope: quota.Scope, Status: "succeeded", CreatedAt: now, MemberBalanceAfter: &memberBalance, RemainingAfter: &remaining}
		if change.Teacher != nil {
			balance := change.Teacher.Balance
			receipt.TeacherBalanceAfter = &balance
		} else {
			used := change.UsedPoints
			receipt.UsedPointsAfter = &used
		}
		if err := billing.ValidateOrgQuotaCommandReceipt(receipt); err != nil {
			return nil, err
		}
		if input.RequestKey != "" {
			receiptPatch, err := writeOrgCommandReceipt(ctx, tx, actor, input.RequestKey, "quota.allocate", digest, target.UserID, target.UserID, input.Points, now, receipt)
			if err != nil {
				return nil, err
			}
			patches = append(patches, receiptPatch)
		}
		result = &billing.OrgQuotaCommandResult{Quota: *quota, Receipt: receipt}
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) LoadOrgQuotaCommand(ctx context.Context, actor identity.Actor, key string) (*billing.OrgQuotaCommandReceipt, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	var result *billing.OrgQuotaCommandReceipt
	err = s.readSchool(ctx, actor, "quota.write", func(tx pgx.Tx, organization identity.Organization, admin identity.OrgAdmin, member *identity.OrgMember) error {
		principal := &orgCommandPrincipal{Actor: actor, Organization: organization, Principal: admin, Member: member}
		principal.Actor.Role, principal.Actor.DisplayName = admin.Role, admin.DisplayName
		stored, err := readOrgCommandReceipt(ctx, tx, principal.Actor, key, "", "")
		if err != nil || stored == nil {
			return err
		}
		if stored.Kind != "quota.allocate" {
			return apperr.Conflict("原请求用于其他机构操作，请通过对应入口核对")
		}
		result, err = orgQuotaReceipt(stored)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
