package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/billing"
)

func (s *server) billingOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := s.service.BillingOverviewContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, overview)
}

func (s *server) billingAccount(w http.ResponseWriter, r *http.Request) {
	overview, err := s.service.BillingOverviewContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, overview.Account)
}

func (s *server) billingLedger(w http.ResponseWriter, r *http.Request) {
	ledger, err := s.service.LedgerContext(r.Context(), actorFrom(r), queryString(r, "type", "all"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, ledger)
}

func (s *server) billingPlans(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.PlansContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) billingPointPackages(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, billing.PointPackages())
}

func (s *server) billingPricing(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.PricingContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) billingSubscription(w http.ResponseWriter, r *http.Request) {
	overview, err := s.service.BillingOverviewContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, overview.Subscription)
}

func (s *server) billingOrders(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.OrdersContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) billingOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, appErr := s.service.BillingOrderContext(r.Context(), userID(r), orderID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) createOrder(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateOrderInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.CreateOrder(userID(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, order)
}

func (s *server) payOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, err := s.service.PayOrder(userID(r), orderID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) createWeChatNativePayment(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	intent, appErr := s.service.CreateWeChatNativePayment(userID(r), orderID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, intent)
}

func (s *server) requestRefund(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.RefundRequestInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, appErr := s.service.RequestRefund(userID(r), orderID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) billingInvoices(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.InvoicesContext(r.Context(), userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) createInvoice(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.CreateInvoiceInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	invoice, err := s.service.CreateInvoice(userID(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, invoice)
}

func (s *server) billingInvites(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.InviteSummaryContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) adminCoupons(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.AdminCouponsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) adminUpsertCoupon(w http.ResponseWriter, r *http.Request) {
	couponID := chi.URLParam(r, "couponID")
	input, err := decodeJSON[app.CouponInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	coupon, appErr := s.service.UpsertCoupon(actorFrom(r), couponID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, coupon)
}

func (s *server) adminChannels(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.AdminChannelsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) adminUpsertChannel(w http.ResponseWriter, r *http.Request) {
	channelID := chi.URLParam(r, "channelID")
	input, err := decodeJSON[app.ChannelInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	channel, appErr := s.service.UpsertChannel(actorFrom(r), channelID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, channel)
}
