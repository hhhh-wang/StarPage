package app

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func consoleActor() identity.Actor {
	return identity.Actor{AdminID: "operator-test", Role: "operator", DisplayName: "测试操作员", RequestID: "request-test"}
}

func TestUserStatusRequiresReasonAndRevokesExistingSessions(t *testing.T) {
	s := profileServiceFixture()
	s.sessionsByID["session-test"] = &identity.SessionRecord{UserID: "owner-test", AccessJTI: "access-test", RefreshJTI: "refresh-test", ExpiresAt: time.Now().Add(time.Hour)}
	if _, err := s.AdminUpdateUserStatus(consoleActor(), "owner-test", "disabled", ""); err == nil || s.users["owner-test"].Status != "active" {
		t.Fatal("空原因仍改变账号")
	}
	if _, err := s.AdminUpdateUserStatus(consoleActor(), "owner-test", "disabled", "复核停用"); err != nil {
		t.Fatal(err)
	}
	if s.sessionsByID["session-test"].RevokedAt == nil || len(s.revokedTokens) != 2 {
		t.Fatal("停用未撤销旧令牌")
	}
	if _, err := s.AdminUpdateUserStatus(consoleActor(), "owner-test", "active", "复核恢复"); err != nil || len(s.revokedTokens) != 2 {
		t.Fatal("恢复账号复活了旧会话")
	}
	deleted := time.Now()
	s.users["owner-test"].DeletedAt = &deleted
	if _, err := s.AdminUpdateUserStatus(consoleActor(), "owner-test", "active", "尝试恢复"); err == nil {
		t.Fatal("已注销用户仍可恢复")
	}
}

func TestUserActionsRejectUnauthorizedActorAndInvalidInput(t *testing.T) {
	s := profileServiceFixture()
	actor := identity.Actor{AdminID: "reader", Role: "auditor"}
	if _, err := s.AdminRateLimitUser(actor, "owner-test", AdminRateLimitInput{Minutes: 60, Reason: "测试"}); err == nil {
		t.Fatal("只读角色限制了用户")
	}
	if _, err := s.AdminRevokeUserSessions(actor, "owner-test", "测试"); err == nil {
		t.Fatal("只读角色撤销了会话")
	}
	if _, err := s.AdjustPoints(actor, "owner-test", 10, "测试"); err == nil {
		t.Fatal("只读角色调整了积分")
	}
	if _, err := s.AdminRateLimitUser(consoleActor(), "owner-test", AdminRateLimitInput{Minutes: 43201, Reason: "测试"}); err == nil || s.users["owner-test"].RateLimitedUntil != nil {
		t.Fatal("超限时长写入")
	}
}

func TestPointsAdjustmentAuditsAndRejectsOverflowBeforeMutation(t *testing.T) {
	s := profileServiceFixture()
	if _, err := s.AdjustPoints(consoleActor(), "owner-test", -1, "测试扣减"); err == nil || len(s.accounts) != 0 || len(s.ledger) != 0 {
		t.Fatal("无余额失败却创建了状态")
	}
	if _, err := s.AdjustPoints(consoleActor(), "owner-test", 10, ""); err == nil {
		t.Fatal("无原因调整积分")
	}
	if _, err := s.AdjustPoints(consoleActor(), "owner-test", 10, "测试增加"); err != nil {
		t.Fatal(err)
	}
	if s.accounts["owner-test"].Balance != 10 || len(s.audits) != 1 || len(s.ledger) != 1 {
		t.Fatal("调整缺少账本或审计")
	}
	audit := s.audits[0]
	if audit.Action != "admin.user.points.adjust" || audit.ActorID != consoleActor().AdminID || audit.RequestID != "request-test" {
		t.Fatal("审计未包含操作者和请求")
	}
	before := s.accounts["owner-test"].Balance
	for _, amount := range []int64{math.MaxInt64, math.MinInt64} {
		if _, err := s.AdjustPoints(consoleActor(), "owner-test", amount, "越界测试"); err == nil {
			t.Fatal("越界数值通过")
		}
	}
	if s.accounts["owner-test"].Balance != before || len(s.ledger) != 1 || len(s.audits) != 1 {
		t.Fatal("失败调整有部分副作用")
	}
}

func TestAdminBatchPreservesPerAccountFailures(t *testing.T) {
	s := profileServiceFixture()
	result, err := s.AdminBatchUpdateUserStatus(consoleActor(), AdminUserBatchStatusInput{UserIDs: []string{"owner-test", "missing", "owner-test"}, Status: "disabled", Reason: "批量复核"})
	if err != nil || result.Requested != 2 || result.Succeeded != 1 || result.Failed != 1 || len(result.Errors) != 1 {
		t.Fatalf("批量结果错误：%v", err)
	}
}

func TestAdminDashboardCountsTerminalJobsAndConsistentRevenue(t *testing.T) {
	s := billingServiceFixture()
	now := time.Now().UTC()
	s.jobsByID = map[string]*ai.Job{}
	for _, status := range []string{ai.JobSucceeded, ai.JobFailed, ai.JobQueued, ai.JobRunning, ai.JobCanceled} {
		s.jobsByID[status] = &ai.Job{Status: status, CreatedAt: now}
	}
	s.orders["paid"] = &billing.Order{Status: billing.OrderPaid, AmountCents: 1234, PaidAt: &now}
	s.orders["refunded"] = &billing.Order{Status: billing.OrderRefunded, AmountCents: 5000, PaidAt: &now}
	s.ledger = []*billing.LedgerEntry{{Type: billing.LedgerSettle, Amount: -20}, {Type: billing.LedgerReserve, Amount: -20}}
	result, err := s.AdminDashboard()
	if err != nil {
		t.Fatal(err)
	}
	if result.SucceededJobs != 1 || result.FailedJobs != 1 || result.RunningJobs != 1 || result.QueuedJobs != 1 || result.CanceledJobs != 1 || result.Jobs != 5 {
		t.Fatal("终态统计不准确")
	}
	if result.PointsSpent != 20 || result.RevenueCents != 1234 || result.Trend[len(result.Trend)-1].Revenue != 1234 {
		t.Fatal("消耗符号或收入范围不一致")
	}
}

func TestAdminLoginCaseVariantsShareFailureBucket(t *testing.T) {
	s := profileServiceFixture()
	s.loginFailures = map[string]loginFailure{}
	for _, username := range []string{"TEST", "test", "Test", "tEst", "teST"} {
		_, _ = s.AdminLogin(AdminLoginInput{Username: username})
	}
	_, err := s.AdminLogin(AdminLoginInput{Username: "TEST"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Status != http.StatusForbidden || len(s.loginFailures) != 1 {
		t.Fatal("大小写绕过了失败锁定")
	}
}

func TestAdminUserViewsConcurrentWithAccountChanges(t *testing.T) {
	s := profileServiceFixture()
	s.accounts["owner-test"] = &billing.Account{UserID: "owner-test", Lots: []billing.PointLot{{Remaining: 0}, {Remaining: 1}}}
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 8; j++ {
				s.AdminUsers(strings.TrimSpace(" "), "all")
				if _, err := s.AdminUser("owner-test"); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	group.Wait()
}
