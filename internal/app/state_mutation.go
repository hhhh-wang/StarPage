package app

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/database"
)

type stateMutationContextKey struct{}

type stateMutationScope struct {
	service *Service
	active  atomic.Bool
	command atomic.Bool
}

func (s *Service) currentStateMutation(ctx context.Context) *stateMutationScope {
	scope, _ := ctx.Value(stateMutationContextKey{}).(*stateMutationScope)
	if scope == nil || scope.service != s || !scope.active.Load() {
		return nil
	}
	return scope
}

// 请求把已持有的写入口传给直接领域命令，命令不会重复等待同一把锁。
func (s *Service) BeginStateMutationContext(ctx context.Context) (context.Context, func(), error) {
	release, err := s.BeginStateMutation(ctx)
	if err != nil {
		return ctx, nil, err
	}
	scope := &stateMutationScope{service: s}
	scope.active.Store(true)
	return context.WithValue(ctx, stateMutationContextKey{}, scope), func() {
		if scope.active.Swap(false) {
			release()
		}
	}, nil
}

func (s *Service) PersistStateMutation(ctx context.Context) error {
	if scope := s.currentStateMutation(ctx); scope != nil && scope.command.Load() {
		s.mu.RLock()
		dirty := s.dirty
		s.mu.RUnlock()
		if !dirty {
			return nil
		}
	}
	s.MarkDirty()
	return s.Persist(ctx)
}

func (s *Service) PersistFailedStateMutation(ctx context.Context) error {
	return s.Persist(ctx)
}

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

func (s *Service) runStateStepContext(ctx context.Context, change func(context.Context) error) error {
	mutation, release, err := s.BeginStateMutationContext(ctx)
	if err != nil {
		return err
	}
	defer release()
	changeErr := change(mutation)
	commit := s.PersistStateMutation
	if changeErr != nil {
		commit = s.PersistFailedStateMutation
	}
	if err := commit(mutation); err != nil {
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
