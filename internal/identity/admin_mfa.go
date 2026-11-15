package identity

import (
	"context"
	"time"
)

const AdminMFAEnrollmentToken = "admin-mfa-enrollment"

type AdminMFAFactor struct {
	AdminID      string     `json:"adminId"`
	Ciphertext   string     `json:"ciphertext"`
	LastCounter  int64      `json:"lastCounter"`
	Required     bool       `json:"required"`
	LegacyConfig bool       `json:"legacyConfig"`
	EnrolledAt   *time.Time `json:"enrolledAt,omitempty"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type AdminMFAEnrollment struct {
	ID             string     `json:"id"`
	AdminID        string     `json:"adminId"`
	Ciphertext     string     `json:"ciphertext"`
	TokenHash      string     `json:"tokenHash"`
	AuthVersion    int64      `json:"authVersion"`
	SessionVersion int64      `json:"sessionVersion"`
	Purpose        string     `json:"purpose"`
	RequestKey     string     `json:"requestKey"`
	RequestHash    string     `json:"requestHash"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	CreatedAt      time.Time  `json:"createdAt"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
}

type AdminMFAStatus struct {
	Enabled          bool       `json:"enabled"`
	Required         bool       `json:"required"`
	NeedsMigration   bool       `json:"needsMigration"`
	EnrolledAt       *time.Time `json:"enrolledAt,omitempty"`
	EnrollmentID     string     `json:"enrollmentId,omitempty"`
	EnrollmentStatus string     `json:"enrollmentStatus,omitempty"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
}

type AdminMFASetup struct {
	EnrollmentID string    `json:"enrollmentId"`
	Token        string    `json:"token"`
	Secret       string    `json:"secret"`
	Account      string    `json:"account"`
	Issuer       string    `json:"issuer"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

type AdminMFABeginInput struct {
	Password   string `json:"password"`
	Code       string `json:"code"`
	RequestKey string `json:"requestKey"`
}

type AdminMFAConfirmInput struct {
	Code       string `json:"code"`
	RequestKey string `json:"requestKey"`
	RequestID  string `json:"-"`
}

type AdminMFADisableInput struct {
	Password   string `json:"password"`
	Code       string `json:"code"`
	Reason     string `json:"reason"`
	RequestKey string `json:"requestKey"`
}

type AdminAuthenticationInput struct {
	Username      string `json:"username"`
	Password      string `json:"password"`
	TwoFactorCode string `json:"twoFactorCode"`
	RequestKey    string `json:"requestKey"`
	IP            string `json:"ip"`
	RequestID     string `json:"-"`
}

type AdminAuthenticationResult struct {
	RequestKey string    `json:"requestKey"`
	Username   string    `json:"username"`
	Admin      *Admin    `json:"admin,omitempty"`
	Access     *Claims   `json:"access,omitempty"`
	Refresh    *Claims   `json:"refresh,omitempty"`
	Enrollment *Claims   `json:"enrollment,omitempty"`
	Status     int       `json:"status"`
	Code       int       `json:"code"`
	Message    string    `json:"message"`
	CreatedAt  time.Time `json:"createdAt"`
}

type StoredAdminAuthentication struct {
	AdminAuthenticationResult
	Digest string `json:"digest"`
}

type AdminMFACommandReceipt struct {
	AdminID      string         `json:"adminId"`
	RequestKey   string         `json:"requestKey"`
	Digest       string         `json:"digest"`
	Operation    string         `json:"operation"`
	EnrollmentID string         `json:"enrollmentId,omitempty"`
	Result       AdminMFAStatus `json:"result"`
	HTTPStatus   int            `json:"httpStatus"`
	Code         int            `json:"code"`
	Message      string         `json:"message"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type AdminAuthenticationRuntime struct {
	Tokens     *TokenManager
	Cipher     *MFACipher
	LegacyCode string
	RequireMFA bool
}

type AdminAuthenticationCommands interface {
	AuthenticateAdmin(context.Context, AdminAuthenticationInput, AdminAuthenticationRuntime) (*AdminAuthenticationResult, error)
	BeginAdminMFA(context.Context, Actor, AdminMFABeginInput, AdminAuthenticationRuntime) (*AdminMFAEnrollment, *Claims, error)
	ConfirmAdminMFA(context.Context, Claims, AdminMFAConfirmInput, AdminAuthenticationRuntime) (*AdminMFAStatus, error)
	DisableAdminMFA(context.Context, Actor, AdminMFADisableInput, AdminAuthenticationRuntime) (*AdminMFAStatus, error)
	LoadAdminMFAStatus(context.Context, Actor) (*AdminMFAStatus, error)
	LoadAdminMFAEnrollment(context.Context, Claims, AdminAuthenticationRuntime) (*AdminMFAEnrollment, string, error)
	RefreshAdminAuthentication(context.Context, Claims, AdminAuthenticationRuntime) (*AdminAuthenticationResult, error)
	LogoutAdminAuthentication(context.Context, Actor) (bool, error)
	LoadCurrentAdmin(context.Context, Actor) (*Admin, error)
}

type AdminMFARequirement interface {
	RequireAdminMFA(context.Context) error
}

type AdminMFAEnrollmentStatusRepository interface {
	LoadAdminMFAEnrollmentStatus(context.Context, Claims, AdminAuthenticationRuntime) (*AdminMFAStatus, error)
}
