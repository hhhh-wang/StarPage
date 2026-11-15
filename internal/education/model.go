package education

import "time"

type Course struct {
	ID           string    `json:"id"`
	SchoolID     string    `json:"schoolId,omitempty"`
	Title        string    `json:"title"`
	Summary      string    `json:"summary"`
	CoverURL     string    `json:"coverUrl"`
	Grade        string    `json:"grade"`
	Category     string    `json:"category"`
	Level        string    `json:"level"`
	LessonCount  int       `json:"lessonCount"`
	Duration     int       `json:"durationMinutes"`
	TeacherName  string    `json:"teacherName"`
	TeacherTitle string    `json:"teacherTitle"`
	StudentCount int       `json:"studentCount"`
	Rating       float64   `json:"rating"`
	Status       string    `json:"status"`
	Featured     bool      `json:"featured"`
	Lessons      []Lesson  `json:"lessons,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt,omitempty"`
}

type Lesson struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Duration int    `json:"durationMinutes"`
	VideoURL string `json:"videoUrl,omitempty"`
	Content  string `json:"content"`
	Sort     int    `json:"sort"`
}

type ClassGroup struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organizationId"`
	Name           string    `json:"name"`
	Grade          string    `json:"grade"`
	TeacherID      string    `json:"teacherId"`
	TeacherName    string    `json:"teacherName"`
	StudentCount   int       `json:"studentCount"`
	CourseIDs      []string  `json:"courseIds"`
	CreatedAt      time.Time `json:"createdAt"`
}

type Assignment struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organizationId"`
	ClassID        string    `json:"classId"`
	CourseID       string    `json:"courseId"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	DueAt          time.Time `json:"dueAt"`
	Status         string    `json:"status"`
	SubmittedCount int       `json:"submittedCount"`
	TotalCount     int       `json:"totalCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

type AssignmentSubmission struct {
	ID             string     `json:"id"`
	AssignmentID   string     `json:"assignmentId"`
	OrganizationID string     `json:"organizationId"`
	ClassID        string     `json:"classId"`
	StudentID      string     `json:"studentId"`
	StudentName    string     `json:"studentName"`
	WorkID         string     `json:"workId,omitempty"`
	Content        string     `json:"content"`
	Status         string     `json:"status"`
	Score          int        `json:"score"`
	Feedback       string     `json:"feedback,omitempty"`
	SubmittedAt    time.Time  `json:"submittedAt"`
	ReviewedAt     *time.Time `json:"reviewedAt,omitempty"`
	ReviewedBy     string     `json:"reviewedBy,omitempty"`
}

type OrgFeaturedWork struct {
	WorkID         string    `json:"workId"`
	OrganizationID string    `json:"organizationId"`
	Note           string    `json:"note,omitempty"`
	Sort           int       `json:"sort"`
	FeaturedBy     string    `json:"featuredBy"`
	FeaturedAt     time.Time `json:"featuredAt"`
}

type OrgExhibition struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organizationId"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	CoverURL       string    `json:"coverUrl"`
	WorkIDs        []string  `json:"workIds"`
	StartAt        time.Time `json:"startAt"`
	EndAt          time.Time `json:"endAt"`
	Status         string    `json:"status"`
	Sort           int       `json:"sort"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type StudentProgress struct {
	UserID               string    `json:"userId"`
	Name                 string    `json:"name"`
	ClassID              string    `json:"classId"`
	ActiveDays           int       `json:"activeDays"`
	WorkCount            int       `json:"workCount"`
	Completed            int       `json:"completedLessons"`
	Total                int       `json:"totalLessons"`
	SubmittedAssignments int       `json:"submittedAssignments"`
	ReviewedAssignments  int       `json:"reviewedAssignments"`
	LastActive           time.Time `json:"lastActive"`
}

type Consultation struct {
	ID         string    `json:"id"`
	RequestKey string    `json:"requestKey,omitempty"`
	School     string    `json:"school"`
	Contact    string    `json:"contact"`
	Phone      string    `json:"phone"`
	Needs      string    `json:"needs"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
}

type OrgTemplate struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organizationId"`
	Title          string    `json:"title"`
	Type           string    `json:"type"`
	Grade          string    `json:"grade"`
	Subject        string    `json:"subject"`
	Summary        string    `json:"summary"`
	Content        string    `json:"content"`
	Tags           []string  `json:"tags"`
	Status         string    `json:"status"`
	UsageCount     int       `json:"usageCount"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}
