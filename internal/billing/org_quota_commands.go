package billing

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type OrgQuotaAllocation struct {
	UserID   string `json:"userId"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Balance  int64  `json:"balance"`
	Lifetime int64  `json:"lifetime"`
}

type OrgQuota struct {
	OrganizationID string               `json:"organizationId"`
	Scope          string               `json:"scope"`
	QuotaPoints    int64                `json:"quotaPoints"`
	UsedPoints     int64                `json:"usedPoints"`
	Remaining      int64                `json:"remaining"`
	StorageQuotaMB int64                `json:"storageQuotaMb"`
	Allocations    []OrgQuotaAllocation `json:"allocations"`
}

type OrgAllocatePointsInput struct {
	UserID     string `json:"userId"`
	Points     int64  `json:"points"`
	Reason     string `json:"reason"`
	RequestKey string `json:"requestKey,omitempty"`
}

// 余额事实只来自本次成功命令；旧回执没有这些字段时保留 nil。
type OrgQuotaCommandReceipt struct {
	SchemaVersion       int       `json:"schemaVersion"`
	RequestKey          string    `json:"requestKey"`
	OrganizationID      string    `json:"organizationId"`
	ActorID             string    `json:"actorId"`
	Kind                string    `json:"kind"`
	ResourceID          string    `json:"resourceId"`
	UserID              string    `json:"userId"`
	Points              int64     `json:"points"`
	Scope               string    `json:"scope,omitempty"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"createdAt"`
	MemberBalanceAfter  *int64    `json:"memberBalanceAfter,omitempty"`
	TeacherBalanceAfter *int64    `json:"teacherBalanceAfter,omitempty"`
	UsedPointsAfter     *int64    `json:"usedPointsAfter,omitempty"`
	RemainingAfter      *int64    `json:"remainingAfter,omitempty"`
	Legacy              bool      `json:"legacy,omitempty"`
}

type OrgQuotaCommandResult struct {
	Quota   OrgQuota               `json:"quota"`
	Receipt OrgQuotaCommandReceipt `json:"receipt"`
}

type OrgQuotaCommandRepository interface {
	AllocateOrgPoints(context.Context, identity.Actor, OrgAllocatePointsInput) (*OrgQuotaCommandResult, error)
	LoadOrgQuotaCommand(context.Context, identity.Actor, string) (*OrgQuotaCommandReceipt, error)
}

func ValidateOrgQuotaCommandReceipt(receipt OrgQuotaCommandReceipt) error {
	if receipt.Legacy {
		if receipt.Scope != "" || receipt.MemberBalanceAfter != nil || receipt.TeacherBalanceAfter != nil || receipt.UsedPointsAfter != nil || receipt.RemainingAfter != nil {
			return errors.New("legacy institution quota receipt contains balance facts")
		}
		return nil
	}
	if receipt.MemberBalanceAfter == nil || receipt.RemainingAfter == nil || *receipt.MemberBalanceAfter < 0 || *receipt.RemainingAfter < 0 {
		return errors.New("institution quota receipt is missing valid member or remaining balance")
	}
	switch receipt.Scope {
	case "organization":
		if receipt.UsedPointsAfter == nil || *receipt.UsedPointsAfter < 0 || receipt.TeacherBalanceAfter != nil {
			return errors.New("organization quota receipt has invalid pool balance facts")
		}
	case "teacher":
		if receipt.TeacherBalanceAfter == nil || *receipt.TeacherBalanceAfter < 0 || receipt.UsedPointsAfter != nil {
			return errors.New("teacher quota receipt has invalid teacher balance facts")
		}
	default:
		return errors.New("institution quota receipt has invalid scope")
	}
	return nil
}

type OrgAllocationState struct {
	OrganizationID string
	QuotaPoints    int64
	UsedPoints     int64
	MemberAccount  Account
	TeacherAccount *Account
	ValidityDays   int
}

type OrgAllocationRuntime struct {
	Now                   time.Time
	GrantLedgerID         string
	DebitLedgerID         string
	TeacherExpireLedgerID string
	LotID                 string
}

type OrgAllocationChanges struct {
	Member               Account
	Teacher              *Account
	UsedPoints           int64
	Ledger               []LedgerEntry
	MemberBalanceBefore  int64
	TeacherBalanceBefore *int64
	ExpiredTeacherPoints int64
}

func NormalizeOrgAllocatePoints(input OrgAllocatePointsInput) (OrgAllocatePointsInput, error) {
	if input.Points <= 0 || input.Points > 1_000_000_000 {
		return input, apperr.BadRequest("分配积分需为 1–1000000000")
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" || utf8.RuneCountInString(input.Reason) > 200 {
		return input, apperr.BadRequest("分配原因需为 1–200 字")
	}
	input.UserID, input.RequestKey = strings.TrimSpace(input.UserID), strings.TrimSpace(input.RequestKey)
	return input, nil
}

func PrepareOrgAllocation(state OrgAllocationState, input OrgAllocatePointsInput, runtime OrgAllocationRuntime) (*OrgAllocationChanges, error) {
	input, err := NormalizeOrgAllocatePoints(input)
	if err != nil {
		return nil, err
	}
	if state.OrganizationID == "" || input.UserID == "" || state.MemberAccount.UserID != input.UserID || runtime.Now.IsZero() || runtime.GrantLedgerID == "" || runtime.LotID == "" {
		return nil, apperr.Conflict("积分分配来源或目标无效")
	}
	member := copyAccount(state.MemberAccount)
	if member.Balance < 0 || member.Held < 0 || member.LifetimeEarned < 0 || member.LifetimeSpent < 0 || member.Balance > math.MaxInt64-input.Points || member.LifetimeEarned > math.MaxInt64-input.Points {
		return nil, apperr.Conflict("成员积分累计值已达到上限")
	}
	now := runtime.Now.UTC()
	change := &OrgAllocationChanges{Member: member, UsedPoints: state.UsedPoints, MemberBalanceBefore: member.Balance, Ledger: []LedgerEntry{}}
	scene, refID := "机构积分分配", state.OrganizationID
	if state.TeacherAccount != nil {
		teacher := copyAccount(*state.TeacherAccount)
		if teacher.UserID == "" || teacher.UserID == input.UserID || runtime.DebitLedgerID == "" || runtime.DebitLedgerID == runtime.GrantLedgerID {
			return nil, apperr.Forbidden("教师只能向自己班级的学生分配积分")
		}
		if teacher.Balance < 0 || teacher.Held < 0 || teacher.LifetimeEarned < 0 || teacher.LifetimeSpent < 0 {
			return nil, apperr.Conflict("教师积分账户无效")
		}
		before := teacher.Balance
		change.TeacherBalanceBefore = &before
		change.ExpiredTeacherPoints = expireAvailableLots(&teacher, now)
		if change.ExpiredTeacherPoints > 0 {
			if runtime.TeacherExpireLedgerID == "" || runtime.TeacherExpireLedgerID == runtime.GrantLedgerID || runtime.TeacherExpireLedgerID == runtime.DebitLedgerID {
				return nil, errors.New("teacher expired point ledger identity is invalid")
			}
			change.Ledger = append(change.Ledger, LedgerEntry{ID: runtime.TeacherExpireLedgerID, UserID: teacher.UserID, Type: LedgerExpire, Amount: -change.ExpiredTeacherPoints, BalanceAfter: teacher.Balance, HeldAfter: teacher.Held, Scene: "教师课堂积分到期", Note: "分配前回收到期积分", CreatedAt: now})
		}
		if teacher.Balance < input.Points {
			return nil, apperr.InsufficientPoints("个人积分不足，请先核对当前余额")
		}
		teacher.Balance -= input.Points
		consumeLots(&teacher, input.Points)
		teacher.UpdatedAt = now
		refreshExpiry(&teacher, now)
		change.Teacher = &teacher
		change.Ledger = append(change.Ledger, LedgerEntry{ID: runtime.DebitLedgerID, UserID: teacher.UserID, Type: LedgerAdjust, Amount: -input.Points, BalanceAfter: teacher.Balance, HeldAfter: teacher.Held, Scene: "教师向学生分配积分", RefID: input.UserID, Note: input.Reason, CreatedAt: now})
		scene, refID = "教师课堂积分", teacher.UserID
	} else {
		if state.QuotaPoints < 0 || state.UsedPoints < 0 || input.Points > state.QuotaPoints-state.UsedPoints {
			return nil, apperr.Conflict("机构可用配额不足，请先核对当前余额")
		}
		change.UsedPoints += input.Points
	}
	change.Member.Balance += input.Points
	change.Member.LifetimeEarned += input.Points
	change.Member.UpdatedAt = now
	lot := PointLot{ID: runtime.LotID, Amount: input.Points, Remaining: input.Points, Source: scene, CreatedAt: now}
	if state.ValidityDays > 0 {
		expires := now.AddDate(0, 0, state.ValidityDays)
		lot.ExpiresAt = &expires
	}
	change.Member.Lots = append(change.Member.Lots, lot)
	refreshExpiry(&change.Member, now)
	change.Ledger = append(change.Ledger, LedgerEntry{ID: runtime.GrantLedgerID, UserID: input.UserID, Type: LedgerGrant, Amount: input.Points, BalanceAfter: change.Member.Balance, HeldAfter: change.Member.Held, Scene: scene, RefID: refID, Note: input.Reason, ExpiresAt: lot.ExpiresAt, CreatedAt: now})
	return change, nil
}

func expireAvailableLots(account *Account, now time.Time) int64 {
	expired := int64(0)
	for _, lot := range account.Lots {
		if lot.Remaining <= 0 || lot.ExpiresAt == nil || lot.ExpiresAt.After(now) {
			continue
		}
		if lot.Remaining >= account.Balance-expired {
			expired = account.Balance
			break
		}
		expired += lot.Remaining
	}
	if expired == 0 {
		refreshExpiry(account, now)
		return 0
	}
	remaining := expired
	for index := range account.Lots {
		lot := &account.Lots[index]
		if remaining == 0 {
			break
		}
		if lot.Remaining <= 0 || lot.ExpiresAt == nil || lot.ExpiresAt.After(now) {
			continue
		}
		take := lot.Remaining
		if take > remaining {
			take = remaining
		}
		lot.Remaining -= take
		remaining -= take
	}
	account.Balance -= expired
	account.UpdatedAt = now
	refreshExpiry(account, now)
	return expired
}
