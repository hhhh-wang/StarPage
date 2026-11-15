package database

import (
	"context"
	"reflect"
	"testing"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestModerationCommandRestoreUsesActualApprovedMedia(t *testing.T) {
	store, _, connection, body := openEditorCommandFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='reviewer' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	assets := body["assets"].(map[string]storedMediaAsset)
	document := commandDocument(t, store, "private-work", "原快照素材")
	document.Pages[0].Background = assets["public-image"].URL
	if _, err := store.SaveDocumentCommand(ctx, identity.Actor{UserID: "owner"}, "private-work", document); err != nil {
		t.Fatal(err)
	}
	publication, err := store.PublishWorkCommand(ctx, identity.Actor{UserID: "owner"}, "private-work", community.PublicationOptions{RequestKey: "restore-ready-media"}, false)
	if err != nil {
		t.Fatal(err)
	}
	actor := identity.Actor{AdminID: "admin"}
	if _, err := store.ReviewPublicationCommand(ctx, actor, publication.Review.ID, true, community.ReviewInput{Note: "核对原素材"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyModerationCommand(ctx, actor, community.ModerationCommand{Operation: "takedown", WorkID: "private-work", Reason: "复核素材", RequestKey: "restore-media-withdraw"}); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE assets SET status='rejected' WHERE id='public-image'`); err != nil {
		t.Fatal(err)
	}
	before := moderationCommandRows(t, connection)
	_, err = store.ApplyModerationCommand(ctx, actor, community.ModerationCommand{Operation: "restore", WorkID: "private-work", Reason: "已拒绝素材不可恢复公开", RequestKey: "restore-rejected-media"})
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("素材复核失败仍改变公开状态或回执")
	}
}
