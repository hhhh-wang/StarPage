package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/print"
)

func (s *Service) seedPrintProducts() {
	products := []print.Product{
		{ID: "print-soft-a4", Name: "软封精印 · A4", Description: "轻巧耐读的日常精印版本，适合家庭与课堂使用。", Binding: "软封胶装", Size: "A4 · 210×297mm", Paper: "200g 铜版纸", Cover: "300g 哑粉封面", BasePriceCents: 6800, PerPageCents: 180, MinPages: 6, MaxPages: 80, ProductionDays: 5, Enabled: true},
		{ID: "print-hard-square", Name: "精装方册 · 20×20", Description: "方形精装绘本，适合作为礼物和长期收藏。", Binding: "方形精装", Size: "20×20cm", Paper: "200g 哑粉纸", Cover: "精装硬壳 + 烫金", BasePriceCents: 12800, PerPageCents: 260, MinPages: 6, MaxPages: 100, ProductionDays: 7, Enabled: true},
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
	sort.SliceStable(result, func(i, j int) bool { return result[i].BasePriceCents < result[j].BasePriceCents })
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
	now := time.Now().UTC()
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
	address.UpdatedAt = time.Now().UTC()
	result := copyValue(*address)
	return &result, nil
}

func (s *Service) DeleteAddress(userID, addressID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	address := s.addresses[addressID]
	if address == nil || address.UserID != userID {
		return apperr.NotFound("收货地址不存在")
	}
	delete(s.addresses, addressID)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	work, appErr := s.currentWorkLocked(userID, input.WorkID)
	if appErr != nil {
		return nil, appErr
	}
	if work.Type != content.WorkTypeBook {
		return nil, apperr.BadRequest("当前仅支持绘本制作实体书")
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
	now := time.Now().UTC()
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
	s.orders[billingOrder.ID] = billingOrder
	order := &print.Order{
		ID:             idgen.New("prt"),
		BillingOrderID: billingOrder.ID,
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
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) GetPrintOrder(userID, orderID string) (*print.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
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
	order := s.printOrders[orderID]
	if order == nil || order.UserID != userID {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	if order.Status != "pending_payment" {
		return nil, apperr.Conflict("当前订单已进入后续流程，不能取消")
	}
	now := time.Now().UTC()
	order.Status = "canceled"
	order.UpdatedAt = now
	if billingOrder := s.orders[order.BillingOrderID]; billingOrder != nil && billingOrder.Status == billing.OrderPending {
		billingOrder.Status = billing.OrderClosed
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
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) StartPrintProduction(actor identity.Actor, orderID string) (*print.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.printOrders[orderID]
	if order == nil {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	if order.Status != "paid" {
		return nil, apperr.Conflict("仅已支付订单可以进入生产")
	}
	now := time.Now().UTC()
	order.Status = "production"
	order.ProductionAt = &now
	order.UpdatedAt = now
	s.addNotificationLocked(order.UserID, "billing", "实体书开始生产", "《"+order.Title+"》已进入印刷与装订流程。", "/billing")
	s.auditLocked(actor, "admin.print.production", "print_order", order.ID, "实体书进入生产")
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
	order := s.printOrders[orderID]
	if order == nil {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	if order.Status != "production" {
		return nil, apperr.Conflict("仅生产中订单可以发货")
	}
	now := time.Now().UTC()
	order.Status = "shipped"
	order.TrackingCompany = truncateRunes(trackingCompany, 40)
	order.TrackingNo = truncateRunes(trackingNo, 60)
	order.ShippedAt = &now
	order.UpdatedAt = now
	s.addNotificationLocked(order.UserID, "billing", "实体书已发货", order.TrackingCompany+" "+order.TrackingNo+"，请留意物流信息。", "/billing")
	s.auditLocked(actor, "admin.print.ship", "print_order", order.ID, "实体书发货："+order.TrackingCompany+" "+order.TrackingNo)
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) CompletePrintOrder(actor identity.Actor, orderID string) (*print.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.printOrders[orderID]
	if order == nil {
		return nil, apperr.NotFound("实体书订单不存在")
	}
	if order.Status != "shipped" {
		return nil, apperr.Conflict("仅已发货订单可以完成")
	}
	now := time.Now().UTC()
	order.Status = "completed"
	order.CompletedAt = &now
	order.UpdatedAt = now
	s.auditLocked(actor, "admin.print.complete", "print_order", order.ID, "实体书订单完成")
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
		return nil, apperr.BadRequest("仅已发布绘本可以制作实体书")
	}
	publication := s.latestPublishedLocked(workID)
	if publication == nil || len(publication.Pages) == 0 {
		return nil, apperr.BadRequest("作品尚未生成可印刷发布快照")
	}
	pageCount := len(publication.Pages)
	if pageCount < product.MinPages || pageCount > product.MaxPages {
		return nil, apperr.BadRequest(fmt.Sprintf("该规格支持 %d-%d 页，当前作品为 %d 页", product.MinPages, product.MaxPages, pageCount))
	}
	if copies <= 0 {
		copies = 1
	}
	if copies > 10 {
		return nil, apperr.BadRequest("单笔订单最多 10 本")
	}
	unitPrice := product.BasePriceCents + int64(pageCount)*product.PerPageCents
	subtotal := unitPrice * int64(copies)
	shipping := int64(800) + int64(maxInt(copies-1, 0))*200
	return &print.Quote{
		WorkID:          workID,
		ProductID:       product.ID,
		Title:           publication.Title,
		PageCount:       pageCount,
		Copies:          copies,
		UnitPriceCents:  unitPrice,
		SubtotalCents:   subtotal,
		ShippingCents:   shipping,
		TotalCents:      subtotal + shipping,
		Currency:        "CNY",
		EstimatedShipAt: time.Now().UTC().AddDate(0, 0, product.ProductionDays+2),
		Product:         copyValue(*product),
	}, nil
}

func validatePrintAddress(input print.AddressInput) (*print.Address, error) {
	recipient := strings.TrimSpace(input.Recipient)
	phone := strings.TrimSpace(input.Phone)
	province := strings.TrimSpace(input.Province)
	city := strings.TrimSpace(input.City)
	district := strings.TrimSpace(input.District)
	detail := strings.TrimSpace(input.Detail)
	if recipient == "" || len([]rune(recipient)) > 30 {
		return nil, apperr.BadRequest("请填写收货人姓名")
	}
	if !validPhone(phone) {
		return nil, apperr.BadRequest("请填写有效的收货手机号")
	}
	if province == "" || city == "" || district == "" || detail == "" {
		return nil, apperr.BadRequest("请完整填写省、市、区和详细地址")
	}
	return &print.Address{
		Recipient: recipient, Phone: phone, Province: province, City: city,
		District: district, Detail: truncateRunes(detail, 160),
		PostalCode: strings.TrimSpace(input.PostalCode), IsDefault: input.IsDefault,
	}, nil
}

func (s *Service) clearDefaultAddressLocked(userID string) {
	for _, address := range s.addresses {
		if address.UserID == userID {
			address.IsDefault = false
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

func formatCents(value int64) string {
	return fmt.Sprintf("%.2f", float64(value)/100)
}

func maskPhone(value string) string {
	if len(value) == 11 {
		return value[:3] + "****" + value[7:]
	}
	return value
}
