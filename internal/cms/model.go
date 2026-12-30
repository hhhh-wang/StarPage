package cms

import "time"

const (
	ArticleBlog      = "blog"
	ArticleChangelog = "changelog"
	ArticleTutorial  = "tutorial"
)

type Article struct {
	ID           string     `json:"id"`
	Revision     int        `json:"revision,omitempty"`
	LiveRevision int        `json:"liveRevision,omitempty"`
	LiveSlug     string     `json:"liveSlug,omitempty"`
	LiveTitle    string     `json:"liveTitle,omitempty"`
	Type         string     `json:"type"`
	Title        string     `json:"title"`
	Slug         string     `json:"slug"`
	Summary      string     `json:"summary"`
	Content      string     `json:"content"`
	CoverURL     string     `json:"coverUrl"`
	Tags         []string   `json:"tags"`
	Status       string     `json:"status"`
	ScheduledAt  *time.Time `json:"scheduledAt,omitempty"`
	SEOKeywords  string     `json:"seoKeywords,omitempty"`
	AuthorID     string     `json:"authorId,omitempty"`
	AuthorName   string     `json:"authorName,omitempty"`
	SubmittedAt  *time.Time `json:"submittedAt,omitempty"`
	ReviewedAt   *time.Time `json:"reviewedAt,omitempty"`
	ReviewedBy   string     `json:"reviewedBy,omitempty"`
	ReviewNote   string     `json:"reviewNote,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	PublishedAt  time.Time  `json:"publishedAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`

	// 以下字段随应用快照保存。管理端只返回在线版摘要，公开端只读取已发布内容。
	Live              *Article `json:"live,omitempty"`
	RevisionEditorID  string   `json:"revisionEditorId,omitempty"`
	SubmittedBy       string   `json:"submittedBy,omitempty"`
	ScheduledRevision int      `json:"scheduledRevision,omitempty"`
}

type Banner struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle"`
	ImageURL  string `json:"imageUrl"`
	Link      string `json:"link"`
	Placement string `json:"placement"`
	Sort      int    `json:"sort"`
	Enabled   bool   `json:"enabled"`
}

type Topic struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CoverURL    string    `json:"coverUrl"`
	WorkIDs     []string  `json:"workIds"`
	Sort        int       `json:"sort"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type TopicInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	CoverURL    string   `json:"coverUrl"`
	WorkIDs     []string `json:"workIds"`
	Sort        int      `json:"sort"`
	Enabled     *bool    `json:"enabled"`
}

type Activity struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	CoverURL         string    `json:"coverUrl"`
	Level            string    `json:"level"`
	Kind             string    `json:"kind"`
	Summary          string    `json:"summary"`
	Content          string    `json:"content"`
	Location         string    `json:"location"`
	StartAt          time.Time `json:"startAt"`
	EndAt            time.Time `json:"endAt"`
	SignupCount      int       `json:"signupCount"`
	Capacity         int       `json:"capacity"`
	Status           string    `json:"status"`
	Featured         bool      `json:"featured"`
	AllowSubmissions bool      `json:"allowSubmissions"`
	JudgingCriteria  string    `json:"judgingCriteria,omitempty"`
}

type ActivitySignup struct {
	ReviewNote string    `json:"reviewNote,omitempty"`
	ID         string    `json:"id"`
	ActivityID string    `json:"activityId"`
	UserID     string    `json:"userId,omitempty"`
	Name       string    `json:"name"`
	School     string    `json:"school,omitempty"`
	Contact    string    `json:"contact"`
	Phone      string    `json:"phone"`
	Status     string    `json:"status"`
	Note       string    `json:"note,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type ActivityJudgeScore struct {
	JudgeID   string    `json:"judgeId"`
	JudgeName string    `json:"judgeName"`
	Score     int       `json:"score"`
	Comment   string    `json:"comment,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ActivitySubmission struct {
	ID            string               `json:"id"`
	ActivityID    string               `json:"activityId"`
	UserID        string               `json:"userId"`
	UserName      string               `json:"userName"`
	PublicationID string               `json:"publicationId"`
	WorkID        string               `json:"workId"`
	Title         string               `json:"title"`
	CoverURL      string               `json:"coverUrl"`
	Status        string               `json:"status"`
	Note          string               `json:"note,omitempty"`
	ReviewNote    string               `json:"reviewNote,omitempty"`
	AverageScore  float64              `json:"averageScore"`
	JudgeCount    int                  `json:"judgeCount"`
	Scores        []ActivityJudgeScore `json:"scores,omitempty"`
	CreatedAt     time.Time            `json:"createdAt"`
	UpdatedAt     time.Time            `json:"updatedAt"`
}

type ActivityLeaderboardEntry struct {
	Rank          int     `json:"rank"`
	SubmissionID  string  `json:"submissionId"`
	PublicationID string  `json:"publicationId"`
	UserName      string  `json:"userName"`
	Title         string  `json:"title"`
	CoverURL      string  `json:"coverUrl"`
	AverageScore  float64 `json:"averageScore"`
	JudgeCount    int     `json:"judgeCount"`
}

type FAQ struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Sort     int    `json:"sort"`
}

type Notice struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Level     string    `json:"level"`
	Link      string    `json:"link,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type Feedback struct {
	ID        string          `json:"id"`
	UserID    string          `json:"userId"`
	UserName  string          `json:"userName"`
	Content   string          `json:"content"`
	Contact   string          `json:"contact"`
	Images    []string        `json:"images"`
	Status    string          `json:"status"`
	Reply     string          `json:"reply,omitempty"`
	Replies   []FeedbackReply `json:"replies,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type FeedbackReply struct {
	Body      string    `json:"body"`
	ActorName string    `json:"actorName"`
	CreatedAt time.Time `json:"createdAt"`
}

type HomeContent struct {
	HeroTitle      string `json:"heroTitle"`
	HeroSubtitle   string `json:"heroSubtitle"`
	HeroImageURL   string `json:"heroImageUrl"`
	FeaturedWorks  any    `json:"featuredWorks"`
	Banners        any    `json:"banners"`
	LatestArticles any    `json:"latestArticles"`
	Stats          any    `json:"stats"`
	Activities     any    `json:"activities"`
}
