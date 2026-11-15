package education

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCourseRejectsIncompleteLessonsWithoutChangingSource(t *testing.T) {
	current := Course{ID: "course", Title: "原课程", Lessons: []Lesson{{ID: "old", Title: "原课时", Content: "教学正文"}}}
	base := CourseInput{Title: "新课程", Status: "published", Lessons: []Lesson{{ID: "old", Title: "课时一", Content: "教学正文", Duration: 40}}}
	for _, change := range []func(*CourseInput){
		func(v *CourseInput) { v.Lessons[0].Title = " " }, func(v *CourseInput) { v.Lessons[0].Duration = -1 }, func(v *CourseInput) { v.Lessons = append(v.Lessons, v.Lessons[0]) }, func(v *CourseInput) { v.Lessons[0].VideoURL = "javascript:alert(1)" }, func(v *CourseInput) { v.Lessons[0].Content = "" }, func(v *CourseInput) { v.Summary = strings.Repeat("字", 401) },
	} {
		input := base
		input.Lessons = append([]Lesson(nil), base.Lessons...)
		change(&input)
		got, err := PrepareCourse(current, input, func() string { return "new" }, time.Now())
		if err == nil || !reflect.DeepEqual(got, current) {
			t.Fatal("非法课时输入通过或改变源数据")
		}
	}
}

func TestCourseKeepsStableLessonIDsAndComputesOutline(t *testing.T) {
	now := time.Now().UTC()
	current := Course{ID: "course", StudentCount: 8, UpdatedAt: now}
	input := CourseInput{Title: " 新课 ", Status: "published", Lessons: []Lesson{{ID: "second", Title: "第二课", Content: "正文", Duration: 15}, {ID: "first", Title: "第一课", VideoURL: "/media/lesson.mp4", Duration: 25}}}
	got, err := PrepareCourse(current, input, func() string { return "new" }, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "新课" || got.Duration != 40 || got.LessonCount != 2 || got.Lessons[0].ID != "second" || got.Lessons[1].Sort != 2 || !got.UpdatedAt.After(now) || got.StudentCount != 8 {
		t.Fatal("课时排序、计数或身份保留错误")
	}
	got.Lessons[0].Title = "修改返回值"
	if input.Lessons[0].Title != "第二课" {
		t.Fatal("输入切片被共享")
	}
}

func TestCourseMediaAndGeneratedIDValidation(t *testing.T) {
	input := CourseInput{Title: "课程", Status: "draft", Lessons: []Lesson{{Title: "课时一"}}}
	for _, url := range []string{"//external.invalid/file", "https://name:password@example.invalid/a", "\\outside", "javascript:x"} {
		input.CoverURL = url
		if _, err := PrepareCourse(Course{}, input, func() string { return "lesson" }, time.Now()); err == nil {
			t.Fatal("无效封面地址通过")
		}
	}
	input.CoverURL = "https://media.example.invalid/image"
	input.Lessons = append(input.Lessons, Lesson{ID: "lesson", Title: "课时二"})
	if _, err := PrepareCourse(Course{}, input, func() string { return "lesson" }, time.Now()); err == nil {
		t.Fatal("课时标识冲突未拒绝")
	}
}
