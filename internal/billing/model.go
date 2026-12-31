package billing

import "time"

const (
	PlanFree                 = "free"
	PlanExperience           = "experience"
	PlanEnjoy                = "enjoy"
	PlanOmni                 = "omni"
	PlanEducation            = "education"
	OrderPending             = "pending"
	OrderPaid                = "paid"
	OrderRefunded            = "refunded"
	OrderClosed              = "closed"
	OrderRefundRequested     = "refund_requested"
	OrderRefundFirstApproved = "refund_finance_approved"
	LedgerGrant              = "grant"
	LedgerReserve            = "reserve"
	LedgerSettle             = "settle"
	LedgerRelease            = "release"
	LedgerExpire             = "expire"
	LedgerAdjust             = "adjust"
	LedgerRefund             = "refund"
	MemberGrant              = "会员积分"
	RechargeGrant            = "积分充值"
	CouponFixed              = "fixed"
	CouponPercent            = "percent"
)

type Account struct {
	UserID         string     `json:"userId"`
	Balance        int64      `json:"balance"`
	Held           int64      `json:"held"`
	LifetimeEarned int64      `json:"lifetimeEarned"`
	LifetimeSpent  int64      `json:"lifetimeSpent"`
	ExpiringSoon   int64      `json:"expiringSoon"`
	Lots           []PointLot `json:"lots,omitempty"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type PointLot struct {
	ID           string           `json:"id"`
	Amount       int64            `json:"amount"`
	Remaining    int64            `json:"remaining"`
	ExpiresAt    *time.Time       `json:"expiresAt,omitempty"`
	Source       string           `json:"source"`
	RefID        string           `json:"refId,omitempty"`
	Reservations map[string]int64 `json:"reservations,omitempty"`
	CreatedAt    time.Time        `json:"createdAt"`
}

type LedgerEntry struct {
	ID           string     `json:"id"`
	UserID       string     `json:"userId"`
	Type         string     `json:"type"`
	Amount       int64      `json:"amount"`
	BalanceAfter int64      `json:"balanceAfter"`
	HeldAfter    int64      `json:"heldAfter"`
	Scene        string     `json:"scene"`
	RefID        string     `json:"refId,omitempty"`
	Note         string     `json:"note,omitempty"`
	ExpiresAt    *time.Time `json:"expiresAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type Plan struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Tagline            string   `json:"tagline"`
	PriceCents         int64    `json:"priceCents"`
	OriginalPriceCents int64    `json:"originalPriceCents"`
	Period             string   `json:"period"`
	Level              int      `json:"level"`
	MonthlyPoints      *int64   `json:"monthlyPoints,omitempty"`
	Benefits           []string `json:"benefits"`
	Highlight          bool     `json:"highlight"`
	Enabled            bool     `json:"enabled"`
	Badge              string   `json:"badge,omitempty"`
}

type Subscription struct {
	ID              string     `json:"id"`
	UserID          string     `json:"userId"`
	PlanID          string     `json:"planId"`
	PlanName        string     `json:"planName"`
	Status          string     `json:"status"`
	StartsAt        time.Time  `json:"startsAt"`
	ExpiresAt       time.Time  `json:"expiresAt"`
	AutoRenew       bool       `json:"autoRenew"`
	PendingPlanID   string     `json:"pendingPlanId,omitempty"`
	PendingPlanName string     `json:"pendingPlanName,omitempty"`
	PendingStartsAt *time.Time `json:"pendingStartsAt,omitempty"`
}

type Order struct {
	ID                      string          `json:"id"`
	IdempotencyKey          string          `json:"idempotencyKey,omitempty"`
	UserID                  string          `json:"userId"`
	UserName                string          `json:"userName,omitempty"`
	Kind                    string          `json:"kind"`
	ProductID               string          `json:"productId"`
	ProductName             string          `json:"productName"`
	AmountCents             int64           `json:"amountCents"`
	OriginalAmountCents     int64           `json:"originalAmountCents,omitempty"`
	DiscountCents           int64           `json:"discountCents,omitempty"`
	CouponID                string          `json:"couponId,omitempty"`
	CouponCode              string          `json:"couponCode,omitempty"`
	ChannelID               string          `json:"channelId,omitempty"`
	ChannelCode             string          `json:"channelCode,omitempty"`
	ChannelCommissionCents  int64           `json:"channelCommissionCents,omitempty"`
	Points                  int64           `json:"points,omitempty"`
	Membership              *MembershipTerm `json:"membership,omitempty"`
	Status                  string          `json:"status"`
	PaymentMethod           string          `json:"paymentMethod"`
	ChannelTradeNo          string          `json:"channelTradeNo,omitempty"`
	CreatedAt               time.Time       `json:"createdAt"`
	PaidAt                  *time.Time      `json:"paidAt,omitempty"`
	RefundedAt              *time.Time      `json:"refundedAt,omitempty"`
	RefundReason            string          `json:"refundReason,omitempty"`
	RefundRequestedAt       *time.Time      `json:"refundRequestedAt,omitempty"`
	RefundRequestReason     string          `json:"refundRequestReason,omitempty"`
	RefundFirstApprovedByID string          `json:"refundFirstApprovedById,omitempty"`
	RefundFirstApprovedBy   string          `json:"refundFirstApprovedBy,omitempty"`
	RefundFirstApprovedAt   *time.Time      `json:"refundFirstApprovedAt,omitempty"`
	RefundFirstApprovalNote string          `json:"refundFirstApprovalNote,omitempty"`
	RefundReviewedAt        *time.Time      `json:"refundReviewedAt,omitempty"`
	RefundReviewedBy        string          `json:"refundReviewedBy,omitempty"`
	RefundReviewNote        string          `json:"refundReviewNote,omitempty"`
}

type Channel struct {
	ID                string    `json:"id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	Contact           string    `json:"contact"`
	CommissionPercent int64     `json:"commissionPercent"`
	Enabled           bool      `json:"enabled"`
	Users             int       `json:"users"`
	PaidOrders        int       `json:"paidOrders"`
	SalesCents        int64     `json:"salesCents"`
	CommissionCents   int64     `json:"commissionCents"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type Coupon struct {
	ID               string     `json:"id"`
	Code             string     `json:"code"`
	Name             string     `json:"name"`
	Kind             string     `json:"kind"`
	Value            int64      `json:"value"`
	MinAmountCents   int64      `json:"minAmountCents"`
	MaxDiscountCents int64      `json:"maxDiscountCents,omitempty"`
	StartsAt         *time.Time `json:"startsAt,omitempty"`
	EndsAt           *time.Time `json:"endsAt,omitempty"`
	TotalQuota       int        `json:"totalQuota"`
	PerUserLimit     int        `json:"perUserLimit"`
	UsedCount        int        `json:"usedCount"`
	Enabled          bool       `json:"enabled"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type CouponRedemption struct {
	ID            string    `json:"id"`
	CouponID      string    `json:"couponId"`
	CouponCode    string    `json:"couponCode"`
	UserID        string    `json:"userId"`
	OrderID       string    `json:"orderId"`
	DiscountCents int64     `json:"discountCents"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Invoice struct {
	ID             string     `json:"id"`
	UserID         string     `json:"userId"`
	OrderID        string     `json:"orderId"`
	Title          string     `json:"title"`
	TaxNumber      string     `json:"taxNumber"`
	Email          string     `json:"email"`
	AmountCents    int64      `json:"amountCents"`
	Status         string     `json:"status"`
	FileURL        string     `json:"fileUrl,omitempty"`
	DeliveryType   string     `json:"deliveryType,omitempty"`
	DeliveryNotice string     `json:"deliveryNotice,omitempty"`
	TrackingNo     string     `json:"trackingNo,omitempty"`
	VoidReason     string     `json:"voidReason,omitempty"`
	VoidedAt       *time.Time `json:"voidedAt,omitempty"`
	DeliveredAt    *time.Time `json:"deliveredAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	IssuedAt       *time.Time `json:"issuedAt,omitempty"`
}

type PricingRule struct {
	Capability       string                  `json:"capability"`
	Name             string                  `json:"name"`
	Points           int64                   `json:"points"`
	MemberPoints     int64                   `json:"memberPoints"`
	Unit             string                  `json:"unit"`
	Version          int                     `json:"version"`
	UpdatedAt        time.Time               `json:"updatedAt"`
	UpdatedBy        string                  `json:"updatedBy"`
	ModelPrices      map[string]PriceVariant `json:"modelPrices,omitempty"`
	ResolutionPrices map[string]PriceVariant `json:"resolutionPrices,omitempty"`
}

type PriceVariant struct {
	Points       int64 `json:"points"`
	MemberPoints int64 `json:"memberPoints"`
}

type PricingVersion struct {
	ID               string                  `json:"id"`
	Capability       string                  `json:"capability"`
	Version          int                     `json:"version"`
	Points           int64                   `json:"points"`
	MemberPoints     int64                   `json:"memberPoints"`
	Note             string                  `json:"note"`
	CreatedBy        string                  `json:"createdBy"`
	CreatedAt        time.Time               `json:"createdAt"`
	ModelPrices      map[string]PriceVariant `json:"modelPrices,omitempty"`
	ResolutionPrices map[string]PriceVariant `json:"resolutionPrices,omitempty"`
}

type Invite struct {
	ID         string     `json:"id"`
	Code       string     `json:"code"`
	InviterID  string     `json:"inviterId"`
	InviteeID  string     `json:"inviteeId,omitempty"`
	Status     string     `json:"status"`
	Reward     int64      `json:"reward"`
	Device     string     `json:"device,omitempty"`
	IP         string     `json:"ip,omitempty"`
	UserAgent  string     `json:"userAgent,omitempty"`
	Risk       string     `json:"risk,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	ReviewedBy string     `json:"reviewedBy,omitempty"`
	ReviewedAt *time.Time `json:"reviewedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	AcceptedAt *time.Time `json:"acceptedAt,omitempty"`
}

type BillingOverview struct {
	Account      Account       `json:"account"`
	Subscription *Subscription `json:"subscription,omitempty"`
	Plan         *Plan         `json:"plan,omitempty"`
	RecentLedger []LedgerEntry `json:"recentLedger"`
}
