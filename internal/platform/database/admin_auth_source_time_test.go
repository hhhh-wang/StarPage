package database

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestAdminMFACommandsRevocationPreservesOriginalSessionTimePrecision(t *testing.T) {
	store, connection, _, _ := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	var body []byte
	if err := connection.QueryRow(ctx, `SELECT payload #> '{sessionsById,admin-session}' FROM application_state`).Scan(&body); err != nil {
		t.Fatal(err)
	}
	var original identity.SessionRecord
	if err := json.Unmarshal(body, &original); err != nil {
		t.Fatal(err)
	}
	original.CreatedAt = original.CreatedAt.UTC().Truncate(time.Microsecond).Add(123 * time.Nanosecond)
	original.LastActive = original.LastActive.UTC().Truncate(time.Microsecond).Add(321 * time.Nanosecond)
	original.ExpiresAt = original.ExpiresAt.UTC().Truncate(time.Microsecond).Add(777 * time.Nanosecond)
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET payload=jsonb_set(payload,'{sessionsById,admin-session}',$1::jsonb)`, string(encoded)); err != nil {
		t.Fatal(err)
	}
	if err := store.RequireAdminMFA(ctx); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, `SELECT payload #> '{sessionsById,admin-session}' FROM application_state`).Scan(&body); err != nil {
		t.Fatal(err)
	}
	var revoked identity.SessionRecord
	if err := json.Unmarshal(body, &revoked); err != nil {
		t.Fatal(err)
	}
	if !revoked.CreatedAt.Equal(original.CreatedAt) || !revoked.LastActive.Equal(original.LastActive) || !revoked.ExpiresAt.Equal(original.ExpiresAt) || revoked.RevokedAt == nil {
		t.Fatal("强制验证撤销旧会话时丢失原纳秒时间或未撤销")
	}
}
