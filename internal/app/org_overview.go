package app

import (
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
)

func (s *Service) orgOverviewLocked(actor identity.Actor) OrgDashboard {
	public := map[string]bool{}
	for _, publication := range s.publications {
		if s.publicationVisibleLocked(publication) {
			public[publication.WorkID] = true
		}
	}
	result := orgadmin.BuildOverview(orgadmin.OverviewInput{Organization: copyValue(*s.organizations[actor.OrganizationID]), Actor: actor,
		Users: s.users, Members: s.orgMembers, Classes: s.classes, Courses: s.courses, Works: s.works,
		PublicWorks: public, Assignments: s.assignments, Submissions: s.assignmentSubmissions,
		Completed: s.courseLessonProgress, Now: time.Now().UTC()})
	return result
}

func (s *Service) OrgDashboard(actor identity.Actor) (*OrgDashboard, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.OrgDashboardContext(ctx, actor)
}

func (s *Service) OrgDashboardContext(ctx context.Context, actor identity.Actor) (*OrgDashboard, error) {
	s.mu.RLock()
	repository := s.orgStatisticsStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadOrgOverview(ctx, actor, "dashboard.read")
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return &result.Overview, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err := s.orgActorLocked(actor, "dashboard.read")
	if err != nil {
		return nil, err
	}
	result := copyValue(s.orgOverviewLocked(actor))
	return &result, nil
}

func (s *Service) OrgLearningExport(actor identity.Actor) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.OrgLearningExportContext(ctx, actor)
}

func (s *Service) OrgLearningExportContext(ctx context.Context, actor identity.Actor) ([]byte, string, error) {
	var body []byte
	var filename string
	err := s.runStateStep(ctx, func() error {
		var err error
		body, filename, err = s.orgLearningExport(ctx, actor)
		return err
	})
	if err != nil {
		return nil, "", statisticsExportError(err)
	}
	return body, filename, nil
}

func (s *Service) orgLearningExport(ctx context.Context, actor identity.Actor) ([]byte, string, error) {
	s.mu.RLock()
	repository := s.orgStatisticsStore
	s.mu.RUnlock()
	if repository != nil {
		report, err := repository.LoadOrgOverview(ctx, actor, "learning.export")
		if err != nil {
			return nil, "", repositoryReadError(err)
		}
		actor = report.Actor
		s.mu.Lock()
		defer s.mu.Unlock()
		body, filename, err := encodeOrgLearning(report.Overview, func(id string) int64 { return report.Balances[id] })
		if err == nil {
			s.auditLocked(actor, "org.learning.export", "organization", actor.OrganizationID, fmt.Sprintf("导出本机构 %d 名有效成员学情", len(report.Overview.Members)))
			s.markDirtyLocked()
		}
		return body, filename, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "learning.export")
	if err != nil {
		return nil, "", err
	}
	report := s.orgOverviewLocked(actor)
	body, filename, err := encodeOrgLearning(report, func(id string) int64 { return s.accountViewLocked(id).Balance })
	if err != nil {
		return nil, "", err
	}
	s.auditLocked(actor, "org.learning.export", "organization", actor.OrganizationID, fmt.Sprintf("导出本机构 %d 名有效成员学情", len(report.Members)))
	s.markDirtyLocked()
	return body, filename, nil
}

func encodeOrgLearning(report orgadmin.Overview, balance func(string) int64) ([]byte, string, error) {
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{"成员ID", "姓名", "角色", "状态", "班级数", "作品数", "公开发布", "提交作业", "已点评作业", "积分余额", "最近登录", "完成课时", "分配课时", "最近活动"}); err != nil {
		return nil, "", err
	}
	for _, member := range report.Members {
		lastLogin, lastActive := "", ""
		if member.LastLogin != nil {
			lastLogin = member.LastLogin.In(chinaNow().Location()).Format("2006-01-02 15:04")
		}
		if !member.LastActive.IsZero() {
			lastActive = member.LastActive.In(chinaNow().Location()).Format("2006-01-02 15:04")
		}
		row := []string{member.UserID, member.Name, member.Role, identity.StatusActive, fmt.Sprint(len(member.ClassIDs)), fmt.Sprint(member.Works), fmt.Sprint(member.Published),
			fmt.Sprint(member.Submitted), fmt.Sprint(member.Reviewed), fmt.Sprint(balance(member.UserID)), lastLogin, fmt.Sprint(member.Completed), fmt.Sprint(member.Total), lastActive}
		for index := range row {
			row[index] = csvLiteral(row[index])
		}
		if err := writer.Write(row); err != nil {
			return nil, "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", err
	}
	return []byte("\ufeff" + builder.String()), safeFilename(report.Organization.Name) + "-学情.csv", nil
}
