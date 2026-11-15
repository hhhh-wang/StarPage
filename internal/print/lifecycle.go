package print

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func PrepareCancel(order Order, paymentUnsettled bool, now time.Time) (Order, bool, error) {
	if !paymentUnsettled {
		return order, false, errors.New("支付订单状态不允许取消实体书订单")
	}
	if order.Status == "canceled" {
		return order, false, nil
	}
	if order.Status != "pending_payment" {
		return order, false, errors.New("当前订单已进入后续流程，不能取消")
	}
	order.Status, order.UpdatedAt = "canceled", timestamp.Next(now, order.UpdatedAt)
	return order, true, nil
}

func PrepareProduction(order Order, paymentSettled bool, now time.Time) (Order, bool, error) {
	if !paymentSettled {
		return order, false, errors.New("支付订单并非已支付，不能进入生产")
	}
	if order.Status == "production" || order.Status == "shipped" || order.Status == "completed" {
		return order, false, nil
	}
	if order.Status != "paid" {
		return order, false, errors.New("仅已支付订单可以进入生产")
	}
	at := timestamp.Next(now, order.UpdatedAt)
	order.Status, order.ProductionAt, order.UpdatedAt = "production", &at, at
	return order, true, nil
}

func PrepareShipment(order Order, company, trackingNo string, paymentSettled bool, now time.Time) (Order, bool, error) {
	company, trackingNo = strings.TrimSpace(company), strings.TrimSpace(trackingNo)
	if company == "" || trackingNo == "" || utf8.RuneCountInString(company) > 40 || utf8.RuneCountInString(trackingNo) > 60 {
		return order, false, errors.New("请填写物流公司和运单号，最多分别为 40 字和 60 字")
	}
	if !paymentSettled {
		return order, false, errors.New("支付订单并非已支付，不能发货")
	}
	if order.Status == "shipped" || order.Status == "completed" {
		if order.TrackingCompany != company || order.TrackingNo != trackingNo {
			return order, false, errors.New("实体书已发货，原运单不能被重复请求替换")
		}
		return order, false, nil
	}
	if order.Status != "production" {
		return order, false, errors.New("仅生产中订单可以发货")
	}
	at := timestamp.Next(now, order.UpdatedAt)
	order.Status, order.TrackingCompany, order.TrackingNo, order.ShippedAt, order.UpdatedAt = "shipped", company, trackingNo, &at, at
	return order, true, nil
}

func PrepareCompletion(order Order, paymentSettled bool, now time.Time) (Order, bool, error) {
	if !paymentSettled {
		return order, false, errors.New("支付订单并非已支付，不能完成实体书订单")
	}
	if order.Status == "completed" {
		return order, false, nil
	}
	if order.Status != "shipped" {
		return order, false, errors.New("仅已发货订单可以完成")
	}
	at := timestamp.Next(now, order.UpdatedAt)
	order.Status, order.CompletedAt, order.UpdatedAt = "completed", &at, at
	return order, true, nil
}
