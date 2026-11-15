package print

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

func NormalizeOrderInput(input CreateOrderInput) (CreateOrderInput, error) {
	input.WorkID, input.ProductID, input.AddressID = strings.TrimSpace(input.WorkID), strings.TrimSpace(input.ProductID), strings.TrimSpace(input.AddressID)
	input.RequestKey = strings.TrimSpace(input.RequestKey)
	if input.WorkID == "" || input.ProductID == "" || input.AddressID == "" {
		return CreateOrderInput{}, errors.New("请选择作品、印刷规格和收货地址")
	}
	if input.Copies <= 0 {
		input.Copies = 1
	}
	if input.Copies > 10 {
		return CreateOrderInput{}, errors.New("单笔订单最多 10 本")
	}
	if input.RequestKey != "" {
		if len(input.RequestKey) < 8 || len(input.RequestKey) > 80 {
			return CreateOrderInput{}, errors.New("实体书请求标识需为 8-80 个字符")
		}
		for _, char := range input.RequestKey {
			if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_') {
				return CreateOrderInput{}, errors.New("实体书请求标识格式错误")
			}
		}
	} else if input.RequestID != "" && input.RequestID != "unavailable" {
		digest := sha256.Sum256([]byte("physical-book:" + input.RequestID))
		input.RequestKey = hex.EncodeToString(digest[:])
	}
	return input, nil
}

func MatchesOrderInput(order Order, input CreateOrderInput) bool {
	return order.WorkID == input.WorkID && order.ProductID == input.ProductID && order.AddressID == input.AddressID && order.Copies == input.Copies
}

func BuildQuote(workID, title string, pageCount int, product Product, copies int, now time.Time) (*Quote, error) {
	if !product.Enabled {
		return nil, errors.New("印刷规格不存在或已下架")
	}
	if product.BasePriceCents < 0 || product.PerPageCents < 0 || product.MinPages <= 0 || product.MaxPages < product.MinPages || product.ProductionDays <= 0 || product.ProductionDays > 3650 {
		return nil, errors.New("印刷规格配置无效")
	}
	if pageCount < product.MinPages || pageCount > product.MaxPages {
		return nil, fmt.Errorf("该规格支持 %d-%d 页，当前作品为 %d 页", product.MinPages, product.MaxPages, pageCount)
	}
	if copies <= 0 {
		copies = 1
	}
	if copies > 10 {
		return nil, errors.New("单笔订单最多 10 本")
	}
	if product.PerPageCents > (math.MaxInt64-product.BasePriceCents)/int64(pageCount) {
		return nil, errors.New("印刷价格超出可计算范围")
	}
	unit := product.BasePriceCents + int64(pageCount)*product.PerPageCents
	shipping := int64(800 + (copies-1)*200)
	if unit > (math.MaxInt64-shipping)/int64(copies) {
		return nil, errors.New("订单金额超出可计算范围")
	}
	subtotal := unit * int64(copies)
	return &Quote{WorkID: workID, ProductID: product.ID, Title: title, PageCount: pageCount, Copies: copies,
		UnitPriceCents: unit, SubtotalCents: subtotal, ShippingCents: shipping, TotalCents: subtotal + shipping,
		Currency: "CNY", EstimatedShipAt: now.UTC().AddDate(0, 0, product.ProductionDays+2), Product: product}, nil
}

func SameOriginalOrder(a, b Order) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return false
	}
	a.CreatedAt, b.CreatedAt = time.Time{}, time.Time{}
	a.Status, b.Status = "", ""
	a.TrackingCompany, b.TrackingCompany, a.TrackingNo, b.TrackingNo = "", "", "", ""
	a.PaidAt, b.PaidAt, a.ProductionAt, b.ProductionAt = nil, nil, nil, nil
	a.ShippedAt, b.ShippedAt, a.CompletedAt, b.CompletedAt = nil, nil, nil, nil
	a.UpdatedAt, b.UpdatedAt = time.Time{}, time.Time{}
	return a == b
}
