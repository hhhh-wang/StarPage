package admin

import (
	"context"
	"time"
)

const (
	InvoiceDelivery     = "invoice.delivery"
	ExportDispatch      = "admin.export"
	MaxDispatchAttempts = 5
)

// DispatchLease 只保存业务引用。邮件地址、CSV 和通道凭据不进入队列。
type DispatchLease struct {
	ID       string
	Topic    string
	TargetID string
	Key      string
	Attempts int
	Legacy   bool
	Recorded bool
	URL      string
}

type DispatchQueue interface {
	ClaimDispatch(ctx context.Context) (*DispatchLease, error)
	RecordDispatch(ctx context.Context, lease DispatchLease, url string) error
	RetryDispatch(ctx context.Context, lease DispatchLease, delay time.Duration) error
}
