package education

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCourseProgressCountsCurrentUniqueLessons(t *testing.T) {
	now := time.Now().UTC()
	course := Course{ID: "course-test", LessonCount: 90, Lessons: []Lesson{{ID: "one"}, {ID: "two"}, {ID: "one"}, {ID: ""}}}
	progress := CourseProgress(course, map[string]time.Time{"one": now, "removed": now})
	if progress.TotalLessons != 2 || progress.CompletedLessons != 1 || progress.ProgressPercent != 50 || !progress.UpdatedAt.Equal(now) {
		t.Fatal("已删除或重复课时导致错误统计")
	}
	if empty := CourseProgress(Course{ID: "empty"}, nil); empty.TotalLessons != 0 || empty.ProgressPercent != 0 || empty.CompletedLessonIDs == nil {
		t.Fatal("空课程进度错误")
	}
}

func TestSubmissionReplayPreservesReviewAndConflictPreservesInput(t *testing.T) {
	at := time.Now().UTC()
	current := AssignmentSubmission{ID: "submission-test", WorkID: "work-test", Content: "原提交", Status: "reviewed", Score: 0, Feedback: "老师点评", SubmittedAt: at, ReviewedAt: &at}
	before := current
	empty := ""
	replay, changed, err := PrepareSubmission(&current, SubmissionInput{WorkID: " work-test ", Content: " 原提交 ", ExpectedSubmittedAt: &empty}, at.Add(time.Minute))
	if err != nil || changed || !reflect.DeepEqual(replay, before) {
		t.Fatal("重放清除了点评或修改时间")
	}
	if _, _, err := PrepareSubmission(&current, SubmissionInput{Content: "新说明", ExpectedSubmittedAt: &empty}, at.Add(time.Minute)); !errors.Is(err, ErrSubmissionConflict) {
		t.Fatal("旧页面覆盖了新提交")
	}
	if !reflect.DeepEqual(current, before) {
		t.Fatal("失败修改了原提交")
	}
	expected := at.Format(time.RFC3339Nano)
	next, changed, err := PrepareSubmission(&current, SubmissionInput{Content: "新说明", ExpectedSubmittedAt: &expected}, at.Add(time.Minute))
	if err != nil || !changed || next.Status != "submitted" || next.ReviewedAt != nil || next.Feedback != "" || next.ID != current.ID {
		t.Fatal("合法重提未重置点评或丢失标识")
	}
}

func TestSubmissionRejectsOversizedAndEmptyContent(t *testing.T) {
	for _, input := range []SubmissionInput{{Content: " "}, {Content: strings.Repeat("星", 2001)}} {
		if _, _, err := PrepareSubmission(nil, input, time.Now()); err == nil {
			t.Fatal("无效说明未拒绝")
		}
	}
}

func TestSubmissionTimeAdvancesWhenWallClockRepeatsOrMovesBackwards(t *testing.T) {
	at := time.Now().UTC()
	current := AssignmentSubmission{Content: "原文", SubmittedAt: at}
	expected := at.Format(time.RFC3339Nano)
	for _, clock := range []time.Time{at, at.Add(-time.Second)} {
		next, changed, err := PrepareSubmission(&current, SubmissionInput{Content: "新内容", ExpectedSubmittedAt: &expected}, clock)
		if err != nil || !changed || !next.SubmittedAt.After(at) {
			t.Fatal("相同或回退时钟复用了旧提交时间")
		}
		if _, _, err := PrepareSubmission(&next, SubmissionInput{Content: "迟到的修改", ExpectedSubmittedAt: &expected}, clock); !errors.Is(err, ErrSubmissionConflict) {
			t.Fatal("旧请求绕过了乐观检查")
		}
	}
}
