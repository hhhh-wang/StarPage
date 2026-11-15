package cms

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSignupValidationPreservesFullInputAndRejectsOverflow(t *testing.T) {
	input := SignupInput{Name: " 测试参与人 ", Phone: "1" + strings.Repeat("0", 10), Contact: " ", Note: " 说明 "}
	result, err := NormalizeSignup(input)
	if err != nil || result.Name != "测试参与人" || result.Contact != result.Name || result.Note != "说明" || input.Name != " 测试参与人 " {
		t.Fatal("规范化改变了原输入或字段错误")
	}
	for _, bad := range []SignupInput{{Name: "测试", Phone: "invalid"}, {Name: input.Name, Phone: input.Phone, Note: strings.Repeat("星", 301)}, {Name: input.Name, Phone: input.Phone, Contact: strings.Repeat("星", 81)}} {
		if _, err := NormalizeSignup(bad); err == nil {
			t.Fatal("无效字段未拒绝")
		}
	}
}

func TestSubmissionReplayAndOptimisticConflict(t *testing.T) {
	now := time.Now().UTC()
	current := ActivitySubmission{ID: "submission", WorkID: "work", PublicationID: "pub", Note: "作者说明", ReviewNote: "审核通过", Status: "approved", Scores: []ActivityJudgeScore{{Score: 0}}, JudgeCount: 1, UpdatedAt: now}
	empty := ""
	result, changed, err := PrepareSubmission(&current, SubmissionInput{Note: " 作者说明 ", ExpectedUpdatedAt: &empty}, "pub", "work", "title", "cover", now)
	if err != nil || changed || !reflect.DeepEqual(result, current) {
		t.Fatal("相同投稿重放丢失评审")
	}
	if _, _, err := PrepareSubmission(&current, SubmissionInput{Note: "新说明", ExpectedUpdatedAt: &empty}, "pub", "work", "title", "cover", now); !errors.Is(err, ErrSubmissionConflict) {
		t.Fatal("旧请求覆盖了投稿")
	}
	expected := now.Format(time.RFC3339Nano)
	next, changed, err := PrepareSubmission(&current, SubmissionInput{Note: "新说明", ExpectedUpdatedAt: &expected}, "pub", "work", "title", "cover", now)
	if err != nil || !changed || next.Status != "pending" || next.JudgeCount != 0 || next.ReviewNote != "" || !next.UpdatedAt.After(now) || current.Status != "approved" {
		t.Fatal("修改投稿未独立更新或未推进时间")
	}
}

func TestActivityValidationDoesNotPartiallyUpdate(t *testing.T) {
	now := time.Now().UTC()
	current := Activity{ID: "activity", Title: "原活动", Status: "published", StartAt: now, EndAt: now.Add(time.Hour), SignupCount: 5}
	for _, input := range []Activity{{Title: "新标题", StartAt: now.Add(2 * time.Hour)}, {Title: "新标题", Capacity: 3}, {Title: "新标题", Status: "invalid"}, {Title: "新标题", Capacity: -1}} {
		if _, err := PrepareActivity(current, input); err == nil {
			t.Fatal("错误活动配置通过")
		}
	}
	result, err := PrepareActivity(current, Activity{Title: " 新标题 ", Status: "published", Capacity: 10})
	if err != nil || result.ID != current.ID || result.SignupCount != 5 || result.Title != "新标题" || current.Title != "原活动" {
		t.Fatal("活动更新未保留计数身份")
	}
}
