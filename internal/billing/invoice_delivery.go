package billing

import (
	"strings"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type InvoiceDeliveryInput struct {
	DeliveryType string `json:"deliveryType"`
	TrackingNo   string `json:"trackingNo"`
}

func (input InvoiceDeliveryInput) Normalize() (InvoiceDeliveryInput, error) {
	input.DeliveryType = strings.ToLower(strings.TrimSpace(input.DeliveryType))
	input.TrackingNo = strings.TrimSpace(input.TrackingNo)
	if input.DeliveryType != "email" && input.DeliveryType != "express" {
		return input, apperr.BadRequest("交付方式需为 email 或 express")
	}
	if input.DeliveryType == "express" && input.TrackingNo == "" {
		return input, apperr.BadRequest("快递寄送需填写运单号")
	}
	if len([]rune(input.TrackingNo)) > 120 {
		return input, apperr.BadRequest("运单号最多 120 个字符")
	}
	return input, nil
}

func (invoice Invoice) CheckDelivery(input InvoiceDeliveryInput) error {
	if invoice.Status != "issued" {
		return apperr.Conflict("仅已开具发票可以交付")
	}
	if input.DeliveryType == "email" && strings.TrimSpace(invoice.Email) == "" {
		return apperr.BadRequest("发票未填写收件邮箱")
	}
	if invoice.DeliveredAt != nil && (invoice.DeliveryType != input.DeliveryType || invoice.TrackingNo != input.TrackingNo) {
		return apperr.Conflict("发票已登记交付，请先核对原记录")
	}
	return nil
}
