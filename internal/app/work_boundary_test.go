package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/print"
)

func workBoundaryFixture() *Service {
	s := editorServiceFixture()
	s.users = map[string]*identity.User{"owner-test": {ID: "owner-test", Status: identity.StatusActive}}
	s.works["work-test"].UpdatedAt = time.Now().UTC()
	s.series = map[string]*content.Series{
		"own-series":     {ID: "own-series", OwnerID: "owner-test", Title: "原系列", Status: "draft", UpdatedAt: time.Now().UTC()},
		"foreign-series": {ID: "foreign-series", OwnerID: "other-user", Title: "另一系列", Status: "draft"},
	}
	return s
}

func TestCreatorWorkPatchInvalidSeriesDoesNotRenameDocument(t *testing.T) {
	s := workBoundaryFixture()
	beforeWork, beforeDocument := copyValue(*s.works["work-test"]), copyValue(*s.documents["work-test"])
	title, seriesID := "不能留下的新标题", "foreign-series"
	if _, err := s.PatchWork("owner-test", "work-test", PatchWorkInput{Title: &title, SeriesID: &seriesID}); err == nil {
		t.Fatal("创建者选择了别人的系列")
	}
	if !reflect.DeepEqual(beforeWork, *s.works["work-test"]) || !reflect.DeepEqual(beforeDocument, *s.documents["work-test"]) || len(s.revisions["work-test"]) != 0 || s.dirty {
		t.Fatal("系列验证失败留下了作品、文档或历史修改")
	}
	if _, err := s.CreateWork("owner-test", content.CreateWorkInput{SeriesID: seriesID}); err == nil || len(s.works) != 1 {
		t.Fatal("创作入口接受了外机构/外作者系列")
	}
}

func TestCreatorWorkPatchUsesVersionAndPreservesUnchangedDocument(t *testing.T) {
	s := workBoundaryFixture()
	version := s.works["work-test"].UpdatedAt
	title := "已保存的标题"
	if _, err := s.PatchWork("owner-test", "work-test", PatchWorkInput{Title: &title, ExpectedUpdatedAt: &version}); err != nil {
		t.Fatal(err)
	}
	if s.documents["work-test"].Revision != 2 || len(s.revisions["work-test"]) != 1 {
		t.Fatal("作品重命名没有保留文档历史")
	}
	beforeWork, beforeDocument := copyValue(*s.works["work-test"]), copyValue(*s.documents["work-test"])
	if _, err := s.PatchWork("owner-test", "work-test", PatchWorkInput{Title: &title, ExpectedUpdatedAt: &version}); err == nil {
		t.Fatal("旧版本再次覆盖新作品")
	}
	if !reflect.DeepEqual(beforeWork, *s.works["work-test"]) || !reflect.DeepEqual(beforeDocument, *s.documents["work-test"]) {
		t.Fatal("版本冲突仍推进了文档或作品")
	}
	if _, err := s.PatchWork("owner-test", "work-test", PatchWorkInput{Title: &title}); err != nil || s.documents["work-test"].Revision != 2 || len(s.revisions["work-test"]) != 1 {
		t.Fatal("相同标题创建了无意义文档版本", err)
	}
}

func TestCreatorSeriesEditAndOrderHaveOneValidatedCommit(t *testing.T) {
	s := workBoundaryFixture()
	s.works["work-test"].SeriesID = "own-series"
	s.works["work-test"].CreatedAt = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	s.works["work-two"] = &content.Work{ID: "work-two", OwnerID: "owner-test", SeriesID: "own-series", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	s.works["work-three"] = &content.Work{ID: "work-three", OwnerID: "owner-test", SeriesID: "own-series", CreatedAt: s.works["work-two"].CreatedAt}
	title, invalidStatus := "新系列名称", "bad-status"
	before := copyValue(*s.series["own-series"])
	if _, err := s.PatchSeries("owner-test", "own-series", SeriesPatch{Title: &title, Status: &invalidStatus}); err == nil || !reflect.DeepEqual(before, *s.series["own-series"]) {
		t.Fatal("系列后续失败留下前置字段修改")
	}
	invalidOrder := []string{"foreign-work"}
	if _, err := s.PatchSeries("owner-test", "own-series", SeriesPatch{Title: &title, WorkOrder: &invalidOrder}); err == nil || !reflect.DeepEqual(before, *s.series["own-series"]) {
		t.Fatal("系列顺序失败但已保存名称")
	}
	order := []string{"work-test"}
	result, err := s.PatchSeries("owner-test", "own-series", SeriesPatch{Title: &title, WorkOrder: &order, ExpectedUpdatedAt: &before.UpdatedAt})
	if err != nil || !reflect.DeepEqual(result.WorkOrder, []string{"work-test", "work-three", "work-two"}) {
		t.Fatal("系列未列出作品的追加顺序不稳定", result, err)
	}
	if _, err := s.PatchSeries("owner-test", "own-series", SeriesPatch{Title: &title, ExpectedUpdatedAt: &before.UpdatedAt}); err == nil {
		t.Fatal("旧系列版本没有被拒绝")
	}
}

func TestWorkPurgeUsesSameReferenceProtectionForCreatorAndAdmin(t *testing.T) {
	for _, actorKind := range []string{"creator", "admin"} {
		for _, reference := range []string{"job", "print", "notary", "assignment", "activity", "exhibition"} {
			t.Run(actorKind+"/"+reference, func(t *testing.T) {
				s := workBoundaryFixture()
				now := time.Now().UTC()
				s.works["work-test"].DeletedAt = &now
				switch reference {
				case "job":
					s.jobsByID = map[string]*ai.Job{"job-test": {ID: "job-test", WorkID: "work-test", Status: ai.JobQueued}}
				case "print":
					s.printOrders = map[string]*print.Order{"order-test": {ID: "order-test", WorkID: "work-test"}}
				case "notary":
					s.notaries = map[string]*notary.Record{"record-test": {WorkID: "work-test"}}
				case "assignment":
					s.assignmentSubmissions = map[string]*education.AssignmentSubmission{"submission-test": {WorkID: "work-test"}}
				case "activity":
					s.activitySubmissions = map[string]*cms.ActivitySubmission{"entry-test": {WorkID: "work-test"}}
				case "exhibition":
					s.orgExhibitions = map[string]*education.OrgExhibition{"exhibition-test": {WorkIDs: []string{"work-test"}}}
				}
				before := copyValue(*s.works["work-test"])
				var err error
				if actorKind == "admin" {
					s.admins = map[string]*identity.Admin{"admin-test": {ID: "admin-test", Role: "super_admin", Status: identity.StatusActive}}
					s.audits = []*admin.AuditLog{}
					err = s.AdminPurgeWork(identity.Actor{AdminID: "admin-test", Role: "super_admin"}, "work-test")
				} else {
					err = s.PurgeWork("owner-test", "work-test")
				}
				if err == nil || s.works["work-test"] == nil || !reflect.DeepEqual(before, *s.works["work-test"]) || len(s.audits) != 0 {
					t.Fatal("引用保护失败仍删除作品或写入成功审计", err)
				}
			})
		}
	}
}
