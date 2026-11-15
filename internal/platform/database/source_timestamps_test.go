package database

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestSourceTimestampsLegacyBackfillConflictAndIndependentSQLUpdate(t *testing.T) {
	first, second, connection, body, _ := openOperationsFixture(t)
	ctx := context.Background()
	legacy := time.Now().UTC().Truncate(time.Microsecond).Add(123 * time.Nanosecond)
	body["notificationTemplates"].(map[string]*cms.NotificationTemplate)["template"].UpdatedAt = legacy
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE notification_templates SET source_timestamps='{}'; UPDATE application_state SET timestamp_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	version, payload, err := first.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.InitializeEditorProjection(ctx, version, payload); err != nil {
		t.Fatal("旧默认字段不能安全回填原时间", err)
	}
	rows, err := second.LoadNotificationTemplates(ctx, identity.Actor{AdminID: "admin"})
	if err != nil || len(rows) != 1 || !rows[0].UpdatedAt.Equal(legacy) {
		t.Fatal("原纳秒版本未从关系表读取", err)
	}
	conflicting := legacy.Add(time.Nanosecond)
	metadata, err := json.Marshal(sourceTimestamps{SchemaVersion: 1, Values: map[string]*time.Time{"updated_at": &conflicting}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE notification_templates SET source_timestamps=$1::jsonb`, string(metadata)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET timestamp_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	version, payload, err = first.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.InitializeEditorProjection(ctx, version, payload); err == nil {
		t.Fatal("同微秒的不同原始版本被覆盖")
	}
	later := legacy.Add(time.Hour).Truncate(time.Microsecond)
	if _, err := connection.Exec(ctx, `UPDATE notification_templates SET updated_at=$1`, later); err != nil {
		t.Fatal(err)
	}
	rows, err = second.LoadNotificationTemplates(ctx, identity.Actor{AdminID: "admin"})
	if err != nil || !rows[0].UpdatedAt.Equal(later) {
		t.Fatal("旧精度信息遮盖了独立 SQL 更新", err)
	}
}

func TestSourceTimestampMigrationDownRefusesVersionLoss(t *testing.T) {
	_, _, connection, _, _ := openOperationsFixture(t)
	ctx := context.Background()
	migration, err := os.ReadFile("../../../db/migrations/000051_source_timestamps.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级丢弃已保存的原始时间精度")
	}
}
