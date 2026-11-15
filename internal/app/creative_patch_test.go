package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/video"
)

func creativeServiceFixture() *Service {
	now := time.Now().UTC()
	return &Service{
		users: map[string]*identity.User{"owner-test": {ID: "owner-test", Status: identity.StatusActive}},
		works: map[string]*content.Work{
			"video-test": {ID: "video-test", OwnerID: "owner-test", Type: content.WorkTypeVideo, Title: "原始视频", PageCount: 1},
			"card-test":  {ID: "card-test", OwnerID: "owner-test", Type: content.WorkTypeCard, Title: "原始卡组", PageCount: 1},
		},
		videos:     map[string]*video.Project{"video-test": {WorkID: "video-test", OwnerID: "owner-test", Theme: "原始主题", AgreementAcceptedAt: &now, AgreementVersion: "test-version", Shots: []video.Shot{{ID: "shot-test", Duration: 3, ImageURL: "image-test"}}}},
		cardSets:   map[string]*cards.Set{"card-test": {ID: "card-test", WorkID: "card-test", OwnerID: "owner-test", ThemeID: "theme-test", Name: "原始卡组", Step: cards.StepSet, CardCount: 1}},
		cardThemes: map[string]*cards.Theme{"theme-test": {ID: "theme-test", Enabled: true}},
		cardsByID:  map[string]*cards.Card{"card-one": {ID: "card-one", OwnerID: "owner-test", SetID: "card-test", Name: "原始卡牌", Type: cards.TypeRole}},
	}
}

func TestVideoPatchFailureDoesNotPartiallyChangeProject(t *testing.T) {
	s := creativeServiceFixture()
	beforeProject, beforeWork := copyValue(*s.videos["video-test"]), copyValue(*s.works["video-test"])
	theme, style, declined := "未提交主题", "未提交风格", false
	_, err := s.PatchVideoProject("owner-test", "video-test", video.PatchProjectInput{Theme: &theme, Style: &style, AgreementAccepted: &declined})
	if err == nil {
		t.Fatal("无效协议未拒绝")
	}
	if !reflect.DeepEqual(beforeProject, *s.videos["video-test"]) || !reflect.DeepEqual(beforeWork, *s.works["video-test"]) {
		t.Fatal("失败后留下部分项目或作品变更")
	}
}

func TestVideoPatchIsolatedShotsAndEmptyCount(t *testing.T) {
	s := creativeServiceFixture()
	shots := []video.Shot{{ID: "new-shot", Duration: 4, Title: "新镜头"}}
	_, err := s.PatchVideoProject("owner-test", "video-test", video.PatchProjectInput{Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	shots[0].Title = "修改请求"
	if s.videos["video-test"].Shots[0].Title != "新镜头" {
		t.Fatal("请求与已保存项目共享内存")
	}
	empty := []video.Shot{}
	if _, err := s.PatchVideoProject("owner-test", "video-test", video.PatchProjectInput{Shots: &empty}); err != nil {
		t.Fatal(err)
	}
	if s.works["video-test"].PageCount != 0 || len(s.videos["video-test"].Shots) != 0 {
		t.Fatal("清空镜头后作品统计残留")
	}
}

func TestCardPatchFailureDoesNotPartiallyChangeTypeOrSet(t *testing.T) {
	s := creativeServiceFixture()
	beforeSet, beforeWork, beforeCard := copyValue(*s.cardSets["card-test"]), copyValue(*s.works["card-test"]), copyValue(*s.cardsByID["card-one"])
	name, invalidStep := "新套组名称", 9
	_, err := s.PatchCardSet("owner-test", "card-test", cards.PatchSetInput{Name: &name, Step: &invalidStep})
	if err == nil || !reflect.DeepEqual(beforeSet, *s.cardSets["card-test"]) || !reflect.DeepEqual(beforeWork, *s.works["card-test"]) {
		t.Fatal("卡组失败修改了前面的名称字段")
	}
	newType, emptyName := cards.TypeScene, ""
	_, err = s.PatchCard("owner-test", "card-test", "card-one", cards.PatchCardInput{Type: &newType, Name: &emptyName})
	if err == nil || !reflect.DeepEqual(beforeCard, *s.cardsByID["card-one"]) {
		t.Fatal("卡牌失败修改了前面的类型字段")
	}
}

func TestVideoExportRejectsMissingFrameBeforeChargingAllowance(t *testing.T) {
	s := creativeServiceFixture()
	s.videos["video-test"].Shots = append(s.videos["video-test"].Shots, video.Shot{ID: "empty-shot", Duration: 2})
	if _, err := s.VideoExportTicket("owner-test", "video-test"); err == nil {
		t.Fatal("缺画面的镜头被静默丢弃导出")
	}
	if len(s.videoExports["owner-test"]) != 0 {
		t.Fatal("无效导出消耗了额度")
	}
}
