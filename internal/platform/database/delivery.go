package database

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/print"
	"github.com/jackc/pgx/v5"
)

var _ notary.Repository = (*StateStore)(nil)
var _ print.Repository = (*StateStore)(nil)

func (s *StateStore) LoadNotary(ctx context.Context, ownerID, workID string) (*notary.Record, error) {
	var result *notary.Record
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		values, err := queryDomainRows[notary.Record](ctx, tx, `SELECT to_jsonb(n) FROM notary_records n WHERE n.work_id=$1 AND n.owner_id=$2 AND n.status='active' ORDER BY issued_at DESC,certificate_no`, nil, workID, ownerID)
		if err == nil && len(values) > 0 {
			sort.Slice(values, func(i, j int) bool {
				if values[i].IssuedAt.Equal(values[j].IssuedAt) {
					return values[i].CertificateNo < values[j].CertificateNo
				}
				return values[i].IssuedAt.After(values[j].IssuedAt)
			})
			result = &values[0]
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadNotaryVerification(ctx context.Context, certificateNo string) (*notary.VerificationSource, error) {
	certificateNo = strings.TrimSpace(certificateNo)
	result := &notary.VerificationSource{}
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setOwnerContext(ctx, tx, "", ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.notary_certificate',$1,true)`, certificateNo); err != nil {
			return err
		}
		values, err := queryDomainRows[notary.Record](ctx, tx, `SELECT to_jsonb(n) FROM notary_records n WHERE certificate_no=$1`, nil, certificateNo)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return apperr.NotFound("存证证书不存在")
		}
		result.Record = values[0]
		var body, signedBody []byte
		var readable bool
		err = tx.QueryRow(ctx, `SELECT p.snapshot,n.source_snapshot,p.status='published' AND NOT p.work_deleted FROM publications p JOIN notary_records n ON n.publication_id=p.id WHERE p.id=$1 AND n.certificate_no=$2`, result.Record.PublicationID, certificateNo).Scan(&body, &signedBody, &readable)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var publication editor.Publication
		if err := json.Unmarshal(body, &publication); err != nil {
			return err
		}
		var signed notary.Snapshot
		if err := json.Unmarshal(signedBody, &signed); err != nil || signed.SchemaVersion != 1 {
			return errors.New("notary original snapshot is unavailable")
		}
		publication.PublishedAt = signed.PublishedAt
		result.SnapshotHash, err = notary.HashPublication(publication)
		if err != nil {
			return err
		}
		signedHash, err := notary.HashSnapshot(signed)
		if err != nil {
			return err
		}
		if signedHash != result.Record.ContentHash {
			result.SnapshotHash = signedHash
		}
		result.SnapshotAvailable, result.MetadataMatches = true, notary.MatchesPublication(result.Record, publication)
		result.PublicationReadable = readable
		return nil
	})
	return result, err
}

func (s *StateStore) LoadPrintProducts(ctx context.Context, ownerID string) ([]print.Product, error) {
	var result []print.Product
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[print.Product](ctx, tx, `SELECT to_jsonb(p) FROM print_products p WHERE enabled ORDER BY base_price_cents,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadPrintAddresses(ctx context.Context, ownerID string) ([]print.Address, error) {
	var result []print.Address
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[print.Address](ctx, tx, `SELECT to_jsonb(a) FROM print_addresses a WHERE user_id=$1 AND deleted_at IS NULL ORDER BY is_default DESC,updated_at DESC,id`, nil, ownerID)
		return err
	})
	return result, err
}

func (s *StateStore) LoadPrintQuote(ctx context.Context, ownerID, workID string, input print.QuoteInput) (*print.Quote, error) {
	var result *print.Quote
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		var published bool
		if err := tx.QueryRow(ctx, `SELECT type='book' AND status='published' FROM works WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL`, workID, ownerID).Scan(&published); err != nil {
			return err
		}
		if !published {
			return apperr.BadRequest("仅已发布星页可以制作实体书")
		}
		products, err := queryDomainRows[print.Product](ctx, tx, `SELECT to_jsonb(p) FROM print_products p WHERE id=$1 AND enabled`, nil, strings.TrimSpace(input.ProductID))
		if err != nil {
			return err
		}
		if len(products) == 0 {
			return apperr.BadRequest("印刷规格不存在或已下架")
		}
		type quotePublication struct {
			editor.Publication
			PageCount int `json:"pageCount"`
		}
		publications, err := queryDomainRows[quotePublication](ctx, tx, `SELECT jsonb_build_object('id',p.id,'revision',p.revision,'title',p.title,'page_count',CASE WHEN jsonb_typeof(p.snapshot->'pages')='array' THEN jsonb_array_length(p.snapshot->'pages') ELSE 0 END,'published_at',p.published_at,'created_at',p.created_at,'source_timestamps',p.source_timestamps) FROM publications p WHERE p.work_id=$1 AND p.author_id=$2 AND p.status='published' AND NOT p.work_deleted`, nil, workID, ownerID)
		if err != nil {
			return err
		}
		if len(publications) == 0 {
			return apperr.BadRequest("作品尚未生成可印刷发布快照")
		}
		latest := publications[0]
		for _, candidate := range publications[1:] {
			if editor.NewerPublication(candidate.Publication, latest.Publication) {
				latest = candidate
			}
		}
		result, err = print.BuildQuote(workID, latest.Title, latest.PageCount, products[0], input.Copies, time.Now())
		if err != nil {
			return apperr.BadRequest(err.Error())
		}
		return nil
	})
	return result, err
}

func (s *StateStore) LoadPrintOrders(ctx context.Context, ownerID, requestKey string) ([]print.Order, error) {
	var result []print.Order
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[print.Order](ctx, tx, `SELECT to_jsonb(p) FROM print_orders p WHERE user_id=$1 AND ($2='' OR request_key=$2) ORDER BY created_at DESC,id`, nil, ownerID, strings.TrimSpace(requestKey))
		return err
	})
	return result, err
}

func (s *StateStore) LoadPrintOrder(ctx context.Context, ownerID, id string) (*print.Order, error) {
	var result *print.Order
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		values, err := queryDomainRows[print.Order](ctx, tx, `SELECT to_jsonb(p) FROM print_orders p WHERE id=$1 AND user_id=$2`, nil, id, ownerID)
		if err == nil {
			if len(values) == 0 {
				return apperr.NotFound("实体书订单不存在")
			}
			result = &values[0]
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminPrintOrders(ctx context.Context, actor identity.Actor, status string) ([]print.Order, error) {
	var result []print.Order
	err := s.readPlatform(ctx, actor, "billing", "billing.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[print.Order](ctx, tx, `SELECT to_jsonb(p) FROM print_orders p WHERE ($1='' OR $1='all' OR status=$1) ORDER BY created_at DESC,id`, nil, status)
		return err
	})
	return result, err
}
