package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestModelChangeAtomicAndCapabilityRemovalProtected(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.providers["provider"] = &ai.Provider{ID: "provider"}
	s.models["model"] = &ai.ModelInfo{ID: "model", Name: "原名字", ProviderID: "provider", Enabled: true, Weight: 20, Capabilities: []string{ai.CapImage, ai.CapText}}
	before := copyValue(*s.models["model"])
	name := "新名字"
	bad := -1
	_, err := s.UpdateModel(actor, "model", ModelUpdateInput{Name: &name, Weight: &bad})
	adminStatus(t, err, http.StatusBadRequest)
	if !reflect.DeepEqual(before, *s.models["model"]) || len(s.audits) != 0 {
		t.Fatal("失败仍写入模型")
	}
	caps := []string{ai.CapImage}
	_, err = s.UpdateModel(actor, "model", ModelUpdateInput{Capabilities: &caps})
	adminStatus(t, err, http.StatusConflict)
	s.models["replacement"] = &ai.ModelInfo{ID: "replacement", ProviderID: "provider", Enabled: true, Capabilities: []string{ai.CapText}}
	if _, err = s.UpdateModel(actor, "model", ModelUpdateInput{Capabilities: &caps}); err != nil {
		t.Fatal(err)
	}
	if len(s.providers["provider"].Models) != 2 {
		t.Fatal("渠道模型映射未同步")
	}
}

func TestProviderEditDoesNotPretendHealthCheckOrResetCircuit(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	checked := time.Unix(1, 0)
	retry := time.Now().Add(time.Hour)
	s.providers["provider"] = &ai.Provider{ID: "provider", Status: "healthy", Capacity: 20, Priority: 1, CircuitState: "open", CircuitFailures: 3, LastCheckedAt: checked, CircuitRetryAt: &retry}
	value, err := s.UpdateProvider(actor, "provider", ProviderUpdateInput{Status: "healthy", Capacity: 30})
	if err != nil {
		t.Fatal(err)
	}
	if value.CircuitState != "open" || value.CircuitFailures != 3 || !value.LastCheckedAt.Equal(checked) {
		t.Fatal("普通编辑伪造健康结果或清空熔断")
	}
	value, err = s.UpdateProvider(actor, "provider", ProviderUpdateInput{ResetCircuit: true})
	if err != nil || value.CircuitState != "closed" {
		t.Fatal("显式重置未生效")
	}
}

func retryFixture(t *testing.T) (*Service, identity.Actor) {
	s, actor := adminAccountsFixture(t)
	s.cfg.ExternalWorker = true
	s.users["owner"] = &identity.User{ID: "owner", Status: identity.StatusActive}
	s.accounts["owner"] = &billing.Account{UserID: "owner", Balance: 100}
	s.pricing[ai.CapImage] = billing.PricingRule{Capability: ai.CapImage, Points: 10, MemberPoints: 10}
	s.jobsByID["old"] = &ai.Job{ID: "old", OwnerID: "owner", Capability: ai.CapImage, Status: ai.JobFailed, Input: map[string]any{"prompt": "测试生成"}}
	return s, actor
}
func retryRequest() AdminRetryInput {
	cost := int64(10)
	return AdminRetryInput{RequestKey: "request-unique-test", ExpectedCost: &cost, Reason: "修正后重试"}
}

func TestAdminRetryConcurrentRequestReservesPointsOnce(t *testing.T) {
	s, actor := retryFixture(t)
	request := retryRequest()
	var wg sync.WaitGroup
	ids := make(chan string, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job, err := s.RetryAdminJob(actor, "old", request)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- job.ID
		}()
	}
	wg.Wait()
	close(ids)
	id := ""
	for value := range ids {
		if id == "" {
			id = value
		}
		if id != value {
			t.Fatal("重复请求创建多份任务")
		}
	}
	if len(s.jobsByID) != 2 || s.accounts["owner"].Balance != 90 || s.accounts["owner"].Held != 10 || len(s.ledger) != 1 || len(s.audits) != 1 {
		t.Fatal("重复预扣或审计")
	}
	if s.ledger[0].RefID != id {
		t.Fatal("预扣账本没有关联实际任务")
	}
	s.jobsByID["other"] = &ai.Job{ID: "other", OwnerID: "owner", Capability: ai.CapImage, Status: ai.JobFailed}
	_, err := s.RetryAdminJob(actor, "other", request)
	adminStatus(t, err, http.StatusConflict)
}

func TestAdminRetryPriceChangeAndReadonlyCannotDebit(t *testing.T) {
	s, actor := retryFixture(t)
	s.admins["readonly"] = &identity.Admin{ID: "readonly", Role: "auditor", Status: identity.StatusActive}
	_, err := s.RetryAdminJob(identity.Actor{AdminID: "readonly", Role: "super_admin"}, "old", retryRequest())
	adminStatus(t, err, http.StatusForbidden)
	request := retryRequest()
	cost := int64(9)
	request.ExpectedCost = &cost
	_, err = s.RetryAdminJob(actor, "old", request)
	adminStatus(t, err, http.StatusConflict)
	if s.accounts["owner"].Balance != 100 || len(s.ledger) != 0 || len(s.jobsByID) != 1 {
		t.Fatal("拒绝重试仍扣费")
	}
}

func TestAdminRetryEstimateRespectsOwnerAndModelAvailability(t *testing.T) {
	s, actor := retryFixture(t)
	until := time.Now().Add(time.Hour)
	s.users["owner"].RateLimitedUntil = &until
	_, err := s.AdminRetryEstimate(actor, "old")
	adminStatus(t, err, http.StatusTooManyRequests)
	s.users["owner"].RateLimitedUntil = nil
	s.jobsByID["old"].Model = "disabled-model"
	s.models["disabled-model"] = &ai.ModelInfo{ID: "disabled-model", Enabled: false}
	_, err = s.AdminRetryEstimate(actor, "old")
	adminStatus(t, err, http.StatusConflict)
	_, err = s.RetryAdminJob(actor, "old", retryRequest())
	adminStatus(t, err, http.StatusConflict)
	if s.accounts["owner"].Balance != 100 {
		t.Fatal("不可用重试仍扣费")
	}
}

func TestRetrySnapshotFailureCanReplayWithoutSecondDebit(t *testing.T) {
	s, actor := retryFixture(t)
	request := retryRequest()
	created, err := s.RetryAdminJob(actor, "old", request)
	if err != nil {
		t.Fatal(err)
	}
	fail := true
	var snapshot persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, _ int, data []byte) error {
		if fail {
			return errors.New("storage unavailable")
		}
		return json.Unmarshal(data, &snapshot)
	}}
	s.MarkDirty()
	if err = s.Persist(context.Background()); err == nil {
		t.Fatal("故障未上报")
	}
	again, err := s.RetryAdminJob(actor, "old", request)
	if err != nil || again.ID != created.ID || s.accounts["owner"].Balance != 90 {
		t.Fatal("提交故障重试重复扣费")
	}
	fail = false
	if err = s.Persist(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.jobsByID = snapshot.JobsByID
	s.accounts = snapshot.Accounts
	again, err = s.RetryAdminJob(actor, "old", request)
	if err != nil || again.ID != created.ID {
		t.Fatal("快照未保存重试标识")
	}
}

func TestCancelRepeatsReleaseOnlyOnce(t *testing.T) {
	s, actor := retryFixture(t)
	created, err := s.RetryAdminJob(actor, "old", retryRequest())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err = s.AdminCancelJob(actor, created.ID, "测试取消"); err != nil {
			t.Fatal(err)
		}
	}
	if s.accounts["owner"].Balance != 100 || s.accounts["owner"].Held != 0 || len(s.ledger) != 2 {
		t.Fatal("重复取消重复退款")
	}
}

func TestAdminJobPaginationIncludesOlderThan200(t *testing.T) {
	s, _ := retryFixture(t)
	s.jobsByID = map[string]*ai.Job{}
	for i := 0; i < 235; i++ {
		id := fmt.Sprintf("job-%03d", i)
		s.jobsByID[id] = &ai.Job{ID: id, OwnerID: "owner", Capability: ai.CapText, CreatedAt: time.Unix(1, 0)}
	}
	page := s.AdminJobPage(AdminJobFilter{Page: 12, PageSize: 20})
	if page.Total != 235 || len(page.Items) != 15 || page.Items[0].ID != "job-014" {
		t.Fatal("历史任务分页不正确")
	}
	page = s.AdminJobPage(AdminJobFilter{Page: 999999999, PageSize: 20, Query: "job-000"})
	if page.Page != 1 || page.Total != 1 {
		t.Fatal("搜索或边界分页错误")
	}
}

func TestCatalogInvalidURLAndReadonlyPreserveOriginal(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.music["music"] = MusicOption{ID: "music", Title: "原音乐", Copyright: "原版权"}
	name, url := "新名称", "javascript:invalid"
	_, err := s.UpdateMusic(actor, "music", MusicUpdateInput{Title: &name, CopyrightFileURL: &url})
	adminStatus(t, err, http.StatusBadRequest)
	if s.music["music"].Title != "原音乐" {
		t.Fatal("无效目录修改留下部分结果")
	}
	s.admins["reader"] = &identity.Admin{ID: "reader", Status: identity.StatusActive, Role: "auditor"}
	_, err = s.UpdateMusic(identity.Actor{AdminID: "reader"}, "music", MusicUpdateInput{Title: &name})
	adminStatus(t, err, http.StatusForbidden)
}
