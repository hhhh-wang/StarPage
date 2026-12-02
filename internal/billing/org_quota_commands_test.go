package billing

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func orgQuotaTestRuntime() OrgAllocationRuntime {
	return OrgAllocationRuntime{Now: time.Date(2026, 1, 1, 0, 0, 0, 123456789, time.UTC), GrantLedgerID: "grant-row", DebitLedgerID: "debit-row", TeacherExpireLedgerID: "expire-row", LotID: "grant-lot"}
}

func TestOrgQuotaAllocationPreservesPoolAccountAndOriginalLotTimes(t *testing.T) {
	runtime := orgQuotaTestRuntime()
	oldTime := runtime.Now.Add(-time.Hour)
	oldExpiry := runtime.Now.Add(time.Hour)
	account := Account{UserID: "student", Balance: 8, Held: 3, LifetimeEarned: 11, LifetimeSpent: 2, UpdatedAt: oldTime, Lots: []PointLot{{ID: "original-lot", Amount: 11, Remaining: 11, ExpiresAt: &oldExpiry, Source: "原积分来源", CreatedAt: oldTime}}}
	state := OrgAllocationState{OrganizationID: "school", QuotaPoints: 100, UsedPoints: 30, MemberAccount: account, ValidityDays: 30}
	input := OrgAllocatePointsInput{UserID: " student ", Points: 20, Reason: " 课堂奖励 ", RequestKey: "quota-original"}
	change, err := PrepareOrgAllocation(state, input, runtime)
	if err != nil || change.Member.Balance != 28 || change.Member.Held != 3 || change.Member.LifetimeEarned != 31 || change.Member.LifetimeSpent != 2 || change.UsedPoints != 50 || change.Teacher != nil || len(change.Ledger) != 1 {
		t.Fatal("机构分配改变原账户语义", err)
	}
	if !reflect.DeepEqual(change.Member.Lots[0], account.Lots[0]) || !change.Member.Lots[1].ExpiresAt.Equal(runtime.Now.AddDate(0, 0, 30)) || change.Ledger[0].Scene != "机构积分分配" || change.Ledger[0].RefID != state.OrganizationID || change.Ledger[0].Note != "课堂奖励" {
		t.Fatal("机构分配改变旧批次或到账原字段")
	}
	change.Member.Lots[0].Remaining = 0
	if account.Lots[0].Remaining != 11 || account.Balance != 8 {
		t.Fatal("领域规则修改调用方原账户")
	}
}

func TestTeacherQuotaAllocationUsesAvailableFIFOAndKeepsHeldSpent(t *testing.T) {
	runtime := orgQuotaTestRuntime()
	early, later := runtime.Now.Add(time.Hour), runtime.Now.Add(2*time.Hour)
	teacher := Account{UserID: "teacher", Balance: 50, Held: 10, LifetimeEarned: 80, LifetimeSpent: 20, Lots: []PointLot{{ID: "later", Amount: 40, Remaining: 40, ExpiresAt: &later, CreatedAt: runtime.Now}, {ID: "early", Amount: 20, Remaining: 20, ExpiresAt: &early, CreatedAt: runtime.Now.Add(-time.Hour)}}}
	state := OrgAllocationState{OrganizationID: "school", QuotaPoints: 500, UsedPoints: 90, TeacherAccount: &teacher, MemberAccount: Account{UserID: "student", Balance: 2}, ValidityDays: 0}
	change, err := PrepareOrgAllocation(state, OrgAllocatePointsInput{UserID: "student", Points: 25, Reason: "教师课堂奖励"}, runtime)
	if err != nil || change.Teacher.Balance != 25 || change.Teacher.Held != 10 || change.Teacher.LifetimeEarned != 80 || change.Teacher.LifetimeSpent != 20 || change.UsedPoints != 90 || change.Member.Balance != 27 || len(change.Ledger) != 2 {
		t.Fatal("教师转移改变冻结、消耗或机构配额", err)
	}
	if len(change.Teacher.Lots) != 1 || change.Teacher.Lots[0].ID != "later" || change.Teacher.Lots[0].Remaining != 35 || !change.Teacher.Lots[0].ExpiresAt.Equal(later) || teacher.Lots[1].Remaining != 20 || change.Member.Lots[0].ExpiresAt != nil {
		t.Fatal("教师FIFO或旧批次时间发生变化")
	}
	if change.Ledger[0].Type != LedgerAdjust || change.Ledger[0].Amount != -25 || change.Ledger[0].Scene != "教师向学生分配积分" || change.Ledger[0].RefID != "student" || change.Ledger[1].Type != LedgerGrant || change.Ledger[1].Scene != "教师课堂积分" || change.Ledger[1].RefID != "teacher" {
		t.Fatal("教师双方账本偏离原流程")
	}
}

func TestTeacherQuotaAllocationExpiresBatchesBeforeDebit(t *testing.T) {
	runtime := orgQuotaTestRuntime()
	expired, valid, future := runtime.Now, runtime.Now.Add(time.Hour), runtime.Now.Add(2*time.Hour)
	teacher := Account{UserID: "teacher", Balance: 75, LifetimeEarned: 100, Lots: []PointLot{
		{ID: "expired", Amount: 30, Remaining: 30, ExpiresAt: &expired, CreatedAt: runtime.Now.Add(-2 * time.Hour)},
		{ID: "valid", Amount: 45, Remaining: 45, ExpiresAt: &valid, CreatedAt: runtime.Now.Add(-time.Hour)},
		{ID: "future", Amount: 25, Remaining: 25, ExpiresAt: &future, CreatedAt: runtime.Now},
	}}
	state := OrgAllocationState{OrganizationID: "school", TeacherAccount: &teacher, MemberAccount: Account{UserID: "student"}}
	change, err := PrepareOrgAllocation(state, OrgAllocatePointsInput{UserID: "student", Points: 20, Reason: "只扣有效批次"}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if change.ExpiredTeacherPoints != 30 || len(change.Ledger) != 3 || change.Ledger[0].Type != LedgerExpire || change.Ledger[0].Amount != -30 || change.Ledger[0].BalanceAfter != 45 || change.Ledger[1].Type != LedgerAdjust || change.Ledger[1].BalanceAfter != 25 {
		t.Fatal("教师转分没有先把到期批次写入账本再执行有效扣减", change)
	}
	if change.Teacher.Balance != 25 || len(change.Teacher.Lots) != 2 || change.Teacher.Lots[0].ID != "valid" || change.Teacher.Lots[0].Remaining != 25 || change.Teacher.Lots[1].ID != "future" || change.Teacher.Lots[1].Remaining != 25 {
		t.Fatal("教师转分错误消费了到期或后续批次", change.Teacher)
	}
	if student := change.Member; student.Balance != 20 || student.LifetimeEarned != 20 {
		t.Fatal("教师有效批次没有完整转给学生", student)
	}

	onlyExpired := Account{UserID: "teacher", Balance: 5, Lots: []PointLot{{ID: "expired", Amount: 5, Remaining: 5, ExpiresAt: &expired}}}
	_, err = PrepareOrgAllocation(OrgAllocationState{OrganizationID: "school", TeacherAccount: &onlyExpired, MemberAccount: Account{UserID: "student"}}, OrgAllocatePointsInput{UserID: "student", Points: 1, Reason: "已过期不可用"}, runtime)
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 402 {
		t.Fatal("仅含到期积分的教师仍可转分", err)
	}
}

func TestOrgQuotaAllocationFailureReturnsNoChanges(t *testing.T) {
	state := OrgAllocationState{OrganizationID: "school", QuotaPoints: 10, MemberAccount: Account{UserID: "student"}}
	for _, row := range []struct {
		state  OrgAllocationState
		points int64
		status int
	}{
		{state, 11, 409},
		{OrgAllocationState{OrganizationID: "school", MemberAccount: Account{UserID: "student", Balance: math.MaxInt64}}, 1, 409},
		{OrgAllocationState{OrganizationID: "school", MemberAccount: Account{UserID: "student", LifetimeEarned: math.MaxInt64}}, 1, 409},
		{OrgAllocationState{OrganizationID: "school", MemberAccount: Account{UserID: "student"}, TeacherAccount: &Account{UserID: "teacher", Balance: 4, Held: 100}}, 5, 402},
	} {
		original := copyAccount(row.state.MemberAccount)
		change, err := PrepareOrgAllocation(row.state, OrgAllocatePointsInput{UserID: "student", Points: row.points, Reason: "核对失败"}, orgQuotaTestRuntime())
		var business *apperr.Error
		if change != nil || !errors.As(err, &business) || business.Status != row.status || !reflect.DeepEqual(original, row.state.MemberAccount) {
			t.Fatal("失败分配产生部分账户候选")
		}
	}
}

func TestOrgQuotaInputKeepsOriginalRangeAndReasonRules(t *testing.T) {
	for _, input := range []OrgAllocatePointsInput{{Points: 0, Reason: "原因"}, {Points: 1_000_000_001, Reason: "原因"}, {Points: 1, Reason: " "}, {Points: 1, Reason: strings.Repeat("字", 201)}} {
		if _, err := NormalizeOrgAllocatePoints(input); err == nil {
			t.Fatal("积分或原因越界仍被接受")
		}
	}
	input, err := NormalizeOrgAllocatePoints(OrgAllocatePointsInput{UserID: " student ", Points: 1_000_000_000, Reason: " 原原因 ", RequestKey: " original-key "})
	if err != nil || input.UserID != "student" || input.Reason != "原原因" || input.RequestKey != "original-key" {
		t.Fatal("规范化改变原字段语义", err)
	}
}

func TestOrgQuotaReceiptShapeSeparatesLegacyOrganizationAndTeacherFacts(t *testing.T) {
	member, remaining, used, teacher := int64(28), int64(50), int64(50), int64(25)
	for _, receipt := range []OrgQuotaCommandReceipt{
		{Legacy: true},
		{Scope: "organization", MemberBalanceAfter: &member, RemainingAfter: &remaining, UsedPointsAfter: &used},
		{Scope: "teacher", MemberBalanceAfter: &member, RemainingAfter: &remaining, TeacherBalanceAfter: &teacher},
	} {
		if err := ValidateOrgQuotaCommandReceipt(receipt); err != nil {
			t.Fatal("有效积分回执形状被拒绝", receipt, err)
		}
	}
	zero := int64(0)
	for _, receipt := range []OrgQuotaCommandReceipt{
		{Legacy: true, MemberBalanceAfter: &member},
		{Scope: "organization", MemberBalanceAfter: &member, RemainingAfter: &remaining},
		{Scope: "organization", MemberBalanceAfter: &member, RemainingAfter: &remaining, UsedPointsAfter: &used, TeacherBalanceAfter: &teacher},
		{Scope: "teacher", MemberBalanceAfter: &member, RemainingAfter: &remaining},
		{Scope: "teacher", MemberBalanceAfter: &member, RemainingAfter: &remaining, TeacherBalanceAfter: &teacher, UsedPointsAfter: &used},
		{Scope: "teacher", MemberBalanceAfter: &member, RemainingAfter: &remaining, TeacherBalanceAfter: &teacher, UsedPointsAfter: &zero},
		{Scope: "unknown", MemberBalanceAfter: &member, RemainingAfter: &remaining},
	} {
		if err := ValidateOrgQuotaCommandReceipt(receipt); err == nil {
			t.Fatal("互斥或 legacy 积分回执被错误接受", receipt)
		}
	}
}
