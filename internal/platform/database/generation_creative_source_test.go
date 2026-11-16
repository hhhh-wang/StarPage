package database

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
)

func TestCreativeGenerationSourcePersistsOriginalAndNeverInfersLegacy(t *testing.T) {
	store, _, connection := openCreativeCommandFixture(t)
	ctx := context.Background()
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(payload, &state); err != nil {
		t.Fatal(err)
	}
	jobs := map[string]*ai.Job{}
	if len(state["jobsById"]) > 0 && json.Unmarshal(state["jobsById"], &jobs) != nil {
		t.Fatal("原任务集合无法读取")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	bound := &ai.Job{ID: "creative-source-bound", OwnerID: "owner", WorkID: "video-work", Capability: ai.CapVideo, Provider: "source-provider", Model: "source-model", Status: ai.JobQueued, Stage: "等待执行", QueueName: "ai.video", Input: map[string]any{"prompt": "原来源证明", "parameters": map[string]any{"stage": "script"}}, RequestKey: "creative-source-request", RequestHash: strings.Repeat("a", 64), CreativeSourceStamp: strings.Repeat("b", 64), CreatedAt: now}
	legacy := *bound
	legacy.ID, legacy.RequestKey, legacy.CreativeSourceStamp = "creative-source-legacy", "creative-source-legacy-request", ""
	jobs[bound.ID], jobs[legacy.ID] = bound, &legacy
	state["jobsById"], _ = json.Marshal(jobs)
	encoded, _ := json.Marshal(state)
	if err := store.Save(ctx, version, encoded); err != nil {
		t.Fatal("原创作来源证明无法随任务持久化", err)
	}
	current, err := store.LoadRequestedJob(ctx, "owner", bound.RequestKey)
	if err != nil || current == nil || current.CreativeSourceStamp != bound.CreativeSourceStamp || current.RequestHash != bound.RequestHash {
		t.Fatal("原任务读取丢失了独立来源字段或改变请求摘要", err)
	}
	old, err := store.LoadRequestedJob(ctx, "owner", legacy.RequestKey)
	if err != nil || old == nil || old.CreativeSourceStamp != "" {
		t.Fatal("旧空来源被当前内容推断回填", err)
	}
	before := creativeCommandRows(t, connection)
	for _, statement := range []string{
		`UPDATE generation_jobs SET creative_source_stamp='' WHERE id='creative-source-bound'`,
		`UPDATE generation_jobs SET creative_source_stamp=repeat('c',64) WHERE id='creative-source-bound'`,
		`UPDATE generation_jobs SET creative_source_stamp=repeat('c',64) WHERE id='creative-source-legacy'`,
	} {
		if _, err := connection.Exec(ctx, statement); err == nil || !strings.Contains(err.Error(), "source is immutable") || !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
			t.Fatal("原来源可被清空/篡改或旧空来源可被任意推导", err)
		}
	}
	version, payload, err = store.Load(ctx)
	if err != nil || json.Unmarshal(payload, &state) != nil || json.Unmarshal(state["jobsById"], &jobs) != nil {
		t.Fatal("当前任务来源无法核对", err)
	}
	jobs[bound.ID].CreativeSourceStamp = ""
	state["jobsById"], _ = json.Marshal(jobs)
	encoded, _ = json.Marshal(state)
	if err := store.Save(ctx, version, encoded); err == nil || !reflect.DeepEqual(before, creativeCommandRows(t, connection)) {
		t.Fatal("兼容快照可遗忘新任务排队绑定", err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000075_creative_generation_source.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[1]); err == nil || !strings.Contains(err.Error(), "discard original source evidence") {
		t.Fatal("来源绑定存在时仍允许有损降级", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCreativeGenerationSourceEmptyMigrationRoundTrip(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	migration, err := os.ReadFile("../../../db/migrations/000075_creative_generation_source.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal("空来源合法降级失败", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal("空来源重新升级失败", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
