package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/hhhh-wang/starpage/internal/education"
)

func TestConsultationConcurrentReplayAndPayloadConflict(t *testing.T) {
	s := &Service{consultations: map[string]*education.Consultation{}}
	input := ConsultationInput{School: "测试学校", Contact: "测试联系人", Phone: "1" + strings.Repeat("0", 10), RequestKey: "request-test"}
	var group sync.WaitGroup
	ids := make(chan string, 8)
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := s.CreateConsultation(input)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- result.ID
		}()
	}
	group.Wait()
	close(ids)
	var first string
	for id := range ids {
		if first == "" {
			first = id
		}
		if first != id {
			t.Fatal("咨询重放生成了多个记录")
		}
	}
	if len(s.consultations) != 1 {
		t.Fatal("重复咨询未合并")
	}
	input.Needs = "不同需求"
	if result, err := s.CreateConsultation(input); err == nil || result != nil {
		t.Fatal("同请求键不同内容泄露原记录或覆盖内容")
	}
	if s.consultations[first].Needs != "" {
		t.Fatal("冲突改变了记录")
	}
}

func TestConsultationFailedValidationDoesNotCreateLead(t *testing.T) {
	s := &Service{consultations: map[string]*education.Consultation{}}
	_, err := s.CreateConsultation(ConsultationInput{School: "学校", Contact: "联系人", Phone: "invalid"})
	if err == nil || len(s.consultations) != 0 {
		t.Fatal("校验失败仍创建线索")
	}
}

func TestConsultationRequestKeySurvivesSnapshotFailure(t *testing.T) {
	s := profileServiceFixture()
	s.consultations = map[string]*education.Consultation{}
	s.cfg.UploadDir = t.TempDir()
	failed := true
	var snapshot persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, _ int, body []byte) error {
		if failed {
			return errors.New("storage unavailable")
		}
		return json.Unmarshal(body, &snapshot)
	}}
	input := ConsultationInput{School: "学校", Contact: "联系人", Phone: "1" + strings.Repeat("0", 10), RequestKey: "request-test"}
	first, err := s.CreateConsultation(input)
	if err != nil {
		t.Fatal(err)
	}
	s.MarkDirty()
	if err := s.Persist(context.Background()); err == nil {
		t.Fatal("存储故障未传播")
	}
	second, err := s.CreateConsultation(input)
	if err != nil || first.ID != second.ID {
		t.Fatal("故障重放产生重复线索")
	}
	failed = false
	if err := s.Persist(context.Background()); err != nil {
		t.Fatal(err)
	}
	if snapshot.Consultations[first.ID].RequestKey != input.RequestKey {
		t.Fatal("快照未保留请求标识")
	}
}

func TestPublicCourseSummaryMatchesDetailAndStaysPrivate(t *testing.T) {
	s := learningServiceFixture()
	s.courses["public"].Lessons = []education.Lesson{{ID: "two", Sort: 2, Duration: 20}, {ID: "one", Sort: 1, Duration: 10}}
	s.courses["public"].LessonCount = 99
	list := s.Courses(CourseFilter{})
	if len(list) != 1 || list[0].Lessons != nil || list[0].LessonCount != 2 || list[0].Duration != 30 {
		t.Fatal("公共目录统计或隔离错误")
	}
	detail, err := s.Course("public")
	if err != nil || detail.Lessons[0].ID != "one" || detail.LessonCount != 2 || detail.Duration != 30 {
		t.Fatal("课程详情不一致")
	}
	if s.courses["public"].LessonCount != 99 {
		t.Fatal("读取覆盖原始数据")
	}
}
