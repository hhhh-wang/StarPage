package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/print"
)

func (s *Service) GetNotary(userID, workID string) (*notary.Record, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.GetNotaryContext(ctx, userID, workID)
}

func (s *Service) GetNotaryContext(ctx context.Context, userID, workID string) (*notary.Record, error) {
	s.mu.RLock()
	repository := s.notaryStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadNotary(ctx, userID, workID)
		return result, repositoryReadError(err)
	}
	return s.cachedNotary(userID, workID)
}

// 旧 GET 入口也须在返回下载元信息前确认产物提交；新客户端使用 POST。
func (s *Service) DownloadNotaryCertificateContext(ctx context.Context, userID, workID string) (*media.Artifact, error) {
	var result *media.Artifact
	err := s.runStateStep(ctx, func() error {
		var err error
		result, err = s.DownloadNotaryCertificate(userID, workID)
		return err
	})
	if err != nil {
		var businessError *apperr.Error
		if errors.As(err, &businessError) {
			return nil, err
		}
		if errors.Is(err, database.ErrStateConflict) {
			return nil, apperr.Conflict("证书状态已在其他窗口更新，请先查询原记录")
		}
		return nil, apperr.WithCause(apperr.CommitUnconfirmed(), err)
	}
	return result, nil
}

func (s *Service) VerifyNotary(certificateNo string) (*notary.Verification, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.VerifyNotaryContext(ctx, certificateNo)
}

func (s *Service) VerifyNotaryContext(ctx context.Context, certificateNo string) (*notary.Verification, error) {
	s.mu.RLock()
	repository, key := s.notaryStore, s.cfg.NotarySigningKey
	s.mu.RUnlock()
	if repository == nil {
		return s.cachedNotaryVerification(certificateNo)
	}
	source, err := repository.LoadNotaryVerification(ctx, certificateNo)
	if err != nil {
		return nil, repositoryReadError(err)
	}
	result := notary.Verify(source.Record, key, source.SnapshotHash, source.SnapshotAvailable, source.MetadataMatches, source.PublicationReadable)
	return &result, nil
}

func (s *Service) PrintProductsContext(ctx context.Context, userID string) ([]print.Product, error) {
	s.mu.RLock()
	repository := s.printStore
	_, err := s.currentUserLocked(userID)
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadPrintProducts(ctx, userID)
		return result, repositoryReadError(err)
	}
	if err != nil {
		return nil, err
	}
	return s.PrintProducts(), nil
}

func (s *Service) AddressesContext(ctx context.Context, userID string) ([]print.Address, error) {
	s.mu.RLock()
	repository := s.printStore
	_, err := s.currentUserLocked(userID)
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadPrintAddresses(ctx, userID)
		return result, repositoryReadError(err)
	}
	if err != nil {
		return nil, err
	}
	return s.Addresses(userID), nil
}

func (s *Service) PrintQuoteContext(ctx context.Context, userID, workID string, input print.QuoteInput) (*print.Quote, error) {
	s.mu.RLock()
	repository := s.printStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadPrintQuote(ctx, userID, workID, input)
		return result, repositoryReadError(err)
	}
	return s.PrintQuote(userID, workID, input)
}

func (s *Service) PrintOrdersContext(ctx context.Context, userID, requestKey string) ([]print.Order, error) {
	s.mu.RLock()
	repository := s.printStore
	_, err := s.currentUserLocked(userID)
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadPrintOrders(ctx, userID, requestKey)
		return result, repositoryReadError(err)
	}
	if err != nil {
		return nil, err
	}
	values := s.PrintOrders(userID)
	if requestKey = strings.TrimSpace(requestKey); requestKey != "" {
		filtered := []print.Order{}
		for _, value := range values {
			if value.RequestKey == requestKey {
				filtered = append(filtered, value)
			}
		}
		values = filtered
	}
	return values, nil
}

func (s *Service) GetPrintOrderContext(ctx context.Context, userID, id string) (*print.Order, error) {
	s.mu.RLock()
	repository := s.printStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadPrintOrder(ctx, userID, id)
		return result, repositoryReadError(err)
	}
	return s.GetPrintOrder(userID, id)
}

func (s *Service) AdminPrintOrdersContext(ctx context.Context, actor identity.Actor, status string) ([]print.Order, error) {
	s.mu.RLock()
	repository := s.printStore
	_, err := s.contentAdminActorLocked(actor, "billing.read")
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadAdminPrintOrders(ctx, actor, status)
		return result, repositoryReadError(err)
	}
	if err != nil {
		return nil, err
	}
	return s.AdminPrintOrders(status), nil
}
