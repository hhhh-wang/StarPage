package billing

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

type OrderInput struct {
	Kind           string `json:"kind"`
	ProductID      string `json:"productId"`
	PaymentMethod  string `json:"paymentMethod"`
	CouponCode     string `json:"couponCode"`
	IdempotencyKey string `json:"idempotencyKey"`
}

func NormalizeOrderInput(input OrderInput) (OrderInput, error) {
	input.Kind = strings.TrimSpace(input.Kind)
	if input.Kind == "" {
		input.Kind = "plan"
	}
	input.ProductID = strings.TrimSpace(input.ProductID)
	input.PaymentMethod = strings.TrimSpace(input.PaymentMethod)
	if input.PaymentMethod == "" {
		input.PaymentMethod = "wechat"
	}
	input.CouponCode = strings.ToUpper(strings.TrimSpace(input.CouponCode))
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)
	if input.Kind != "plan" && input.Kind != "points" {
		return OrderInput{}, errors.New("不支持的订单类型")
	}
	if input.ProductID == "" {
		return OrderInput{}, errors.New("请选择购买项目")
	}
	if len(input.CouponCode) > 24 {
		return OrderInput{}, errors.New("兑换码不能超过 24 个字符")
	}
	if input.IdempotencyKey != "" {
		if len(input.IdempotencyKey) < 8 || len(input.IdempotencyKey) > 80 {
			return OrderInput{}, errors.New("购买请求标识需为 8-80 个字符")
		}
		for _, char := range input.IdempotencyKey {
			if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_') {
				return OrderInput{}, errors.New("购买请求标识格式错误")
			}
		}
	}
	return input, nil
}

func MatchesOrderInput(order Order, input OrderInput) bool {
	return order.Kind == input.Kind && order.ProductID == input.ProductID && order.PaymentMethod == input.PaymentMethod && strings.EqualFold(order.CouponCode, input.CouponCode)
}

type PointPackage struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Points     int64  `json:"points"`
	PriceCents int64  `json:"priceCents"`
}

func PointPackages() []PointPackage {
	return []PointPackage{
		{ID: "points_300", Name: "轻量积分包 · 300 积分", Points: 300, PriceCents: 1900},
		{ID: "points_800", Name: "创作积分包 · 800 积分", Points: 800, PriceCents: 4500},
		{ID: "points_2000", Name: "畅享积分包 · 2000 积分", Points: 2000, PriceCents: 9900},
	}
}

type InvoiceInput struct {
	OrderID   string `json:"orderId"`
	Title     string `json:"title"`
	TaxNumber string `json:"taxNumber"`
	Email     string `json:"email"`
}

func NormalizeInvoiceInput(input InvoiceInput) (InvoiceInput, error) {
	input.OrderID = strings.TrimSpace(input.OrderID)
	input.Title = strings.TrimSpace(input.Title)
	input.TaxNumber = strings.TrimSpace(input.TaxNumber)
	input.Email = strings.TrimSpace(input.Email)
	if input.OrderID == "" || input.Title == "" || input.TaxNumber == "" {
		return InvoiceInput{}, errors.New("请选择订单并填写发票抬头和税号")
	}
	if utf8.RuneCountInString(input.Title) > 100 || utf8.RuneCountInString(input.TaxNumber) > 30 {
		return InvoiceInput{}, errors.New("发票抬头最多 100 个字符，税号最多 30 个字符")
	}
	if input.Email != "" {
		address, err := mail.ParseAddress(input.Email)
		if err != nil || address.Address != input.Email || len(input.Email) > 254 {
			return InvoiceInput{}, errors.New("请输入有效的接收邮箱，或留空")
		}
	}
	return input, nil
}

func ValidateSettlement(order Order, plan *Plan) error {
	if order.Status != OrderPending {
		return errors.New("订单状态不允许结算")
	}
	if order.AmountCents < 0 {
		return errors.New("订单金额无效")
	}
	switch order.Kind {
	case "plan":
		if plan == nil {
			return errors.New("套餐配置缺失")
		}
	case "points":
		if order.Points <= 0 {
			return errors.New("订单积分无效")
		}
	case "physical_book":
	default:
		return errors.New("不支持的订单类型")
	}
	return nil
}
