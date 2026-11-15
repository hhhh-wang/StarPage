package app

import (
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type AdminLearningOrgRow = admin.LearningOrgRow
type AdminLearningAnalytics = admin.LearningAnalytics

func (s *Service) AdminLearningAnalytics() AdminLearningAnalytics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return admin.BuildLearning(s.learningInputLocked())
}

func (s *Service) learningInputLocked() admin.LearningInput {
	public := map[string]bool{}
	for _, publication := range s.publications {
		if publication != nil && s.publicationVisibleLocked(publication) {
			public[publication.WorkID] = true
		}
	}
	return admin.LearningInput{Organizations: s.organizations, Users: s.users, Members: s.orgMembers, Classes: s.classes, Courses: s.courses, Works: s.works, PublicWorks: public, Assignments: s.assignments, Submissions: s.assignmentSubmissions, Completed: s.courseLessonProgress, Now: time.Now().UTC()}
}

func (s *Service) AdminLearningAnalyticsContext(ctx context.Context, actor identity.Actor, permission string) (*AdminLearningAnalytics, error) {
	if permission != "courses.read" && permission != "courses.export" {
		return nil, apperr.Forbidden("学情读取权限无效")
	}
	s.mu.RLock()
	repository := s.statisticsStore
	if repository == nil {
		principal, err := s.contentAdminActorLocked(actor, permission)
		if err != nil {
			s.mu.RUnlock()
			return nil, err
		}
		result := admin.BuildLearning(s.learningInputLocked())
		result.Actor = principal
		s.mu.RUnlock()
		return &result, nil
	}
	s.mu.RUnlock()
	result, err := repository.LoadAdminLearning(ctx, actor, permission)
	return result, repositoryReadError(err)
}

func (s *Service) AdminLearningExport(actor identity.Actor) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.AdminLearningExportContext(ctx, actor)
}

func (s *Service) AdminLearningExportContext(ctx context.Context, actor identity.Actor) ([]byte, string, error) {
	var body []byte
	var filename string
	err := s.runStateStep(ctx, func() error {
		var err error
		body, filename, err = s.adminLearningExport(ctx, actor)
		return err
	})
	if err != nil {
		return nil, "", statisticsExportError(err)
	}
	return body, filename, nil
}

func (s *Service) adminLearningExport(ctx context.Context, actor identity.Actor) ([]byte, string, error) {
	report, err := s.AdminLearningAnalyticsContext(ctx, actor, "courses.export")
	if err != nil {
		return nil, "", err
	}
	actor = report.Actor
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	_ = writer.Write([]string{
		"机构ID", "机构", "编码", "学生", "教师", "7日活跃", "30日活跃", "作品", "已发布",
		"课程", "作业", "已提交", "已点评", "课程完成率",
	})
	for _, row := range report.Rows {
		_ = writer.Write([]string{
			csvLiteral(row.OrganizationID), csvLiteral(row.Organization), csvLiteral(row.Code),
			strconv.Itoa(row.Students), strconv.Itoa(row.Teachers), strconv.Itoa(row.ActiveWeek), strconv.Itoa(row.ActiveMonth),
			strconv.Itoa(row.Works), strconv.Itoa(row.Published), strconv.Itoa(row.Courses), strconv.Itoa(row.Assignments),
			strconv.Itoa(row.Submitted), strconv.Itoa(row.Reviewed), formatPercent(row.CompletionRate),
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", err
	}
	s.mu.Lock()
	s.auditLocked(actor, "admin.learning.export", "organization", "all",
		"导出平台学情汇总，共 "+strconv.Itoa(len(report.Rows))+" 个机构")
	s.markDirtyLocked()
	s.mu.Unlock()
	return []byte(builder.String()), "starpage-learning-analytics.csv", nil
}

func csvLiteral(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if len(trimmed) > 0 && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func formatPercent(value float64) string {
	return fmt.Sprintf("%.1f%%", value)
}
