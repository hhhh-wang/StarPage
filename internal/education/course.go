package education

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type CourseInput struct {
	SchoolID          string     `json:"schoolId"`
	Title             string     `json:"title"`
	Summary           string     `json:"summary"`
	CoverURL          string     `json:"coverUrl"`
	Grade             string     `json:"grade"`
	Category          string     `json:"category"`
	Level             string     `json:"level"`
	Status            string     `json:"status"`
	Featured          bool       `json:"featured"`
	TeacherName       string     `json:"teacherName"`
	TeacherTitle      string     `json:"teacherTitle"`
	Lessons           []Lesson   `json:"lessons"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
}

func courseMediaURL(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 2048 || strings.ContainsAny(value, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil {
		return false
	}
	return (strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && u.Host == "") || ((u.Scheme == "https" || u.Scheme == "http") && u.Host != "")
}

// PrepareCourse builds a separate document; incomplete lessons are errors, never silently removed.
func PrepareCourse(current Course, input CourseInput, newID func() string, now time.Time) (Course, error) {
	next := current
	next.Title = strings.TrimSpace(input.Title)
	next.SchoolID = strings.TrimSpace(input.SchoolID)
	next.Status = strings.TrimSpace(input.Status)
	if next.Status == "" {
		next.Status = "draft"
	}
	if next.Title == "" || utf8.RuneCountInString(next.Title) > 80 {
		return current, errors.New("课程标题需为 1–80 个字符")
	}
	if next.Status != "draft" && next.Status != "published" && next.Status != "archived" {
		return current, errors.New("课程状态无效")
	}
	fields := []struct {
		value  string
		max    int
		target *string
	}{{input.Summary, 400, &next.Summary}, {input.Grade, 40, &next.Grade}, {input.Category, 40, &next.Category}, {input.Level, 40, &next.Level}, {input.TeacherName, 30, &next.TeacherName}, {input.TeacherTitle, 40, &next.TeacherTitle}}
	for _, field := range fields {
		value := strings.TrimSpace(field.value)
		if utf8.RuneCountInString(value) > field.max {
			return current, errors.New("课程说明字段超过允许长度")
		}
		*field.target = value
	}
	next.CoverURL = strings.TrimSpace(input.CoverURL)
	if !courseMediaURL(next.CoverURL) {
		return current, errors.New("封面地址需为安全的站内路径或 HTTP(S) 地址")
	}
	if len(input.Lessons) > 100 {
		return current, errors.New("课程最多 100 个课时")
	}
	if next.Status == "published" && len(input.Lessons) == 0 {
		return current, errors.New("上架课程至少需要一个完整课时")
	}
	next.Lessons = []Lesson{}
	next.Duration = 0
	seen := map[string]bool{}
	for index, lesson := range input.Lessons {
		lesson.ID = strings.TrimSpace(lesson.ID)
		if lesson.ID != "" {
			if seen[lesson.ID] {
				return current, errors.New("课时 ID 重复")
			}
			seen[lesson.ID] = true
		}
		lesson.Title = strings.TrimSpace(lesson.Title)
		lesson.Summary = strings.TrimSpace(lesson.Summary)
		lesson.Content = strings.TrimSpace(lesson.Content)
		lesson.VideoURL = strings.TrimSpace(lesson.VideoURL)
		if lesson.Title == "" || utf8.RuneCountInString(lesson.Title) > 80 || utf8.RuneCountInString(lesson.Summary) > 300 || utf8.RuneCountInString(lesson.Content) > 2000 {
			return current, errors.New("课时标题必填，标题/简介/正文不得超过 80/300/2000 字")
		}
		if lesson.Duration < 0 || lesson.Duration > 1440 {
			return current, errors.New("单课时时长需在 0–1440 分钟之间")
		}
		if !courseMediaURL(lesson.VideoURL) {
			return current, errors.New("课时视频地址需为安全的站内路径或 HTTP(S) 地址")
		}
		if next.Status == "published" && lesson.Content == "" && lesson.VideoURL == "" {
			return current, errors.New("上架课时需提供教学正文或视频资源")
		}
		lesson.Sort = index + 1
		next.Duration += lesson.Duration
		next.Lessons = append(next.Lessons, lesson)
	}
	for i := range next.Lessons {
		if next.Lessons[i].ID == "" {
			id := newID()
			if id == "" || seen[id] {
				return current, errors.New("生成课时标识冲突，请重试")
			}
			seen[id] = true
			next.Lessons[i].ID = id
		}
	}
	next.Featured = input.Featured
	next.LessonCount = len(next.Lessons)
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	return next, nil
}
