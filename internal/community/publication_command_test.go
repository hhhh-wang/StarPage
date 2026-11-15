package community

import (
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPublicationRightsRequireCurrentConsentAndSchoolPolicy(t *testing.T) {
	now := time.Now()
	user := identity.User{ID: "minor", Status: identity.StatusActive, Minor: true}
	if err := RequirePublicationRights(user, nil, nil, now); err == nil {
		t.Fatal("未成年人缺少有效授权仍可发布")
	}
	consent := &identity.GuardianConsent{Status: "active", Scopes: []string{"publish"}, ExpiresAt: now.Add(time.Hour)}
	if err := RequirePublicationRights(user, consent, &identity.MinorPolicy{AllowSelfPublish: false}, now); err == nil {
		t.Fatal("机构禁止公开策略被绕过")
	}
	if err := RequirePublicationRights(user, consent, &identity.MinorPolicy{AllowSelfPublish: true}, now); err != nil {
		t.Fatal(err)
	}
	if risk, _ := PublicationRisk(user, "请联系"+"13"+strings.Repeat("0", 9)); risk != "high" {
		t.Fatal("未成年人联系方式没有触发严格审核")
	}
}

func TestPreparePublicationFreezesOriginalAuthorDocument(t *testing.T) {
	now := time.Now()
	user := identity.User{ID: "owner", Nickname: "原作者", Status: identity.StatusActive}
	work := content.Work{ID: "work", OwnerID: user.ID, Title: "原星页", Type: "book"}
	document := editor.Document{SchemaVersion: 1, WorkID: work.ID, Revision: 7, Meta: editor.Meta{Title: "原内容", Ratio: "4:3"}, Pages: []editor.Page{{ID: "page", Objects: []editor.CanvasObject{{ID: "text", Type: "text", Props: map[string]any{"text": "原正文", "fontFamily": "KaiTi"}}}}}}
	prepared, err := PreparePublication(work, user, document, "原内容", "原摘要", "book", 0, "", true, now, func(prefix string) string { return prefix + "-original" })
	if err != nil || prepared.Review.MachineStatus != "queued" || prepared.Publication.AIGCLabel == "" {
		t.Fatal("快照/审核没有完整准备", err)
	}
	document.Pages[0].Objects[0].Props["text"] = "之后的新编辑"
	if prepared.Publication.Pages[0].Objects[0].Props["text"] != "原正文" || prepared.Publication.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("发布快照与原文档共享可修改对象或丢失字体")
	}
}
