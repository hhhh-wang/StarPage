package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
	"github.com/hhhh-wang/starpage/internal/print"
)

func (s *Service) seedPrintProducts() {
	products := []print.Product{
		{ID: "print-soft-a4", Name: "软封精印 · A4", Description: "轻巧耐读的日常精印版本，适合家庭与课堂使用。", Binding: "软封胶装", Size: "A4 · 210×297mm", Paper: "200g 铜版纸", Cover: "300g 哑粉封面", BasePriceCents: 6800, PerPageCents: 180, MinPages: 6, MaxPages: 80, ProductionDays: 5, Enabled: true},
		{ID: "print-hard-square", Name: "精装方册 · 20×20", Description: "方形精装星页，适合作为礼物和长期收藏。", Binding: "方形精装", Size: "20×20cm", Paper: "200g 哑粉纸", Cover: "精装硬壳 + 烫金", BasePriceCents: 12800, PerPageCents: 260, MinPages: 6, MaxPages: 100, ProductionDays: 7, Enabled: true},
		{ID: "print-hard-a4", Name: "典藏精装 · A4", Description: "大幅面精装作品集，适合机构展陈与纪念收藏。", Binding: "A4 精装", Size: "A4 · 210×297mm", Paper: "200g 高阶映画纸", Cover: "硬壳精装 + 护封", BasePriceCents: 15800, PerPageCents: 300, MinPages: 6, MaxPages: 120, ProductionDays: 8, Enabled: true},
	}
	for _, product := range products {
		item := product
		s.printProducts[item.ID] = &item
	}
}

func (s *Service) PrintProducts() []print.Product {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]print.Product, 0, len(s.printProducts))
	for _, product := range s.printProducts {
		if product.Enabled {
			result = append(result, copyValue(*product))
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].BasePriceCents == result[j].BasePriceCents {
			return result[i].ID < result[j].ID
		}
		return result[i].BasePriceCents < result[j].BasePriceCents
	})
	return result
}

func (s *Service) Addresses(userID string) []print.Address {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]print.Address, 0)
	for _, address := range s.addresses {
		if address.UserID == userID {
			result = append(result, copyValue(*address))
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].IsDefault != result[j].IsDefault {
			return result[i].IsDefault
		}
		if result[i].UpdatedAt.Equal(result[j].UpdatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

func (s *Service) CreateAddress(userID string, input print.AddressInput) (*print.Address, error) {
	address, err := validatePrintAddress(input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentUserLocked(userID); appErr != nil {
		return nil, appErr
	}
	var existing *print.Address
	for _, value := range s.addresses {
		if value.UserID == userID && print.SameAddressDetails(*value, *address) && (existing == nil || value.ID < existing.ID) {
			existing = value
		}
	}
	if existing != nil {
		if address.IsDefault && !existing.IsDefault {
			s.clearDefaultAddressLocked(userID)
			existing.IsDefault = true
			existing.UpdatedAt = timestamp.Next(time.Now(), existing.UpdatedAt)
			s.markDirtyLocked()
		}
		result := copyValue(*existing)
		return &result, nil
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	address.ID = idgen.New("adr")
	address.UserID = userID
	address.CreatedAt = now
	address.UpdatedAt = now
	if address.IsDefault {
		s.clearDefaultAddressLocked(userID)
	} else if !s.hasAddressLocked(userID) {
		address.IsDefault = true
	}
	s.addresses[address.ID] = address
	s.markDirtyLocked()
	result := copyValue(*address)
	return &result, nil
}

func (s *Service) UpdateAddress(userID, addressID string, input print.AddressInput) (*print.Address, error) {
	updated, err := validatePrintAddress(input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentUserLocked(userID); appErr != nil {
		return nil, appErr
	}
	address := s.addresses[addressID]
	if address == nil || address.UserID != userID {
		return nil, apperr.NotFound("收货地址不存在")
	}
	if updated.IsDefault {
		s.clearDefaultAddressLocked(userID)
	}
	address.Recipient = updated.Recipient
	address.Phone = updated.Phone
	address.Province = updated.Province
	address.City = updated.City
	address.District = updated.District
	address.Detail = updated.Detail
	address.PostalCode = updated.PostalCode
	address.IsDefault = updated.IsDefault
	address.UpdatedAt = timestamp.Next(time.Now(), address.UpdatedAt)
	s.markDirtyLocked()
	result := copyValue(*address)
	return &result, nil
}

func (s *Service) DeleteAddress(userID, addressID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentUserLocked(userID); appErr != nil {
		return appErr
	}
	address := s.addresses[addressID]
	if address == nil || address.UserID != userID {
		return apperr.NotFound("收货地址不存在")
	}
	delete(s.addresses, addressID)
	if address.IsDefault {
		var next *print.Address
		for _, value := range s.addresses {
			if value.UserID == userID && (next == nil || value.UpdatedAt.After(next.UpdatedAt) || value.UpdatedAt.Equal(next.UpdatedAt) && value.ID < next.ID) {
				next = value
			}
		}
		if next != nil {
			next.IsDefault = true
			next.UpdatedAt = timestamp.Next(time.Now(), next.UpdatedAt)
		}
	}
	s.markDirtyLocked()
	return nil
}

func (s *Service) PrintQuote(userID, workID string, input print.QuoteInput) (*print.Quote, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	quote, appErr := s.printQuoteLocked(workID, input.ProductID, input.Copies)
	if appErr != nil {
		return nil, appErr
	}
	return quote, nil
}

func (s *Service) CreatePrintOrder(userID string, input print.CreateOrderInput) (*print.Order, error) {
	input, err := print.NormalizeOrderInput(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	if input.RequestKey != "" {
		for _, existing := range s.printOrders {
			if existing.UserID == userID && existing.RequestKey == input.RequestKey {
				if !print.MatchesOrderInput(*existing, input) {
					return nil, apperr.Conflict("同一实体书请求标识已用于不同订单参数")
				}
				result := copyValue(*existing)
				return &result, nil
			}
		}
	}
	work, appErr := s.currentWorkLocked(userID, input.WorkID)
	if appErr != nil {
		return nil, appErr
	}
	if work.Type != content.WorkTypeBook {
		return nil, apperr.BadRequest("当前仅支持星页制作实体书")
	}
	address := s.addresses[input.AddressID]
	if address == nil || address.UserID != userID {
		return nil, apperr.BadRequest("请选择有效的收货地址")
	}
	quote, appErr := s.printQuoteLocked(input.WorkID, input.ProductID, input.Copies)
	if appErr != nil {
		return nil, appErr
	}
	publication := s.latestPublishedLocked(input.WorkID)
	if publication == nil {
		return nil, apperr.BadRequest("请先发布并通过审核后再购买实体书")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	billingOrder := &billing.Order{
		ID:            idgen.New("ord"),
		UserID:        userID,
		UserName:      user.Nickname,
		Kind:          "physical_book",
		ProductID:     quote.ProductID,
		ProductName:   quote.Product.Name,
		AmountCents:   quote.TotalCents,
		Status:        billing.OrderPending,
		PaymentMethod: "wechat",
		CreatedAt:     now,
	}
	if input.RequestKey != "" {
		digest := sha256.Sum256([]byte(userID + ":" + input.RequestKey))
		billingOrder.IdempotencyKey = "print-" + hex.EncodeToString(digest[:])
	}
	s.orders[billingOrder.ID] = billingOrder
	order := &print.Order{
		ID:             idgen.New("prt"),
		BillingOrderID: billingOrder.ID,
		RequestKey:     input.RequestKey,
		UserID:         userID,
		WorkID:         input.WorkID,
		PublicationID:  publication.ID,
		ProductID:      quote.ProductID,
		ProductName:    quote.Product.Name,
		Title:          publication.Title,
		CoverURL:       publication.CoverURL,
		AddressID:      address.ID,
		Recipient:      address.Recipient,
		Phone:          maskPhone(address.Phone),
		AddressText:    address.Province + address.City + address.District + address.Detail,
		Copies:         quote.Copies,
		PageCount:      quote.PageCount,
		AmountCents:    quote.TotalCents,
		Status:         "pending_payment",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	s.printOrders[order.ID] = order
	s.addNotificationLocked(userID, "billing", "实体书订单已创建", "完成支付后进入生产队列。订单金额 ¥"+formatCents(quote.TotalCents)+"。", "/billing")
	s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "print.order.create", "print_order", order.ID, "创建实体书订单")
	s.markDirtyLocked()
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) PrintOrders(userID string) []print.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]print.Order, 0)
	for _, order := range s.printOrders {
		if order.UserID == userID {
			result = append(result, copyValue(*order))
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

func (s *Service) GetPrintOrder(userID, orderID string) (*print.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentUserLocked(userID); appErr != nil {
		return nil, appErr
	}
	order := s.printOrders[orderID]
	if order == nil || order.UserID != userID {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) CancelPrintOrder(userID, orderID string) (*print.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentUserLocked(userID); appErr != nil {
		return nil, appErr
	}
	order := s.printOrders[orderID]
	if order == nil || order.UserID != userID {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	payment := s.orders[order.BillingOrderID]
	unsettled := s.printPaymentMatchesLocked(order) && (payment.Status == billing.OrderPending || payment.Status == billing.OrderClosed)
	next, changed, err := print.PrepareCancel(*order, unsettled, time.Now())
	if err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	if changed {
		*order = next
		payment.Status = billing.OrderClosed
		s.markDirtyLocked()
	}
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) markPrintOrderPaidLocked(userID, billingOrderID string, paidAt time.Time) {
	for _, order := range s.printOrders {
		if order.BillingOrderID != billingOrderID || order.UserID != userID {
			continue
		}
		order.Status = "paid"
		order.PaidAt = &paidAt
		order.UpdatedAt = paidAt
		s.addNotificationLocked(userID, "billing", "实体书已进入生产队列", "《"+order.Title+"》支付成功，预计生产完成后发货。", "/billing")
		return
	}
}

func (s *Service) AdminPrintOrders(status string) []print.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]print.Order, 0)
	for _, order := range s.printOrders {
		if status != "" && status != "all" && order.Status != status {
			continue
		}
		result = append(result, copyValue(*order))
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

func (s *Service) StartPrintProduction(actor identity.Actor, orderID string) (*print.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "billing.write")
	if err != nil {
		return nil, err
	}
	order := s.printOrders[orderID]
	if order == nil {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	next, changed, err := print.PrepareProduction(*order, s.printPaymentSettledLocked(order), time.Now())
	if err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	if changed {
		*order = next
		s.addNotificationLocked(order.UserID, "billing", "实体书开始生产", "《"+order.Title+"》已进入印刷与装订流程。", "/billing")
		s.auditLocked(actor, "admin.print.production", "print_order", order.ID, "实体书进入生产")
		s.markDirtyLocked()
	}
	result := copyValue(*order)
	return &result, nil
}

type PrintShipInput struct {
	TrackingCompany string `json:"trackingCompany"`
	TrackingNo      string `json:"trackingNo"`
}

func (s *Service) ShipPrintOrder(actor identity.Actor, orderID string, input PrintShipInput) (*print.Order, error) {
	trackingCompany := strings.TrimSpace(input.TrackingCompany)
	trackingNo := strings.TrimSpace(input.TrackingNo)
	if trackingCompany == "" || trackingNo == "" {
		return nil, apperr.BadRequest("请填写物流公司和运单号")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "billing.write")
	if err != nil {
		return nil, err
	}
	if len([]rune(trackingCompany)) > 40 || len([]rune(trackingNo)) > 60 {
		return nil, apperr.BadRequest("物流公司最多 40 字、运单号最多 60 字")
	}
	order := s.printOrders[orderID]
	if order == nil {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	next, changed, err := print.PrepareShipment(*order, trackingCompany, trackingNo, s.printPaymentSettledLocked(order), time.Now())
	if err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	if changed {
		*order = next
		s.addNotificationLocked(order.UserID, "billing", "实体书已发货", order.TrackingCompany+" "+order.TrackingNo+"，请留意物流信息。", "/billing")
		s.auditLocked(actor, "admin.print.ship", "print_order", order.ID, "实体书发货："+order.TrackingCompany+" "+order.TrackingNo)
		s.markDirtyLocked()
	}
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) CompletePrintOrder(actor identity.Actor, orderID string) (*print.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "billing.write")
	if err != nil {
		return nil, err
	}
	order := s.printOrders[orderID]
	if order == nil {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	next, changed, err := print.PrepareCompletion(*order, s.printPaymentSettledLocked(order), time.Now())
	if err != nil {
		return nil, apperr.Conflict(err.Error())
	}
	if changed {
		*order = next
		s.auditLocked(actor, "admin.print.complete", "print_order", order.ID, "实体书订单完成")
		s.markDirtyLocked()
	}
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) printQuoteLocked(workID, productID string, copies int) (*print.Quote, *apperr.Error) {
	product := s.printProducts[strings.TrimSpace(productID)]
	if product == nil || !product.Enabled {
		return nil, apperr.BadRequest("印刷规格不存在或已下架")
	}
	work := s.works[workID]
	if work == nil || work.Type != content.WorkTypeBook || work.Status != content.StatusPublished {
		return nil, apperr.BadRequest("仅已发布星页可以制作实体书")
	}
	publication := s.latestPublishedLocked(workID)
	if publication == nil || len(publication.Pages) == 0 {
		return nil, apperr.BadRequest("作品尚未生成可印刷发布快照")
	}
	quote, err := print.BuildQuote(workID, publication.Title, len(publication.Pages), *product, copies, time.Now())
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	return quote, nil
}

func validatePrintAddress(input print.AddressInput) (*print.Address, error) {
	address, err := print.PrepareAddress(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	return address, nil
}

func (s *Service) clearDefaultAddressLocked(userID string) {
	for _, address := range s.addresses {
		if address.UserID == userID && address.IsDefault {
			address.IsDefault = false
			address.UpdatedAt = timestamp.Next(time.Now(), address.UpdatedAt)
		}
	}
}

func (s *Service) hasAddressLocked(userID string) bool {
	for _, address := range s.addresses {
		if address.UserID == userID {
			return true
		}
	}
	return false
}

func (s *Service) printPaymentMatchesLocked(order *print.Order) bool {
	payment := s.orders[order.BillingOrderID]
	return payment != nil && payment.UserID == order.UserID && payment.Kind == "physical_book" && payment.ProductID == order.ProductID && payment.AmountCents == order.AmountCents
}

func (s *Service) printPaymentSettledLocked(order *print.Order) bool {
	return s.printPaymentMatchesLocked(order) && s.orders[order.BillingOrderID].Status == billing.OrderPaid
}

func formatCents(value int64) string {
	return fmt.Sprintf("%.2f", float64(value)/100)
}

func maskPhone(value string) string {
	if len(value) == 11 {
		return value[:3] + "****" + value[7:]
	}
	return value
}
