package education

import (
	"errors"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

// PublishedCourse normalizes the public outline without changing the stored course.
func PublishedCourse(course Course, includeLessons bool) Course {
	lessons := append([]Lesson(nil), course.Lessons...)
	sort.SliceStable(lessons, func(i, j int) bool {
		if lessons[i].Sort != lessons[j].Sort {
			return lessons[i].Sort < lessons[j].Sort
		}
		return lessons[i].ID < lessons[j].ID
	})
	seen := map[string]bool{}
	valid := []Lesson{}
	course.Duration = 0
	for _, lesson := range lessons {
		if lesson.ID == "" || seen[lesson.ID] {
			continue
		}
		seen[lesson.ID] = true
		if lesson.Duration < 0 {
			lesson.Duration = 0
		}
		valid = append(valid, lesson)
		course.Duration += lesson.Duration
	}
	course.LessonCount = len(valid)
	course.Lessons = nil
	if includeLessons {
		course.Lessons = valid
	}
	return course
}

type LearningProgress struct {
	CourseID           string    `json:"courseId"`
	CompletedLessonIDs []string  `json:"completedLessonIds"`
	TotalLessons       int       `json:"totalLessons"`
	CompletedLessons   int       `json:"completedLessons"`
	ProgressPercent    float64   `json:"progressPercent"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

func CourseProgress(course Course, completed map[string]time.Time) LearningProgress {
	result := LearningProgress{CourseID: course.ID, CompletedLessonIDs: []string{}, UpdatedAt: course.UpdatedAt}
	seen := map[string]bool{}
	for _, lesson := range course.Lessons {
		if lesson.ID == "" || seen[lesson.ID] {
			continue
		}
		seen[lesson.ID] = true
		result.TotalLessons++
		if at, ok := completed[lesson.ID]; ok {
			result.CompletedLessonIDs = append(result.CompletedLessonIDs, lesson.ID)
			if at.After(result.UpdatedAt) {
				result.UpdatedAt = at
			}
		}
	}
	result.CompletedLessons = len(result.CompletedLessonIDs)
	if result.TotalLessons > 0 {
		result.ProgressPercent = math.Round(float64(result.CompletedLessons)/float64(result.TotalLessons)*1000) / 10
	}
	return result
}

type SubmissionInput struct {
	WorkID              string  `json:"workId"`
	Content             string  `json:"content"`
	ExpectedSubmittedAt *string `json:"expectedSubmittedAt,omitempty"`
}

var ErrSubmissionConflict = errors.New("作业提交已更新，请查询最新记录后核对再提交")

func PrepareSubmission(current *AssignmentSubmission, input SubmissionInput, now time.Time) (AssignmentSubmission, bool, error) {
	input.WorkID = strings.TrimSpace(input.WorkID)
	input.Content = strings.TrimSpace(input.Content)
	if input.WorkID == "" && input.Content == "" {
		return AssignmentSubmission{}, false, errors.New("请填写提交说明或选择作品")
	}
	if utf8.RuneCountInString(input.Content) > 2000 {
		return AssignmentSubmission{}, false, errors.New("提交说明不能超过 2000 个字符")
	}
	// An identical replay must preserve a review completed after the first request.
	if current != nil && current.WorkID == input.WorkID && current.Content == input.Content {
		return *current, false, nil
	}
	if input.ExpectedSubmittedAt != nil {
		expected := strings.TrimSpace(*input.ExpectedSubmittedAt)
		if expected == "" {
			if current != nil {
				return AssignmentSubmission{}, false, ErrSubmissionConflict
			}
		} else {
			at, err := time.Parse(time.RFC3339Nano, expected)
			if err != nil {
				return AssignmentSubmission{}, false, errors.New("原提交时间格式无效")
			}
			if current == nil || !timestamp.Matches(at, current.SubmittedAt) {
				return AssignmentSubmission{}, false, ErrSubmissionConflict
			}
		}
	}
	next := AssignmentSubmission{}
	if current != nil {
		next = *current
	}
	now = timestamp.Next(next.SubmittedAt, now)
	next.WorkID, next.Content = input.WorkID, input.Content
	next.Status, next.SubmittedAt = "submitted", now
	next.Score, next.Feedback, next.ReviewedBy, next.ReviewedAt = 0, "", "", nil
	return next, true, nil
}
