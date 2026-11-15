package orgadmin

import (
	"math"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type ClassActivity struct {
	ClassID              string    `json:"classId"`
	UserID               string    `json:"userId"`
	Name                 string    `json:"name"`
	StudentCount         int       `json:"studentCount"`
	ActiveWeek           int       `json:"activeWeek"`
	ActiveDays           int       `json:"activeDays"`
	WorkCount            int       `json:"workCount"`
	CompletedLessons     int       `json:"completedLessons"`
	TotalLessons         int       `json:"totalLessons"`
	SubmittedAssignments int       `json:"submittedAssignments"`
	ReviewedAssignments  int       `json:"reviewedAssignments"`
	LastActive           time.Time `json:"lastActive"`
}

type MemberLearning struct {
	UserID     string
	Name       string
	Role       string
	ClassIDs   []string
	Works      int
	Published  int
	Completed  int
	Total      int
	Submitted  int
	Reviewed   int
	LastActive time.Time
	LastLogin  *time.Time
}

type Overview struct {
	Organization     identity.Organization `json:"organization"`
	Scope            string                `json:"scope"`
	GeneratedAt      time.Time             `json:"generatedAt"`
	TeacherCount     int                   `json:"teacherCount"`
	StudentCount     int                   `json:"studentCount"`
	ClassCount       int                   `json:"classCount"`
	CourseCount      int                   `json:"courseCount"`
	WorkCount        int                   `json:"workCount"`
	Published        int                   `json:"published"`
	ActiveToday      int                   `json:"activeToday"`
	ActiveWeek       int                   `json:"activeWeek"`
	ActiveMonth      int                   `json:"activeMonth"`
	CompletionRate   float64               `json:"completionRate"`
	LearningStudents int                   `json:"learningStudents"`
	PointsQuota      int64                 `json:"pointsQuota"`
	PointsUsed       int64                 `json:"pointsUsed"`
	RecentWorks      []content.Work        `json:"recentWorks"`
	ClassActivity    []ClassActivity       `json:"classActivity"`
	Members          []MemberLearning      `json:"-"`
}

type OverviewInput struct {
	Organization identity.Organization
	Actor        identity.Actor
	Users        map[string]*identity.User
	Members      map[string]*identity.OrgMember
	Classes      map[string]*education.ClassGroup
	Courses      map[string]*education.Course
	Works        map[string]*content.Work
	PublicWorks  map[string]bool
	Assignments  map[string]*education.Assignment
	Submissions  map[string]*education.AssignmentSubmission
	Completed    map[string]map[string]map[string]time.Time
	Now          time.Time
}

func BuildOverview(input OverviewInput) Overview {
	result := Overview{Organization: input.Organization, Scope: "organization", GeneratedAt: input.Now.UTC(), PointsQuota: input.Organization.QuotaPoints, PointsUsed: input.Organization.UsedPoints, RecentWorks: []content.Work{}, ClassActivity: []ClassActivity{}, Members: []MemberLearning{}}
	classes := map[string]*education.ClassGroup{}
	for _, class := range input.Classes {
		if class != nil && class.OrganizationID == input.Organization.ID {
			classes[class.ID] = class
		}
	}
	if input.Actor.Role == identity.RoleTeacher {
		result.Scope = "classes"
		assigned := map[string]bool{}
		for _, member := range input.Members {
			if validMember(input, member) && member.UserID == input.Actor.UserID && member.Role == identity.RoleTeacher {
				for _, id := range member.ClassIDs {
					if classes[id] != nil {
						assigned[id] = true
					}
				}
			}
		}
		for id, class := range classes {
			if class.TeacherID == input.Actor.UserID {
				assigned[id] = true
			}
		}
		for id := range classes {
			if !assigned[id] {
				delete(classes, id)
			}
		}
	}
	memberClasses := map[string]map[string]bool{}
	for _, member := range input.Members {
		if !validMember(input, member) {
			continue
		}
		if result.Scope == "classes" && member.Role == identity.RoleTeacher && member.UserID != input.Actor.UserID {
			continue
		}
		if memberClasses[member.UserID] == nil {
			memberClasses[member.UserID] = map[string]bool{}
		}
		for _, id := range member.ClassIDs {
			if classes[id] != nil {
				memberClasses[member.UserID][id] = true
			}
		}
	}
	if result.Scope == "classes" {
		for id, assigned := range memberClasses {
			if id != input.Actor.UserID && len(assigned) == 0 {
				delete(memberClasses, id)
			}
		}
	}
	workCounts, publishedCounts := map[string]int{}, map[string]int{}
	lastWork := map[string]time.Time{}
	for _, work := range input.Works {
		if work == nil || work.DeletedAt != nil || work.CreatedAt.After(input.Now) || memberClasses[work.OwnerID] == nil {
			continue
		}
		result.WorkCount++
		workCounts[work.OwnerID]++
		if input.PublicWorks[work.ID] {
			result.Published++
			publishedCounts[work.OwnerID]++
		}
		if !work.UpdatedAt.After(input.Now) && work.UpdatedAt.After(lastWork[work.OwnerID]) {
			lastWork[work.OwnerID] = work.UpdatedAt
		}
		result.RecentWorks = append(result.RecentWorks, *work)
	}
	sort.SliceStable(result.RecentWorks, func(i, j int) bool {
		return result.RecentWorks[i].UpdatedAt.After(result.RecentWorks[j].UpdatedAt) || result.RecentWorks[i].UpdatedAt.Equal(result.RecentWorks[j].UpdatedAt) && result.RecentWorks[i].ID < result.RecentWorks[j].ID
	})
	if len(result.RecentWorks) > 6 {
		result.RecentWorks = result.RecentWorks[:6]
	}
	completionSum, completionStudents := 0.0, 0
	assignedCourses := map[string]bool{}
	for userID, assignedClasses := range memberClasses {
		user := input.Users[userID]
		row := MemberLearning{UserID: userID, Name: user.Nickname, Role: user.Role, ClassIDs: []string{}, Works: workCounts[userID], Published: publishedCounts[userID], LastLogin: user.LastLoginAt}
		for id := range assignedClasses {
			row.ClassIDs = append(row.ClassIDs, id)
		}
		sort.Strings(row.ClassIDs)
		if user.Role == identity.RoleTeacher {
			result.TeacherCount++
		} else {
			result.StudentCount++
			seenCourses := map[string]bool{}
			for classID := range assignedClasses {
				for _, courseID := range classes[classID].CourseIDs {
					course := input.Courses[courseID]
					if !readableCourse(course, input.Organization.ID) || seenCourses[courseID] {
						continue
					}
					seenCourses[courseID], assignedCourses[courseID] = true, true
					progress := education.CourseProgress(*course, observedCompletions(input.Completed[userID][courseID], input.Now))
					row.Completed += progress.CompletedLessons
					row.Total += progress.TotalLessons
					for _, lessonID := range progress.CompletedLessonIDs {
						completedAt := input.Completed[userID][courseID][lessonID]
						if !completedAt.After(input.Now) && completedAt.After(row.LastActive) {
							row.LastActive = completedAt
						}
					}
				}
			}
			if row.Total > 0 {
				completionSum += float64(row.Completed) / float64(row.Total) * 100
				completionStudents++
			}
		}
		for _, submission := range input.Submissions {
			if user.Role != identity.RoleStudent || !validSubmission(input, submission, userID, assignedClasses) {
				continue
			}
			row.Submitted++
			if submission.Status == "reviewed" {
				row.Reviewed++
			}
			if !submission.SubmittedAt.After(input.Now) && submission.SubmittedAt.After(row.LastActive) {
				row.LastActive = submission.SubmittedAt
			}
		}
		if user.LastLoginAt != nil && !user.LastLoginAt.After(input.Now) && user.LastLoginAt.After(row.LastActive) {
			row.LastActive = *user.LastLoginAt
		}
		if lastWork[userID].After(row.LastActive) {
			row.LastActive = lastWork[userID]
		}
		if !row.LastActive.IsZero() {
			if !row.LastActive.Before(input.Now.Add(-24 * time.Hour)) {
				result.ActiveToday++
			}
			if !row.LastActive.Before(input.Now.AddDate(0, 0, -7)) {
				result.ActiveWeek++
			}
			if !row.LastActive.Before(input.Now.AddDate(0, 0, -30)) {
				result.ActiveMonth++
			}
		}
		result.Members = append(result.Members, row)
	}
	sort.Slice(result.Members, func(i, j int) bool { return result.Members[i].UserID < result.Members[j].UserID })
	for _, class := range classes {
		row := ClassActivity{ClassID: class.ID, UserID: class.ID, Name: class.Name}
		for _, member := range result.Members {
			if member.Role != identity.RoleStudent || !memberClasses[member.UserID][class.ID] {
				continue
			}
			row.StudentCount++
			row.WorkCount += member.Works
			if !member.LastActive.IsZero() && !member.LastActive.Before(input.Now.AddDate(0, 0, -7)) {
				row.ActiveWeek++
			}
			if member.LastActive.After(row.LastActive) {
				row.LastActive = member.LastActive
			}
			seenCourses := map[string]bool{}
			for _, courseID := range class.CourseIDs {
				course := input.Courses[courseID]
				if !readableCourse(course, input.Organization.ID) || seenCourses[courseID] {
					continue
				}
				seenCourses[courseID], assignedCourses[courseID] = true, true
				progress := education.CourseProgress(*course, observedCompletions(input.Completed[member.UserID][courseID], input.Now))
				row.CompletedLessons += progress.CompletedLessons
				row.TotalLessons += progress.TotalLessons
			}
			for _, submission := range input.Submissions {
				if submission != nil && submission.ClassID == class.ID && validSubmission(input, submission, member.UserID, memberClasses[member.UserID]) {
					row.SubmittedAssignments++
					if submission.Status == "reviewed" {
						row.ReviewedAssignments++
					}
				}
			}
		}
		row.ActiveDays = row.ActiveWeek
		result.ClassActivity = append(result.ClassActivity, row)
		for _, id := range class.CourseIDs {
			if readableCourse(input.Courses[id], input.Organization.ID) {
				assignedCourses[id] = true
			}
		}
	}
	sort.Slice(result.ClassActivity, func(i, j int) bool { return result.ClassActivity[i].ClassID < result.ClassActivity[j].ClassID })
	result.ClassCount = len(classes)
	if result.Scope == "classes" {
		result.CourseCount = len(assignedCourses)
	} else {
		for _, course := range input.Courses {
			if course != nil && course.SchoolID == input.Organization.ID {
				result.CourseCount++
			}
		}
	}
	if completionStudents > 0 {
		result.CompletionRate = math.Round(completionSum/float64(completionStudents)*10) / 10
	}
	result.LearningStudents = completionStudents
	return result
}

func validMember(input OverviewInput, member *identity.OrgMember) bool {
	if member == nil {
		return false
	}
	user := input.Users[member.UserID]
	return member.OrganizationID == input.Organization.ID && member.Status == identity.StatusActive && user != nil && user.Status == identity.StatusActive && user.DeletedAt == nil && !user.CreatedAt.After(input.Now) && user.OrganizationID == input.Organization.ID && user.Role == member.Role && (user.Role == identity.RoleTeacher || user.Role == identity.RoleStudent)
}

func readableCourse(course *education.Course, organizationID string) bool {
	return course != nil && course.Status == "published" && (course.SchoolID == "" || course.SchoolID == organizationID)
}

func validSubmission(input OverviewInput, submission *education.AssignmentSubmission, userID string, classIDs map[string]bool) bool {
	if submission == nil {
		return false
	}
	assignment := input.Assignments[submission.AssignmentID]
	return submission.StudentID == userID && submission.OrganizationID == input.Organization.ID && classIDs[submission.ClassID] && !submission.SubmittedAt.After(input.Now) && assignment != nil && assignment.OrganizationID == input.Organization.ID && assignment.ClassID == submission.ClassID && assignment.Status != "draft" && (submission.Status == "submitted" || submission.Status == "reviewed")
}

func observedCompletions(values map[string]time.Time, now time.Time) map[string]time.Time {
	result := map[string]time.Time{}
	for id, completed := range values {
		if !completed.After(now) {
			result[id] = completed
		}
	}
	return result
}
