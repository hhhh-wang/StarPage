package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/print"
	"github.com/jackc/pgx/v5"
)

type deliveryProjection struct {
	editorProjection
	Publications map[string]*editor.Publication `json:"publications"`
	Orders       map[string]*billing.Order      `json:"orders"`
	Notaries     map[string]*notary.Record      `json:"notaries"`
	Products     map[string]*print.Product      `json:"printProducts"`
	Addresses    map[string]*print.Address      `json:"addresses"`
	PrintOrders  map[string]*print.Order        `json:"printOrders"`
}

func syncDeliveryProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous deliveryProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.delivery_backfill',$1,true)`, map[bool]string{true: "1", false: "0"}[initial]); err != nil {
		return err
	}
	if initial {
		if err := validateInitialDeliveryRows(ctx, tx, current); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Products) {
		value := current.Products[id]
		if value == nil || value.ID != id {
			return errors.New("print product identity is invalid")
		}
		if !initial && projectionEqual(value, previous.Products[id]) {
			continue
		}
		fields := map[string]any{"id": id, "name": value.Name, "description": value.Description, "binding": value.Binding,
			"size": value.Size, "paper": value.Paper, "cover": value.Cover, "base_price_cents": value.BasePriceCents,
			"per_page_cents": value.PerPageCents, "min_pages": value.MinPages, "max_pages": value.MaxPages,
			"production_days": value.ProductionDays, "enabled": value.Enabled}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "print_products", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "print_products", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Addresses) {
		value := current.Addresses[id]
		if value == nil || value.ID != id || current.Users[value.UserID] == nil {
			return errors.New("print address ownership is invalid")
		}
		if old := previous.Addresses[id]; old != nil && (old.UserID != value.UserID || !old.CreatedAt.Equal(value.CreatedAt)) {
			return errors.New("saved print address identity cannot change")
		}
		if !initial && projectionEqual(value, previous.Addresses[id]) {
			continue
		}
		var ownerID string
		var deleted bool
		if err := tx.QueryRow(ctx, `SELECT user_id,deleted_at IS NOT NULL FROM print_addresses WHERE id=$1`, id).Scan(&ownerID, &deleted); err == nil && (ownerID != value.UserID || deleted) {
			return errors.New("saved SQL print address belongs to another user or was deleted")
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		fields := map[string]any{"id": id, "user_id": value.UserID, "recipient": value.Recipient, "phone": value.Phone, "province": value.Province,
			"city": value.City, "district": value.District, "detail": value.Detail, "postal_code": value.PostalCode,
			"is_default": value.IsDefault, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "print_addresses", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "print_addresses", "id", fields); err != nil {
			return err
		}
	}
	for _, certificateNo := range sortedIDs(current.Notaries) {
		value := current.Notaries[certificateNo]
		if value == nil || value.ID == "" || value.CertificateNo != certificateNo || current.Users[value.OwnerID] == nil || current.Works[value.WorkID] == nil || current.Works[value.WorkID].OwnerID != value.OwnerID {
			return errors.New("notary record identity or owner is invalid")
		}
		publication := current.Publications[value.PublicationID]
		if publication == nil || !notary.MatchesPublication(*value, *publication) {
			return errors.New("notary record does not match original publication metadata")
		}
		if old := previous.Notaries[certificateNo]; old != nil && !notary.SameOriginalRecord(*old, *value) {
			return errors.New("saved original certificate cannot change")
		}
		if !initial && projectionEqual(value, previous.Notaries[certificateNo]) {
			continue
		}
		fields := map[string]any{"id": value.ID, "certificate_no": certificateNo, "work_id": value.WorkID, "publication_id": value.PublicationID,
			"owner_id": value.OwnerID, "owner_name": value.OwnerName, "title": value.Title, "kind": value.Kind, "content_hash": value.ContentHash,
			"hash_algorithm": value.HashAlgorithm, "signature": value.Signature, "signature_method": value.SignatureMethod,
			"issuer": value.Issuer, "status": value.Status, "issued_at": value.IssuedAt, "verification_url": value.VerificationURL}
		var snapshot any = notary.CaptureSnapshot(*publication)
		var savedSnapshot []byte
		if err := tx.QueryRow(ctx, `SELECT source_snapshot FROM notary_records WHERE id=$1`, value.ID).Scan(&savedSnapshot); err == nil {
			if string(savedSnapshot) != "null" {
				if err := json.Unmarshal(savedSnapshot, &snapshot); err != nil {
					return err
				}
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		fields["source_snapshot"] = snapshot
		if initial {
			if err := validateInitialCreativeRow(ctx, tx, "notary_records", "id", value.ID, fields, map[string]any{"verification_url": "", "source_snapshot": nil}); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "notary_records", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.PrintOrders) {
		value := current.PrintOrders[id]
		if value == nil || value.ID != id || current.Users[value.UserID] == nil || current.Works[value.WorkID] == nil || current.Works[value.WorkID].OwnerID != value.UserID {
			return errors.New("physical order identity or owner is invalid")
		}
		publication, payment := current.Publications[value.PublicationID], current.Orders[value.BillingOrderID]
		if publication == nil || publication.WorkID != value.WorkID || publication.AuthorID != value.UserID || payment == nil || payment.UserID != value.UserID || payment.Kind != "physical_book" || payment.AmountCents != value.AmountCents || payment.ProductID != value.ProductID {
			return errors.New("physical order publication or payment binding is invalid")
		}
		if old := previous.PrintOrders[id]; old != nil && !print.SameOriginalOrder(*old, *value) {
			return errors.New("saved original physical order cannot change")
		}
		if !initial && projectionEqual(value, previous.PrintOrders[id]) {
			continue
		}
		var addressOwner string
		addressErr := tx.QueryRow(ctx, `SELECT user_id FROM print_addresses WHERE id=$1`, value.AddressID).Scan(&addressOwner)
		if addressErr != nil && !errors.Is(addressErr, pgx.ErrNoRows) {
			return addressErr
		}
		if addressErr == nil && addressOwner != value.UserID || errors.Is(addressErr, pgx.ErrNoRows) && !initial && previous.PrintOrders[id] == nil {
			return errors.New("physical order address does not belong to original buyer")
		}
		fields := map[string]any{"id": id, "billing_order_id": value.BillingOrderID, "request_key": value.RequestKey, "user_id": value.UserID,
			"work_id": value.WorkID, "publication_id": value.PublicationID, "product_id": value.ProductID, "product_name": value.ProductName,
			"title": value.Title, "cover_url": value.CoverURL, "address_id": value.AddressID, "recipient": value.Recipient,
			"phone": value.Phone, "address_text": value.AddressText, "copies": value.Copies, "page_count": value.PageCount,
			"amount_cents": value.AmountCents, "status": value.Status, "tracking_company": value.TrackingCompany, "tracking_no": value.TrackingNo,
			"paid_at": value.PaidAt, "production_at": value.ProductionAt, "shipped_at": value.ShippedAt, "completed_at": value.CompletedAt,
			"created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateInitialCreativeRow(ctx, tx, "print_orders", "id", id, fields, map[string]any{"request_key": ""}); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "print_orders", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(previous.PrintOrders) {
		if current.PrintOrders[id] == nil {
			return errors.New("committed physical order cannot be removed")
		}
	}
	for _, certificateNo := range sortedIDs(previous.Notaries) {
		if current.Notaries[certificateNo] == nil {
			return errors.New("committed certificate cannot be removed")
		}
	}
	for _, id := range sortedIDs(previous.Addresses) {
		if current.Addresses[id] == nil {
			if _, err := tx.Exec(ctx, `UPDATE print_addresses SET deleted_at=clock_timestamp(),is_default=false WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL`, id, previous.Addresses[id].UserID); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(previous.Products) {
		if current.Products[id] == nil {
			if _, err := tx.Exec(ctx, `UPDATE print_products SET enabled=false WHERE id=$1`, id); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.delivery_backfill','0',true)`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET delivery_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func validateInitialDeliveryRows(ctx context.Context, tx pgx.Tx, current deliveryProjection) error {
	ids := map[string]map[string]bool{"notary_records": {}, "print_orders": {}, "print_products": {}, "print_addresses": {}}
	for _, value := range current.Notaries {
		if value != nil {
			ids["notary_records"][value.ID] = true
		}
	}
	for id := range current.PrintOrders {
		ids["print_orders"][id] = true
	}
	for id := range current.Products {
		ids["print_products"][id] = true
	}
	for id := range current.Addresses {
		ids["print_addresses"][id] = true
	}
	for _, table := range []string{"notary_records", "print_orders", "print_products", "print_addresses"} {
		query := `SELECT id FROM ` + pgx.Identifier{table}.Sanitize()
		if table == "print_addresses" {
			query += ` WHERE deleted_at IS NULL`
		}
		rows, err := tx.Query(ctx, query)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if !ids[table][id] {
				rows.Close()
				return errors.New("initial delivery source omits an existing SQL record")
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
