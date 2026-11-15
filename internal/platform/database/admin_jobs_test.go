package database

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestAdminJobRepositoryPreservesExactOrderAndOwnRetryRequests(t *testing.T) {
	store, connection, body := openDirectoryFixture(t)
	ctx := context.Background()
	admins := body["admins"].(map[string]*identity.Admin)
	peer := *admins["admin"]
	peer.ID, peer.Username, peer.Role = "peer-admin", "peer-job-operator", "operator"
	admins[peer.ID] = &peer
	body["adminCredentials"].(map[string]any)[peer.ID] = body["adminCredentials"].(map[string]any)["admin"]
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	jobs := map[string]*ai.Job{}
	for i := 0; i < 205; i++ {
		id := fmt.Sprintf("history-job-%03d", i)
		jobs[id] = &ai.Job{ID: id, OwnerID: "owner", Capability: ai.CapImage, Status: ai.JobQueued, Input: map[string]any{}, CreatedAt: base.Add(-time.Duration(i+1) * time.Second)}
	}
	jobs["time-z"] = &ai.Job{ID: "time-z", OwnerID: "owner", Capability: ai.CapImage, Status: ai.JobQueued, Input: map[string]any{}, CreatedAt: base.Add(100 * time.Nanosecond), RetryOf: "history-job-000", RetryRequestKey: "shared-retry-key", RetryAdminID: "admin"}
	jobs["time-a"] = &ai.Job{ID: "time-a", OwnerID: "owner", Capability: ai.CapImage, Status: ai.JobQueued, Input: map[string]any{}, CreatedAt: base.Add(800 * time.Nanosecond), RetryOf: "history-job-000", RetryRequestKey: "shared-retry-key", RetryAdminID: peer.ID}
	body["jobsById"] = jobs
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	actor := identity.Actor{AdminID: "admin", Role: "operator", TokenID: "admin-session-access"}
	page, err := store.LoadAdminJobPage(ctx, actor, ai.AdministrationJobQuery{Page: 1, PageSize: 1})
	if err != nil || page.Total != 207 || len(page.Items) != 1 || page.Items[0].ID != "time-a" || !page.Items[0].CreatedAt.Equal(jobs["time-a"].CreatedAt) {
		t.Fatal("平台任务分页丢失原纳秒顺序或完整总数", page, err)
	}
	page, err = store.LoadAdminJobPage(ctx, actor, ai.AdministrationJobQuery{Page: 999999999, PageSize: 60})
	if err != nil || page.Page != 4 || len(page.Items) != 27 {
		t.Fatal("平台历史分页截断200条或未限制到末页", page, err)
	}
	legacy, err := store.LoadAdminJobs(ctx, actor, "all", "image")
	if err != nil || len(legacy) != 200 || legacy[0].ID != "time-a" {
		t.Fatal("旧数组入口没有保留200条上限和原顺序", err)
	}
	query := ai.AdministrationJobQuery{RequestKey: "shared-retry-key", Page: 1}
	page, err = store.LoadAdminJobPage(ctx, actor, query)
	if err != nil || page.Total != 1 || page.Items[0].ID != "time-z" {
		t.Fatal("当前管理员的请求键匹配了其他操作员任务", page, err)
	}
	page, err = store.LoadAdminJobPage(ctx, identity.Actor{AdminID: peer.ID}, query)
	if err != nil || page.Total != 1 || page.Items[0].ID != "time-a" {
		t.Fatal("另一操作员请求恢复未按本人隔离", page, err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000060_school_library_jobs.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级把不同操作员的请求键合并为全局键")
	}
	if _, err := connection.Exec(ctx, `UPDATE generation_jobs SET deleted_at=clock_timestamp() WHERE id='time-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadAdminJob(ctx, actor, "time-a"); err == nil {
		t.Fatal("已删除任务历史仍作为活动任务详情返回")
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='admin-session'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadAdminJobPage(ctx, actor, query); err == nil {
		t.Fatal("管理员退出后仍读取任务")
	}
}
