package app

import (
	"context"
	"testing"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestAdminJobRequestsAreBoundToCurrentOperatorInMemory(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.admins["other-operator"] = &identity.Admin{ID: "other-operator", Role: "operator", Status: "active"}
	s.jobsByID = map[string]*ai.Job{
		"my-retry":    {ID: "my-retry", OwnerID: "owner", RetryOf: "original", RetryRequestKey: "shared-original-key", RetryAdminID: actor.AdminID},
		"their-retry": {ID: "their-retry", OwnerID: "owner", RetryOf: "original", RetryRequestKey: "shared-original-key", RetryAdminID: "other-operator"},
	}
	page, err := s.AdminJobPageContext(context.Background(), actor, AdminJobFilter{RequestKey: "shared-original-key", Page: 1})
	if err != nil || page.Total != 1 || page.Items[0].ID != "my-retry" {
		t.Fatal("内存请求恢复读取其他操作员任务", page, err)
	}
	s.mu.RLock()
	existing, err := s.adminRetryExistingLocked("owner", &ai.AdminRetryContext{AdminID: actor.AdminID, JobID: "original", RequestKey: "shared-original-key"})
	s.mu.RUnlock()
	if err != nil || existing.ID != "my-retry" {
		t.Fatal("原重试键被其他操作员记录错误地冲突或重放", err)
	}
}
