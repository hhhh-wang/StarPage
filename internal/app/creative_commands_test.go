package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
)

func creativeMemoryAdmin(t *testing.T, service *Service) identity.Actor {
	t.Helper()
	now := time.Now().UTC()
	id, token := idgen.New("adm"), idgen.New("jti")
	service.mu.Lock()
	service.admins[id] = &identity.Admin{ID: id, Username: id, DisplayName: "创作主题测试管理员", Role: "operator", Status: identity.StatusActive, CreatedAt: now, UpdatedAt: now}
	service.sessionsByID[token] = &identity.SessionRecord{ID: token, AdminID: id, Kind: identity.PrincipalAdmin, AccessJTI: token, RefreshJTI: idgen.New("jti"), CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	service.mu.Unlock()
	return identity.Actor{AdminID: id, TokenID: token, Role: "auditor", RequestID: idgen.New("request")}
}

func requireCreativeAppError(t *testing.T, err error, status int) {
	t.Helper()
	var problem *apperr.Error
	if !errors.As(err, &problem) || problem.Status != status {
		t.Fatalf("创作命令应拒绝并返回状态%d", status)
	}
}

func TestCreativeCommandMemoryAllCRUDOriginalAndVersion(t *testing.T) {
	service := contentCommandMemoryService(t)
	actor := contentCommandMemoryAuthor(t, service, "4")
	ctx := context.Background()
	videoInput := video.CreateProjectInput{Title: "内存原视频", Theme: "不重复的原故事", AgreementAccepted: true, Ratio: "9:16"}
	created, err := service.CreateVideoProjectContext(ctx, actor, videoInput, "memory-creative-video")
	if err != nil || created.Video == nil || created.Video.AgreementAcceptedAt == nil {
		t.Fatal("内存视频完整创建失败", err)
	}
	shots := []video.Shot{{ID: "memory-shot-first", Duration: 3.123456789, Title: "原镜头", TransitionDuration: .8}}
	patched, err := service.PatchVideoProjectContext(ctx, actor, created.Work.ID, video.PatchProjectInput{Shots: &shots}, "memory-video-patch", &created.Video.UpdatedAt)
	if err != nil || patched.Shots[0].Duration != shots[0].Duration || !patched.CreatedAt.Equal(created.Video.CreatedAt) {
		t.Fatal("内存视频编辑改变原时间/镜头精度", err)
	}
	wrong := patched.UpdatedAt.Add(time.Nanosecond)
	_, err = service.PatchVideoProjectContext(ctx, actor, created.Work.ID, video.PatchProjectInput{}, "memory-video-stale", &wrong)
	requireCreativeAppError(t, err, 409)
	admin := creativeMemoryAdmin(t, service)
	themeInput := cards.Theme{Name: "内存原创主题", Prompt: "当前主题提示", Enabled: true}
	theme, err := service.UpsertCardThemeContext(ctx, admin, "", themeInput, "memory-theme-create")
	if err != nil || theme.Version != 1 || theme.CoverURL == "" {
		t.Fatal("内存主题创建失败", err)
	}
	setInput := cards.CreateSetInput{ThemeID: theme.ID, CardCount: 6, Name: "内存原卡组"}
	set, err := service.CreateCardSetContext(ctx, actor, setInput, "memory-set-create")
	if err != nil || set.CardSet.Set.CardCount != 6 || set.CardSet.Cards[0].ImageURL != "" {
		t.Fatal("内存卡组完整创建失败", err)
	}
	name := "套组已保存新名称"
	setProject, err := service.PatchCardSetContext(ctx, actor, set.Work.ID, cards.PatchSetInput{Name: &name}, "memory-set-patch", &set.CardSet.Set.UpdatedAt)
	if err != nil || setProject.Set.Name != name {
		t.Fatal("内存卡组保存失败", err)
	}
	cardName := "本次卡名"
	card := setProject.Cards[0]
	changed, err := service.PatchCardContext(ctx, actor, set.Work.ID, card.ID, cards.PatchCardInput{Name: &cardName}, "memory-card-patch", &card.UpdatedAt)
	if err != nil || changed.Name != cardName || changed.ImageURL != "" || !changed.CreatedAt.Equal(card.CreatedAt) {
		t.Fatal("内存卡面编辑失败", err)
	}
	themeNext := *theme
	themeNext.Enabled = false
	themeDisabled, err := service.UpsertCardThemeContext(ctx, admin, theme.ID, themeNext, "memory-theme-disable", &theme.UpdatedAt)
	if err != nil || themeDisabled.Version != 2 {
		t.Fatal("主题停用没有前进版本", err)
	}
	added, err := service.AddCardContext(ctx, actor, set.Work.ID, "memory-card-add")
	if err != nil || added.Index != 7 || added.ImageURL != "" {
		t.Fatal("已停用主题原套组不能新增空图卡牌", err)
	}
	if err := service.DeleteCardContext(ctx, actor, set.Work.ID, setProject.Cards[1].ID, "memory-card-delete"); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteCardThemeContext(ctx, admin, theme.ID, "memory-theme-in-use"); err == nil {
		t.Fatal("删除了仍被套组引用的主题")
	}
	before := len(service.contentCommands)
	replayed, err := service.CreateVideoProjectContext(ctx, actor, videoInput, "memory-creative-video")
	if err != nil || !reflect.DeepEqual(created, replayed) || len(service.contentCommands) != before {
		t.Fatal("原视频请求被当前项目替换或再次执行", err)
	}
	replayedCards, err := service.CreateCardSetContext(ctx, actor, setInput, "memory-set-create")
	if err != nil || !reflect.DeepEqual(set, replayedCards) {
		t.Fatal("停用后原卡组请求无法核对原结果", err)
	}
	inputChanged := videoInput
	inputChanged.Theme = "不同原输入"
	_, err = service.CreateVideoProjectContext(ctx, actor, inputChanged, "memory-creative-video")
	requireCreativeAppError(t, err, 409)
	otherTheme, err := service.UpsertCardThemeContext(ctx, admin, "", cards.Theme{Name: "可删原创主题", Prompt: "独立原提示", Enabled: false}, "memory-theme-independent")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteCardThemeContext(ctx, admin, otherTheme.ID, "memory-theme-delete"); err != nil || len(service.cardThemeVersions[otherTheme.ID]) != 1 {
		t.Fatal("独立主题删除没有保留原历史", err)
	}
	service.mu.Lock()
	service.admins[admin.AdminID].Role = "auditor"
	service.mu.Unlock()
	_, err = service.ContentCommandContext(ctx, admin, "memory-theme-create")
	requireCreativeAppError(t, err, 403)
}
