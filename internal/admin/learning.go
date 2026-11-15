package admin

import (
	"math"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
)

type LearningOrgRow struct {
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

type LearningAnalytics struct {
	Actor          identity.Actor   `json:"-"`
	GeneratedAt    time.Time        `json:"generatedAt"`
	Organizations  int              `json:"organizations"`
	Students       int              `json:"students"`
	Teachers       int              `json:"teachers"`
	ActiveWeek     int              `json:"activeWeek"`
	ActiveMonth    int              `json:"activeMonth"`
	Works          int              `json:"works"`
	Published      int              `json:"published"`
	Courses        int              `json:"courses"`
	Assignments    int              `json:"assignments"`
	Submitted      int              `json:"submitted"`
	Reviewed       int              `json:"reviewed"`
	CompletionRate float64          `json:"completionRate"`
	Rows           []LearningOrgRow `json:"rows"`
}

type LearningInput struct {
	Organizations map[string]*identity.Organization
	Users         map[string]*identity.User
	Members       map[string]*identity.OrgMember
	Classes       map[string]*education.ClassGroup
	Courses       map[string]*education.Course
	Works         map[string]*content.Work
	PublicWorks   map[string]bool
	Assignments   map[string]*education.Assignment
	Submissions   map[string]*education.AssignmentSubmission
	Completed     map[string]map[string]map[string]time.Time
	Now           time.Time
}

func BuildLearning(input LearningInput) LearningAnalytics {
	result := LearningAnalytics{GeneratedAt: input.Now.UTC(), Rows: []LearningOrgRow{}}
	var completionSum float64
	var learningStudents int
	for _, organization := range input.Organizations {
		if organization == nil || organization.Status != identity.StatusActive {
			continue
		}
		overview := orgadmin.BuildOverview(orgadmin.OverviewInput{Organization: *organization,
			Actor: identity.Actor{OrganizationID: organization.ID, Role: "owner"}, Users: input.Users, Members: input.Members,
			Classes: input.Classes, Courses: input.Courses, Works: input.Works, PublicWorks: input.PublicWorks,
			Assignments: input.Assignments, Submissions: input.Submissions, Completed: input.Completed, Now: input.Now})
		row := LearningOrgRow{OrganizationID: organization.ID, Organization: organization.Name, Code: organization.Code,
			Students: overview.StudentCount, Teachers: overview.TeacherCount, ActiveWeek: overview.ActiveWeek, ActiveMonth: overview.ActiveMonth,
			Works: overview.WorkCount, Published: overview.Published, Courses: overview.CourseCount, CompletionRate: overview.CompletionRate}
		for _, member := range overview.Members {
			row.Submitted += member.Submitted
			row.Reviewed += member.Reviewed
			if member.Role == identity.RoleStudent && member.Total > 0 {
				completionSum += float64(member.Completed) / float64(member.Total) * 100
				learningStudents++
			}
		}
		for _, assignment := range input.Assignments {
			if assignment == nil || assignment.OrganizationID != organization.ID || assignment.Status == "draft" {
				continue
			}
			if class := input.Classes[assignment.ClassID]; class != nil && class.OrganizationID == organization.ID {
				row.Assignments++
			}
		}
		result.Rows = append(result.Rows, row)
		result.Students += row.Students
		result.Teachers += row.Teachers
		result.ActiveWeek += row.ActiveWeek
		result.ActiveMonth += row.ActiveMonth
		result.Works += row.Works
		result.Published += row.Published
		result.Courses += row.Courses
		result.Assignments += row.Assignments
		result.Submitted += row.Submitted
		result.Reviewed += row.Reviewed
	}
	result.Organizations = len(result.Rows)
	if learningStudents > 0 {
		result.CompletionRate = math.Round(completionSum/float64(learningStudents)*10) / 10
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		return result.Rows[i].Organization < result.Rows[j].Organization || result.Rows[i].Organization == result.Rows[j].Organization && result.Rows[i].OrganizationID < result.Rows[j].OrganizationID
	})
	return result
}
