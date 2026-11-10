package app

import (
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type AdminLearningOrgRow struct {
	OrganizationID string  `json:"organizationId"`
	Organization   string  `json:"organization"`
	Code           string  `json:"code"`
	Students       int     `json:"students"`
	Teachers       int     `json:"teachers"`
	ActiveWeek     int     `json:"activeWeek"`
	ActiveMonth    int     `json:"activeMonth"`
	Works          int     `json:"works"`
	Published      int     `json:"published"`
	Courses        int     `json:"courses"`
	Assignments    int     `json:"assignments"`
	Submitted      int     `json:"submitted"`
	Reviewed       int     `json:"reviewed"`
	CompletionRate float64 `json:"completionRate"`
}

type AdminLearningAnalytics struct {
	GeneratedAt    time.Time             `json:"generatedAt"`
	Organizations  int                   `json:"organizations"`
	Students       int                   `json:"students"`
	Teachers       int                   `json:"teachers"`
	ActiveWeek     int                   `json:"activeWeek"`
	ActiveMonth    int                   `json:"activeMonth"`
	Works          int                   `json:"works"`
	Published      int                   `json:"published"`
	Courses        int                   `json:"courses"`
	Assignments    int                   `json:"assignments"`
	Submitted      int                   `json:"submitted"`
	Reviewed       int                   `json:"reviewed"`
	CompletionRate float64               `json:"completionRate"`
	Rows           []AdminLearningOrgRow `json:"rows"`
}

func (s *Service) AdminLearningAnalytics() AdminLearningAnalytics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	report := AdminLearningAnalytics{GeneratedAt: now, Rows: make([]AdminLearningOrgRow, 0, len(s.organizations))}
	completionTotal := 0.0
	for _, organization := range s.organizations {
		row := AdminLearningOrgRow{OrganizationID: organization.ID, Organization: organization.Name, Code: organization.Code}
		memberIDs := map[string]bool{}
		coursesByClass := map[string][]string{}
		for _, class := range s.classes {
			if class.OrganizationID == organization.ID {
				coursesByClass[class.ID] = append([]string(nil), class.CourseIDs...)
			}
		}
		for _, member := range s.orgMembers {
			if member.OrganizationID != organization.ID || member.Status != identity.StatusActive {
				continue
			}
			memberIDs[member.UserID] = true
			switch member.Role {
			case identity.RoleStudent:
				row.Students++
			case identity.RoleTeacher:
				row.Teachers++
			}
			user := s.users[member.UserID]
			if user == nil {
				continue
			}
			lastActive := user.CreatedAt
			if user.LastLoginAt != nil && user.LastLoginAt.After(lastActive) {
				lastActive = *user.LastLoginAt
			}
			if !lastActive.Before(now.AddDate(0, 0, -7)) {
				row.ActiveWeek++
			}
			if !lastActive.Before(now.AddDate(0, -1, 0)) {
				row.ActiveMonth++
			}
		}
		memberCompletionTotal, memberCompletionCount := 0.0, 0
		for userID := range memberIDs {
			completed, total := 0, 0
			if member := s.orgMemberLocked(organization.ID, userID); member != nil {
				for _, classID := range member.ClassIDs {
					for _, courseID := range coursesByClass[classID] {
						if course := s.courses[courseID]; course != nil {
							total += len(course.Lessons)
							if progress := s.courseLessonProgress[userID][courseID]; progress != nil {
								completed += len(progress)
							}
						}
					}
				}
			}
			if total > 0 {
				memberCompletionTotal += math.Min(100, float64(completed)/float64(total)*100)
				memberCompletionCount++
			}
		}
		if memberCompletionCount > 0 {
			row.CompletionRate = math.Round(memberCompletionTotal/float64(memberCompletionCount)*10) / 10
			completionTotal += row.CompletionRate
		}
		for _, work := range s.works {
			if work.DeletedAt != nil || !memberIDs[work.OwnerID] {
				continue
			}
			row.Works++
			if work.Status == content.StatusPublished {
				row.Published++
			}
		}
		for _, course := range s.courses {
			if course.SchoolID == organization.ID {
				row.Courses++
			}
		}
		for _, assignment := range s.assignments {
			if assignment.OrganizationID == organization.ID {
				row.Assignments++
			}
		}
		for _, submission := range s.assignmentSubmissions {
			if submission.OrganizationID != organization.ID {
				continue
			}
			row.Submitted++
			if submission.Status == "reviewed" {
				row.Reviewed++
			}
		}
		report.Students += row.Students
		report.Teachers += row.Teachers
		report.ActiveWeek += row.ActiveWeek
		report.ActiveMonth += row.ActiveMonth
		report.Works += row.Works
		report.Published += row.Published
		report.Courses += row.Courses
		report.Assignments += row.Assignments
		report.Submitted += row.Submitted
		report.Reviewed += row.Reviewed
		report.Rows = append(report.Rows, row)
	}
	report.Organizations = len(report.Rows)
	if len(report.Rows) > 0 {
		report.CompletionRate = math.Round(completionTotal/float64(len(report.Rows))*10) / 10
	}
	sort.SliceStable(report.Rows, func(i, j int) bool { return report.Rows[i].Organization < report.Rows[j].Organization })
	return report
}

func (s *Service) AdminLearningExport(actor identity.Actor) ([]byte, string, error) {
	report := s.AdminLearningAnalytics()
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	_ = writer.Write([]string{
		"机构ID", "机构", "编码", "学生", "教师", "7日活跃", "30日活跃", "作品", "已发布",
		"课程", "作业", "已提交", "已点评", "课程完成率",
	})
	for _, row := range report.Rows {
		_ = writer.Write([]string{
			row.OrganizationID, row.Organization, row.Code,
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
	s.mu.Unlock()
	return []byte(builder.String()), "starpage-learning-analytics.csv", nil
}

func formatPercent(value float64) string {
	return fmt.Sprintf("%.1f%%", value)
}
