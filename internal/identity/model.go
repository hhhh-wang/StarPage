package identity

import "time"

const (
	RoleVisitor       = "visitor"
	RoleUser          = "user"
	RoleMember        = "member"
	RoleTeacher       = "teacher"
	RoleStudent       = "student"
	RoleOrgAdmin      = "org_admin"
	StatusActive      = "active"
	StatusDisabled    = "disabled"
	StatusPending     = "pending"
	AgreementVersion  = "2026-01"
	NotificationKind  = "notification"
	SessionKindAccess = "access"
)

type User struct {
	ID                       string     `json:"id"`
	Phone                    string     `json:"phone"`
	Email                    string     `json:"email,omitempty"`
	Nickname                 string     `json:"nickname"`
	AvatarURL                string     `json:"avatarUrl,omitempty"`
	Bio                      string     `json:"bio,omitempty"`
	Role                     string     `json:"role"`
	Status                   string     `json:"status"`
	KidMode                  bool       `json:"kidMode"`
	Minor                    bool       `json:"minor"`
	InviteCode               string     `json:"inviteCode,omitempty"`
	InvitedBy                string     `json:"invitedBy,omitempty"`
	ChannelID                string     `json:"channelId,omitempty"`
	AgreementVersion         string     `json:"agreementVersion,omitempty"`
	AgreementAcceptedAt      *time.Time `json:"agreementAcceptedAt,omitempty"`
	LastDailyCheckinAt       *time.Time `json:"lastDailyCheckinAt,omitempty"`
	OrganizationID           string     `json:"organizationId,omitempty"`
	CreatedAt                time.Time  `json:"createdAt"`
	UpdatedAt                time.Time  `json:"updatedAt"`
	LastLoginAt              *time.Time `json:"lastLoginAt,omitempty"`
	PasswordChangeRequired   bool       `json:"-"`
	FailedLoginAttempts      int        `json:"-"`
	LockedUntil              *time.Time `json:"-"`
	ConsecutiveCheckinDays   int        `json:"consecutiveCheckinDays"`
	PreferredContentLanguage string     `json:"preferredContentLanguage"`
	ExportWatermark          string     `json:"exportWatermark,omitempty"`
	RateLimitedUntil         *time.Time `json:"rateLimitedUntil,omitempty"`
	RateLimitReason          string     `json:"rateLimitReason,omitempty"`
	DeletedAt                *time.Time `json:"-"`
}

type Notification struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link,omitempty"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
}

type Admin struct {
	ID             string     `json:"id"`
	Username       string     `json:"username"`
	DisplayName    string     `json:"displayName"`
	Role           string     `json:"role"`
	Status         string     `json:"status"`
	TwoFactor      bool       `json:"twoFactor"`
	TwoFactorMode  string     `json:"twoFactorMode,omitempty"`
	LastLoginAt    *time.Time `json:"lastLoginAt,omitempty"`
	LastLoginIP    string     `json:"lastLoginIp,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	SessionVersion int64      `json:"sessionVersion,omitempty"`
	Permissions    []string   `json:"permissions"`
	AllowDataScope string     `json:"dataScope"`
}

type Organization struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Code          string       `json:"code"`
	Contact       string       `json:"contact"`
	Phone         string       `json:"phone"`
	BrandColor    string       `json:"brandColor"`
	Status        string       `json:"status"`
	QuotaPoints   int64        `json:"quotaPoints"`
	UsedPoints    int64        `json:"usedPoints"`
	StorageQuota  int64        `json:"storageQuotaMb"`
	PlanID        string       `json:"planId,omitempty"`
	PlanName      string       `json:"planName,omitempty"`
	PlanExpiresAt *time.Time   `json:"planExpiresAt,omitempty"`
	CreatedAt     time.Time    `json:"createdAt"`
	UpdatedAt     time.Time    `json:"updatedAt"`
	MinorPolicy   *MinorPolicy `json:"minorPolicy,omitempty"`
}

type MinorPolicy struct {
	AllowSelfPublish     bool `json:"allowSelfPublish"`
	AllowVoiceClone      bool `json:"allowVoiceClone"`
	AllowUpload          bool `json:"allowUpload"`
	DailyGenerationLimit int  `json:"dailyGenerationLimit"`
}

type OrgMember struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organizationId"`
	UserID           string    `json:"userId"`
	Role             string    `json:"role"`
	Status           string    `json:"status"`
	ClassIDs         []string  `json:"classIds,omitempty"`
	Title            string    `json:"title,omitempty"`
	GuardianName     string    `json:"guardianName,omitempty"`
	GuardianPhone    string    `json:"guardianPhone,omitempty"`
	GuardianRelation string    `json:"guardianRelation,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type OrgAdmin struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organizationId"`
	Username       string     `json:"username"`
	DisplayName    string     `json:"displayName"`
	Role           string     `json:"role"`
	Status         string     `json:"status"`
	LastLoginAt    *time.Time `json:"lastLoginAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type Actor struct {
	UserID         string
	AdminID        string
	OrganizationID string
	Role           string
	DisplayName    string
	TokenID        string
	IP             string
	RequestID      string
}

type SessionInfo struct {
	ID         string    `json:"id"`
	Device     string    `json:"device"`
	IP         string    `json:"ip"`
	Location   string    `json:"location"`
	UserAgent  string    `json:"userAgent,omitempty"`
	Current    bool      `json:"current"`
	LastActive time.Time `json:"lastActive"`
	CreatedAt  time.Time `json:"createdAt"`
}

type SessionRecord struct {
	ID             string     `json:"id"`
	Kind           string     `json:"kind,omitempty"`
	UserID         string     `json:"userId,omitempty"`
	AdminID        string     `json:"adminId,omitempty"`
	OrgAdminID     string     `json:"orgAdminId,omitempty"`
	OrganizationID string     `json:"organizationId,omitempty"`
	AccessJTI      string     `json:"accessJti"`
	RefreshJTI     string     `json:"refreshJti"`
	Device         string     `json:"device"`
	IP             string     `json:"ip"`
	UserAgent      string     `json:"userAgent"`
	CreatedAt      time.Time  `json:"createdAt"`
	LastActive     time.Time  `json:"lastActive"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	RevokedAt      *time.Time `json:"revokedAt,omitempty"`
}

type Agreement struct {
	Version     string    `json:"version"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	EffectiveAt time.Time `json:"effectiveAt"`
}

type DeletionRequest struct {
	ID          string     `json:"id"`
	UserID      string     `json:"userId"`
	Status      string     `json:"status"`
	Reason      string     `json:"reason,omitempty"`
	RequestedAt time.Time  `json:"requestedAt"`
	ScheduledAt time.Time  `json:"scheduledAt"`
	CanceledAt  *time.Time `json:"canceledAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

type GuardianConsent struct {
	ID            string     `json:"id"`
	MinorUserID   string     `json:"minorUserId"`
	GuardianName  string     `json:"guardianName"`
	GuardianPhone string     `json:"guardianPhone"`
	Relationship  string     `json:"relationship"`
	Scopes        []string   `json:"scopes"`
	PolicyVersion string     `json:"policyVersion"`
	Status        string     `json:"status"`
	VerifiedAt    time.Time  `json:"verifiedAt"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	RevokedAt     *time.Time `json:"revokedAt,omitempty"`
}
