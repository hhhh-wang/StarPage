package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
)

func (s *Service) dispatchLoop(queue admin.DispatchQueue) {
	defer s.background.Done()
	wake := time.NewTimer(0)
	defer wake.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-wake.C:
			if s.dispatchNext(queue) {
				wake.Reset(0)
			} else {
				wake.Reset(500 * time.Millisecond)
			}
		}
	}
}

func (s *Service) dispatchNext(queue admin.DispatchQueue) bool {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	lease, err := queue.ClaimDispatch(ctx)
	cancel()
	if err != nil {
		if s.ctx.Err() == nil {
			s.logger.Warn("business outbox claim failed")
		}
		return false
	}
	if lease == nil {
		return false
	}
	switch lease.Topic {
	case admin.InvoiceDelivery:
		err = s.dispatchInvoice(queue, *lease)
	case admin.ExportDispatch:
		err = s.dispatchExport(queue, *lease)
	}
	if err != nil {
		s.logger.Warn("business dispatch awaiting recovery", "event", lease.ID, "attempt", lease.Attempts)
		retry, stop := context.WithTimeout(context.WithoutCancel(s.ctx), 5*time.Second)
		defer stop()
		if err := queue.RetryDispatch(retry, *lease, notificationRetryDelay(lease.Attempts)); err != nil {
			s.logger.Warn("dispatch requeue unconfirmed", "event", lease.ID)
		}
	}
	return true
}

// 外部已接收后优先保存回执，即使服务正在退出，也为回执单独保留一次短暂提交窗口。
func recordDispatch(ctx context.Context, queue admin.DispatchQueue, lease admin.DispatchLease, url string) error {
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return queue.RecordDispatch(settle, lease, url)
}
