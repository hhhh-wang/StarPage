package content

import (
	"testing"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/video"
)

func TestVisibleCommandResultUsesIndependentPreviewPermission(t *testing.T) {
	original := &CommandResult{RequestKey: "original-command", Operation: "patch_work", WorkID: "work", Work: &Work{ID: "work", Title: "作品元数据"}, Book: &Book{Story: "原作者剧情"}, Document: &editor.Document{}, Video: &video.Project{}, CardSet: &cards.Project{}, Character: &CreatedCharacter{Character: Character{Name: "原角色"}}}
	metadata := VisibleCommandResult(original, identity.Actor{AdminID: "admin", Role: "auditor"})
	if metadata.Work == nil || metadata.Work.ID != original.WorkID || metadata.RequestKey != original.RequestKey || metadata.Book != nil || metadata.Document != nil || metadata.Video != nil || metadata.CardSet != nil || metadata.Character != nil {
		t.Fatal("无当前预览权限时未保留元数据或泄露原冻结正文")
	}
	if original.Book == nil || original.Character == nil {
		t.Fatal("响应过滤修改了不可变原回执")
	}
	for _, actor := range []identity.Actor{{AdminID: "admin", Role: "operator"}, {UserID: "owner"}} {
		if result := VisibleCommandResult(original, actor); result.Book == nil || result.Document == nil || result.Character == nil {
			t.Fatal("当前作者或有预览权限的管理员无法核对原内容")
		}
	}
}
