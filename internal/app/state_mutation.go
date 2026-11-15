package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/database"
)

// 请求与后台提交共用入口，等待期间仍响应请求取消，刷新不覆盖正在执行的写入。
func (s *Service) acquireStateMutation(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mutationInit.Do(func() {
		if s.mutationGate == nil {
			s.mutationGate = make(chan struct{}, 1)
		}
	})
	select {
	case s.mutationGate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-s.mutationGate
			return nil, err
		}
		return func() { <-s.mutationGate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) runStateStep(ctx context.Context, change func() error) error {
	release, err := s.BeginStateMutation(ctx)
	if err != nil {
		return err
	}
	defer release()
	changeErr := change()
	if err := s.Persist(ctx); err != nil {
		return err
	}
	return changeErr
}

func (s *Service) runBackgroundStateStep(name string, change func() error) error {
	parent := s.ctx
	if parent == nil {
		parent = context.Background()
	}
	return s.runBackgroundStateStepContext(parent, name, change)
}

func (s *Service) runBackgroundStateStepContext(parent context.Context, name string, change func() error) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	if s.ctx != nil {
		stop := context.AfterFunc(s.ctx, cancel)
		defer stop()
	}
	err := s.runStateStep(ctx, change)
	if err != nil && s.logger != nil && parent.Err() == nil {
		s.logger.Error("background state step failed", "step", name, "error", err)
	}
	return err
}

func (s *Service) markKnownStateRollback() {
	if _, ok := s.stateStore.(interface {
		ResolvePendingCommit(context.Context) (database.StateCommitResolution, error)
	}); !ok {
		return
	}
	s.mu.Lock()
	s.pendingKnownRollback = true
	s.mu.Unlock()
}
