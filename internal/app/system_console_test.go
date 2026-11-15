package app

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func systemConsoleFixture() (*Service, identity.Actor) {
	s := editorialServiceFixture()
	s.ctx = context.Background()
	s.cfg = config.Config{Environment: "test"}
	s.settings = defaultSiteSettings()
	s.plans = map[string]*billing.Plan{"education": {ID: "education", Name: "机构套餐", Period: "年", Enabled: true}, "other-plan": {ID: "other-plan", Name: "另一套餐", Period: "月", Enabled: true}}
	s.organizations = map[string]*identity.Organization{"org-test": {ID: "org-test", Code: "ORGTEST", Name: "测试机构", Status: identity.StatusActive, QuotaPoints: 100, UsedPoints: 80, StorageQuota: 100, UpdatedAt: time.Unix(5, 0)}}
	s.orgAdmins = map[string]*identity.OrgAdmin{}
	s.orgCredentials = map[string]credential{}
	s.featureFlags = map[string]*admin.FeatureFlag{"test-flag": {Key: "test-flag", Enabled: true, Scope: "global", Rollout: 25, UpdatedAt: time.Unix(5, 0)}}
	s.exportJobs = map[string]*admin.ExportJob{}
	s.artifacts = map[string]*artifactRecord{}
	s.broadcasts = nil
	s.notificationTemplates = map[string]*NotificationTemplate{}
	s.admins["reader-test"] = &identity.Admin{ID: "reader-test", Role: "reviewer", Status: identity.StatusActive}
	return s, identity.Actor{AdminID: "judge-test", DisplayName: "旧名字", Role: "reviewer"}
}

func TestSystemSettingsPermissionsVersionsCopiesAndFullValidation(t *testing.T) {
	s, actor := systemConsoleFixture()
	before := s.Settings()
	request := SiteSettingsInput{SiteSettings: before}
	request.SiteName = "修改后的站点"
	_, err := s.SaveSettings(identity.Actor{AdminID: "reader-test", Role: "super_admin"}, request)
	editorialAssertStatus(t, err, 403)
	tooLong := request
	tooLong.MaintenanceNotice = strings.Repeat("星", 201)
	_, err = s.SaveSettings(actor, tooLong)
	editorialAssertStatus(t, err, 400)
	badEmail := request
	badEmail.SupportEmail = "姓名 <operator@example.invalid>"
	_, err = s.SaveSettings(actor, badEmail)
	editorialAssertStatus(t, err, 400)
	if !reflect.DeepEqual(before, s.Settings()) {
		t.Fatal("无效配置产生部分修改")
	}
	version := before.UpdatedAt
	request.ExpectedUpdatedAt = &version
	result, err := s.SaveSettings(actor, request)
	if err != nil || result.UpdatedBy != "当前管理员" || !result.UpdatedAt.After(version) {
		t.Fatalf("未保存当前操作者或更新时间：%v", err)
	}
	result.PaymentMethods[0] = "调用方改写"
	read := s.Settings()
	read.ShareChannels[0] = "调用方改写"
	if s.settings.PaymentMethods[0] == "调用方改写" || s.settings.ShareChannels[0] == "调用方改写" {
		t.Fatal("配置返回切片共享")
	}
	_, err = s.SaveSettings(actor, request)
	editorialAssertStatus(t, err, 409)
	s.admins[actor.AdminID].Status = identity.StatusDisabled
	_, err = s.UpdateSettings(actor, request.SiteSettings)
	editorialAssertStatus(t, err, 403)
}

func TestSystemFlagsPreserveZeroAndDisabledRolloutVersionAndTargets(t *testing.T) {
	s, actor := systemConsoleFixture()
	version := s.featureFlags["test-flag"].UpdatedAt
	result, err := s.UpdateFeatureFlag(actor, "test-flag", FeatureFlagInput{Enabled: true, Scope: "global", Rollout: 0, ExpectedUpdatedAt: &version})
	if err != nil || result.Rollout != 0 || s.FeatureEnabled("test-flag", "owner-test") {
		t.Fatalf("零灰度被默默改成全量：%v", err)
	}
	_, err = s.UpdateFeatureFlag(actor, "test-flag", FeatureFlagInput{Enabled: true, Scope: "global", Rollout: 40, ExpectedUpdatedAt: &version})
	editorialAssertStatus(t, err, 409)
	result, err = s.UpdateFeatureFlag(actor, "test-flag", FeatureFlagInput{Enabled: false, Scope: "global", Rollout: 40})
	if err != nil || result.Rollout != 40 || s.FeatureEnabled("test-flag", "owner-test") {
		t.Fatal("关闭开关清空了下次恢复的灰度配置")
	}
	before := copyValue(*s.featureFlags["test-flag"])
	_, err = s.UpdateFeatureFlag(actor, "test-flag", FeatureFlagInput{Enabled: true, Scope: "tenants", Rollout: 100, TenantIDs: []string{"missing-org"}})
	editorialAssertStatus(t, err, 400)
	if !reflect.DeepEqual(before, *s.featureFlags["test-flag"]) {
		t.Fatal("目标错误部分修改了开关")
	}
	result, err = s.UpdateFeatureFlag(actor, "test-flag", FeatureFlagInput{Enabled: true, Scope: "tenants", Rollout: 100, TenantIDs: []string{"org-test"}})
	if err != nil {
		t.Fatal(err)
	}
	result.TenantIDs[0] = "changed"
	if s.featureFlags["test-flag"].TenantIDs[0] != "org-test" {
		t.Fatal("开关响应共享租户切片")
	}
	_, err = s.UpdateFeatureFlag(identity.Actor{AdminID: "reader-test"}, "test-flag", FeatureFlagInput{})
	editorialAssertStatus(t, err, 403)
}

func TestSystemOrganizationWholeUpdatePlanExpiryUnbindAndVersion(t *testing.T) {
	s, actor := systemConsoleFixture()
	expiry := time.Now().UTC().Add(10 * 24 * time.Hour)
	s.organizations["org-test"].PlanID, s.organizations["org-test"].PlanName, s.organizations["org-test"].PlanExpiresAt = "education", "机构套餐", &expiry
	before := copyValue(*s.organizations["org-test"])
	disabled, lowQuota := identity.StatusDisabled, int64(79)
	_, err := s.UpdateAdminOrganization(actor, "org-test", AdminOrganizationPatch{Status: &disabled, QuotaPoints: &lowQuota})
	editorialAssertStatus(t, err, 409)
	if !reflect.DeepEqual(before, *s.organizations["org-test"]) {
		t.Fatal("额度校验失败仍停用了机构")
	}
	planID, quota := "education", int64(200)
	version := before.UpdatedAt
	result, err := s.UpdateAdminOrganization(actor, "org-test", AdminOrganizationPatch{PlanID: &planID, QuotaPoints: &quota, ExpectedUpdatedAt: &version})
	if err != nil || !result.PlanExpiresAt.Equal(expiry) {
		t.Fatalf("同套餐保存意外续期：%v", err)
	}
	_, err = s.UpdateAdminOrganization(actor, "org-test", AdminOrganizationPatch{ExpectedUpdatedAt: &version})
	editorialAssertStatus(t, err, 409)
	planID = ""
	result, err = s.UpdateAdminOrganization(actor, "org-test", AdminOrganizationPatch{PlanID: &planID})
	if err != nil || result.PlanID != "" || result.PlanName != "" || result.PlanExpiresAt != nil {
		t.Fatalf("空套餐未真正解绑：%v", err)
	}
	_, err = s.UpdateAdminOrganization(identity.Actor{AdminID: "reader-test", Role: "super_admin"}, "org-test", AdminOrganizationPatch{Status: &disabled})
	editorialAssertStatus(t, err, 403)
}

func TestSystemOrganizationCreateValidatesBeforeAccountsAndRedactsPasswords(t *testing.T) {
	s, actor := systemConsoleFixture()
	input := AdminOrganizationInput{Name: "新机构", Code: "new_org", AdminUsername: "new_owner", AdminPassword: strings.Repeat("x", 12), QuotaPoints: 20, StorageQuotaMB: 100}
	bad := input
	bad.Contact = strings.Repeat("星", 31)
	_, err := s.CreateAdminOrganization(actor, bad)
	editorialAssertStatus(t, err, 400)
	if len(s.orgAdmins) != 0 || len(s.orgCredentials) != 0 || len(s.organizations) != 1 {
		t.Fatal("无效机构请求生成了部分账号")
	}
	result, err := s.CreateAdminOrganization(actor, input)
	if err != nil || result.Code != "NEW_ORG" || result.UpdatedAt.IsZero() || result.PlanID != "" {
		t.Fatalf("有效机构创建结果不完整：%v", err)
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), input.AdminPassword) || strings.Contains(string(encoded), "password") {
		t.Fatal("机构响应泄露账号凭据")
	}
	_, err = s.CreateAdminOrganization(actor, input)
	editorialAssertStatus(t, err, 409)
	if len(s.orgAdmins) != 1 || len(s.orgCredentials) != 1 {
		t.Fatal("重复开通创建第二个账号")
	}
}

func TestSystemExportIdempotencyAndCurrentPermissions(t *testing.T) {
	s, actor := systemConsoleFixture()
	key := "export-request-test-key"
	var wg sync.WaitGroup
	ids := make(chan string, 12)
	errors := make(chan error, 12)
	for index := 0; index < 12; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job, err := s.CreateAdminExportJob(actor, "users", key)
			if err != nil {
				errors <- err
				return
			}
			ids <- job.ID
		}()
	}
	wg.Wait()
	s.background.Wait()
	close(ids)
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	var id string
	for candidate := range ids {
		if id != "" && candidate != id {
			t.Fatal("同一请求创建多个导出任务")
		}
		id = candidate
	}
	if len(s.exportJobs) != 1 {
		t.Fatal("并发导出未去重")
	}
	_, err := s.CreateAdminExportJob(actor, "orders", key)
	editorialAssertStatus(t, err, 409)
	job, err := s.AdminExportJob(actor, id)
	if err != nil || job.Status != "succeeded" {
		t.Fatalf("导出未完成：%v", err)
	}
	artifact, body, err := s.AdminExportJobArtifact(actor, id)
	if err != nil || artifact.Size != int64(len(body)) {
		t.Fatalf("导出文件不完整：%v", err)
	}
	s.artifacts[job.ArtifactID].ExpiresAt = time.Now().Add(-time.Second)
	_, _, err = s.AdminExportJobArtifact(actor, id)
	editorialAssertStatus(t, err, 404)
	s.admins[actor.AdminID].Status = identity.StatusDisabled
	_, err = s.AdminExportJob(actor, id)
	editorialAssertStatus(t, err, 403)
	_, err = s.AdminDataExport(actor)
	editorialAssertStatus(t, err, 403)
	_, _, err = s.AdminExportCSV(actor, "users")
	editorialAssertStatus(t, err, 403)
}

func TestSystemNotificationsAudienceRequestReplayAndSafeLinks(t *testing.T) {
	s, actor := systemConsoleFixture()
	now, old := time.Now().UTC().Add(-time.Minute), time.Now().UTC().Add(-40*24*time.Hour)
	s.users = map[string]*identity.User{
		"recent":   {ID: "recent", Status: identity.StatusActive, LastLoginAt: &now},
		"old":      {ID: "old", Status: identity.StatusActive, LastLoginAt: &old},
		"disabled": {ID: "disabled", Status: identity.StatusDisabled, LastLoginAt: &now},
	}
	input := NotificationBroadcastInput{Title: "测试通知", Body: "测试正文", Audience: "active", RequestKey: "notification-request-test"}
	result, err := s.BroadcastNotification(actor, input)
	if err != nil || result.Recipients != 1 || result.CreatedBy != "当前管理员" {
		t.Fatalf("活跃对象或当前操作者不正确：%v", err)
	}
	replayed, err := s.BroadcastNotification(actor, input)
	if err != nil || replayed.ID != result.ID || len(s.broadcasts) != 1 {
		t.Fatal("相同通知请求重复发送")
	}
	input.Body = "不同正文"
	_, err = s.BroadcastNotification(actor, input)
	editorialAssertStatus(t, err, 409)
	input.RequestKey, input.Link = "", "//external.invalid"
	_, err = s.BroadcastNotification(actor, input)
	editorialAssertStatus(t, err, 400)
	input.Link, input.Audience, input.UserIDs = "", "selected", []string{"disabled"}
	_, err = s.BroadcastNotification(actor, input)
	editorialAssertStatus(t, err, 400)
	if len(s.broadcasts) != 1 {
		t.Fatal("无效通知留下发送记录")
	}
}

func TestSystemScheduledNotificationsCancelTemplatesAndFailurePersist(t *testing.T) {
	s, actor := systemConsoleFixture()
	input := NotificationTemplateInput{Name: "模板", Title: "标题", Body: "正文"}
	template, err := s.UpsertNotificationTemplate(actor, "", input)
	if err != nil {
		t.Fatal(err)
	}
	version := template.UpdatedAt.Add(time.Nanosecond)
	input.ExpectedUpdatedAt = &version
	_, err = s.UpsertNotificationTemplate(actor, template.ID, input)
	editorialAssertStatus(t, err, 409)
	s.users = map[string]*identity.User{"selected-test": {ID: "selected-test", Status: identity.StatusActive}}
	future := time.Now().UTC().Add(time.Hour)
	broadcast, err := s.BroadcastNotification(actor, NotificationBroadcastInput{TemplateID: template.ID, Audience: "selected", UserIDs: []string{"selected-test"}, ScheduledAt: future.Format(time.RFC3339Nano)})
	if err != nil || broadcast.Status != "scheduled" || broadcast.Title != template.Title {
		t.Fatalf("模板排期未保存：%v", err)
	}
	version = broadcast.UpdatedAt.Add(time.Nanosecond)
	_, err = s.CancelBroadcastVersion(actor, broadcast.ID, "取消原因", &version)
	editorialAssertStatus(t, err, 409)
	version = broadcast.UpdatedAt
	canceled, err := s.CancelBroadcastVersion(actor, broadcast.ID, "取消原因", &version)
	if err != nil || canceled.Status != "canceled" {
		t.Fatal("定时通知未取消")
	}
	audits := len(s.audits)
	_, err = s.CancelBroadcast(actor, broadcast.ID, "取消原因")
	if err != nil || len(s.audits) != audits {
		t.Fatal("重复取消新增审计")
	}
	broadcast, err = s.BroadcastNotification(actor, NotificationBroadcastInput{Title: "到点通知", Body: "正文", Audience: "selected", UserIDs: []string{"selected-test"}, ScheduledAt: future.Format(time.RFC3339Nano)})
	if err != nil {
		t.Fatal(err)
	}
	s.users["selected-test"].Status = identity.StatusDisabled
	if s.deliverScheduledBroadcasts(future.Add(time.Minute)) != 0 || s.findBroadcastLocked(broadcast.ID).Status != "failed" || s.findBroadcastLocked(broadcast.ID).Error == "" {
		t.Fatal("到点没有有效对象却没有失败状态")
	}
	_, err = s.BroadcastNotification(identity.Actor{AdminID: "reader-test"}, NotificationBroadcastInput{Title: "越权", Body: "正文"})
	editorialAssertStatus(t, err, 403)
	_, err = s.UpsertNotificationTemplate(actor, "", NotificationTemplateInput{Name: "坏模板", Title: "标题", Body: "正文", Link: "//external.invalid"})
	editorialAssertStatus(t, err, 400)
	wrongTemplateVersion := template.UpdatedAt.Add(time.Nanosecond)
	if err = s.DeleteNotificationTemplateVersion(actor, template.ID, &wrongTemplateVersion); err == nil {
		t.Fatal("模板删除没有条件版本保护")
	}
}
