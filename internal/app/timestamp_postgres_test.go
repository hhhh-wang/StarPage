package app

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
)

func TestPostgresNotificationTemplateUsesExactOriginalVersion(t *testing.T) {
	s, _, _ := postgresServiceFixture(t)
	ctx := context.Background()
	actor := identityRepositorySuperActor(t, s)
	legacy := time.Now().UTC().Truncate(time.Microsecond).Add(123 * time.Nanosecond)
	var original *NotificationTemplate
	input := NotificationTemplateInput{Name: "精度验证模板", Title: "原始标题", Body: "原始正文", Kind: "system"}
	if err := s.runStateStep(ctx, func() error {
		var err error
		original, err = s.UpsertNotificationTemplate(actor, "", input)
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.notificationTemplates[original.ID].UpdatedAt = legacy
		s.markDirtyLocked()
		s.mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.AdminNotificationTemplatesContext(ctx, actor)
	if err != nil || len(rows) != 1 || !rows[0].UpdatedAt.Equal(legacy) {
		t.Fatal("关系仓储未保留旧纳秒版本", err)
	}
	truncated := legacy.Truncate(time.Microsecond)
	input.ExpectedUpdatedAt = &truncated
	_, err = s.UpsertNotificationTemplate(actor, original.ID, input)
	adminStatus(t, err, http.StatusConflict)
	input.ExpectedUpdatedAt, input.Title = &rows[0].UpdatedAt, "查询后更新的标题"
	var saved *NotificationTemplate
	if err := s.runStateStep(ctx, func() error {
		var err error
		saved, err = s.UpsertNotificationTemplate(actor, original.ID, input)
		return err
	}); err != nil {
		t.Fatal("仓储查询的原版本不能用于条件保存", err)
	}
	if !saved.UpdatedAt.After(legacy) || !saved.UpdatedAt.Equal(saved.UpdatedAt.Truncate(time.Microsecond)) {
		t.Fatal("新版本未按 PostgreSQL 精度单调推进")
	}
	_, err = s.UpsertNotificationTemplate(actor, original.ID, input)
	adminStatus(t, err, http.StatusConflict)
	rows, err = s.AdminNotificationTemplatesContext(ctx, actor)
	if err != nil || !rows[0].UpdatedAt.Equal(saved.UpdatedAt) || rows[0].Title != saved.Title {
		t.Fatal("新版本读写没有保持一致", err)
	}
}

func TestPostgresCourseStatusPreservesLegacyVersionAndContent(t *testing.T) {
	s, _, _ := postgresServiceFixture(t)
	ctx := context.Background()
	actor := identityRepositorySuperActor(t, s)
	legacy := time.Now().UTC().Truncate(time.Microsecond).Add(321 * time.Nanosecond)
	var original *education.Course
	if err := s.runStateStep(ctx, func() error {
		var err error
		original, err = s.UpsertAdminCourse(actor, "", testCourseInput())
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.courses[original.ID].UpdatedAt = legacy
		s.markDirtyLocked()
		s.mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.AdminCoursesContext(ctx, actor, original.ID, "", "")
	if err != nil || len(rows) != 1 || !rows[0].Course.UpdatedAt.Equal(legacy) {
		t.Fatal("课程原版本精度未保留", err)
	}
	input := AdminCourseStatusInput{Status: "archived", ExpectedUpdatedAt: &rows[0].Course.UpdatedAt}
	var saved *education.Course
	if err := s.runStateStep(ctx, func() error {
		var err error
		saved, err = s.SetAdminCourseStatus(actor, original.ID, input)
		return err
	}); err != nil {
		t.Fatal("原课程查询版本不能用于状态更新", err)
	}
	if saved.Lessons[0].Content != "教学内容" || !saved.UpdatedAt.After(legacy) || !saved.UpdatedAt.Equal(saved.UpdatedAt.Truncate(time.Microsecond)) {
		t.Fatal("状态更新覆盖内容或未推进存储版本")
	}
	_, err = s.SetAdminCourseStatus(actor, original.ID, input)
	adminStatus(t, err, http.StatusConflict)
}
