package httpserver

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cms"
)

func (s *server) adminDashboard(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminDashboard())
}

func (s *server) adminAnalytics(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminAnalytics())
}

func (s *server) adminUsers(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminUsers(queryString(r, "q", ""), queryString(r, "status", "")))
}

func (s *server) adminUser(w http.ResponseWriter, r *http.Request) {
	userIDValue, err := requirePathParam(r, "userID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	user, appErr := s.service.AdminUser(userIDValue)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, user)
}

func (s *server) adminUserSessions(w http.ResponseWriter, r *http.Request) {
	userID, err := requirePathParam(r, "userID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	sessions, err := s.service.AdminUserSessions(userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, sessions)
}

func (s *server) adminRevokeUserSessions(w http.ResponseWriter, r *http.Request) {
	userID, err := requirePathParam(r, "userID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	count, err := s.service.AdminRevokeUserSessions(actorFrom(r), userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{"revoked": count})
}

func (s *server) adminUpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	userIDValue, err := requirePathParam(r, "userID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	user, appErr := s.service.AdminUpdateUserStatus(actorFrom(r), userIDValue, input.Status, input.Reason)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, user)
}

func (s *server) adminBatchUpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.AdminUserBatchStatusInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.AdminBatchUpdateUserStatus(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) adminAdjustPoints(w http.ResponseWriter, r *http.Request) {
	userIDValue, err := requirePathParam(r, "userID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	account, appErr := s.service.AdjustPoints(actorFrom(r), userIDValue, input.Amount, input.Reason)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, account)
}

func (s *server) adminWorks(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminWorks(queryString(r, "q", ""), queryString(r, "status", ""), queryString(r, "type", "")))
}

func (s *server) adminWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, appErr := s.service.AdminWork(workID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) adminTakeDownWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, appErr := s.service.AdminTakeDownWork(actorFrom(r), workID, input.Reason)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) adminRestoreWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Note string `json:"note"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, appErr := s.service.AdminRestoreWork(actorFrom(r), workID, input.Note)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) adminBatchTakeDownWorks(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.AdminWorkBatchInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.AdminBatchTakeDownWorks(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) adminBatchRestoreWorks(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.AdminWorkBatchInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.AdminBatchRestoreWorks(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) adminDeletedWorks(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminDeletedWorks(queryString(r, "q", "")))
}

func (s *server) adminRestoreDeletedWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, appErr := s.service.AdminRestoreDeletedWork(actorFrom(r), workID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) adminPurgeWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.AdminPurgeWork(actorFrom(r), workID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"purged": true})
}

func (s *server) adminPatchWork(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AdminWorkPatch](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	work, appErr := s.service.AdminPatchWork(actorFrom(r), workID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, work)
}

func (s *server) adminSeries(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminSeries())
}

func (s *server) adminPatchSeries(w http.ResponseWriter, r *http.Request) {
	seriesID, err := requirePathParam(r, "seriesID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AdminSeriesPatch](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	series, appErr := s.service.AdminPatchSeries(actorFrom(r), seriesID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, series)
}

func (s *server) adminReviews(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminReviews(queryString(r, "status", "")))
}

func (s *server) adminModeration(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.ModerationItems(queryString(r, "status", "")))
}

func (s *server) adminApproveModeration(w http.ResponseWriter, r *http.Request) {
	itemID, err := requirePathParam(r, "moderationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ApproveModerationInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	item, err := s.service.ApproveModeration(actorFrom(r), itemID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, item)
}

func (s *server) adminRejectModeration(w http.ResponseWriter, r *http.Request) {
	itemID, err := requirePathParam(r, "moderationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.RejectModerationInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	item, err := s.service.RejectModeration(actorFrom(r), itemID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, item)
}

func (s *server) adminReports(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminReports(queryString(r, "status", "")))
}

func (s *server) adminApproveReview(w http.ResponseWriter, r *http.Request) {
	reviewID, err := requirePathParam(r, "reviewID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ApproveReviewInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	review, appErr := s.service.ApproveReview(actorFrom(r), reviewID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, review)
}

func (s *server) adminRejectReview(w http.ResponseWriter, r *http.Request) {
	reviewID, err := requirePathParam(r, "reviewID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.RejectReviewInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	review, appErr := s.service.RejectReview(actorFrom(r), reviewID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, review)
}

func (s *server) adminResolveReport(w http.ResponseWriter, r *http.Request) {
	reportID, err := requirePathParam(r, "reportID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ResolveReportInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	report, appErr := s.service.ResolveReport(actorFrom(r), reportID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, report)
}

func (s *server) adminOrders(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminOrders(queryString(r, "status", "")))
}

func (s *server) adminInvoices(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminInvoices())
}

func (s *server) adminPlans(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminPlans())
}

func (s *server) adminRefundOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.RefundOrderInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, appErr := s.service.RefundOrder(actorFrom(r), orderID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) adminReviewRefund(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.RefundReviewInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, appErr := s.service.AdminReviewRefund(actorFrom(r), orderID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) adminIssueInvoice(w http.ResponseWriter, r *http.Request) {
	invoiceID, err := requirePathParam(r, "invoiceID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	invoice, appErr := s.service.IssueInvoice(actorFrom(r), invoiceID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, invoice)
}

func (s *server) adminCloseOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AdminOrderActionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, appErr := s.service.AdminCloseOrder(actorFrom(r), orderID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) adminReconcileOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := requirePathParam(r, "orderID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AdminReconcileOrderInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	order, appErr := s.service.AdminReconcileOrder(actorFrom(r), orderID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, order)
}

func (s *server) adminVoidInvoice(w http.ResponseWriter, r *http.Request) {
	invoiceID, err := requirePathParam(r, "invoiceID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	invoice, appErr := s.service.AdminVoidInvoice(actorFrom(r), invoiceID, input.Reason)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, invoice)
}

func (s *server) adminDeliverInvoice(w http.ResponseWriter, r *http.Request) {
	invoiceID, err := requirePathParam(r, "invoiceID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.InvoiceDeliveryInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	invoice, appErr := s.service.AdminDeliverInvoice(actorFrom(r), invoiceID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, invoice)
}

func (s *server) adminBatchResolveReports(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.BatchReportResolveInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.BatchResolveReports(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) adminRateLimitUser(w http.ResponseWriter, r *http.Request) {
	userIDValue, err := requirePathParam(r, "userID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AdminRateLimitInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	user, appErr := s.service.AdminRateLimitUser(actorFrom(r), userIDValue, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, user)
}

func (s *server) adminClearUserRateLimit(w http.ResponseWriter, r *http.Request) {
	userIDValue, err := requirePathParam(r, "userID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	user, appErr := s.service.AdminClearUserRateLimit(actorFrom(r), userIDValue, input.Reason)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, user)
}

func (s *server) adminCreativeCatalog(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminCreativeCatalog())
}

func (s *server) adminUpdateVoice(w http.ResponseWriter, r *http.Request) {
	voiceID, err := requirePathParam(r, "voiceID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.VoiceUpdateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	voice, appErr := s.service.UpdateVoice(actorFrom(r), voiceID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, voice)
}

func (s *server) adminUpdateMusic(w http.ResponseWriter, r *http.Request) {
	musicID, err := requirePathParam(r, "musicID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.MusicUpdateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	track, appErr := s.service.UpdateMusic(actorFrom(r), musicID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, track)
}

func (s *server) adminUpdateStyle(w http.ResponseWriter, r *http.Request) {
	styleID, err := requirePathParam(r, "styleID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.StyleUpdateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	style, appErr := s.service.UpdateStyle(actorFrom(r), styleID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, style)
}

func (s *server) adminUpdatePlan(w http.ResponseWriter, r *http.Request) {
	planID, err := requirePathParam(r, "planID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[billing.Plan](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	input.ID = planID
	plan, appErr := s.service.UpdatePlan(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, plan)
}

func (s *server) adminUpdatePricing(w http.ResponseWriter, r *http.Request) {
	capability, err := requirePathParam(r, "capability")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.PricingUpdateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	input.Capability = capability
	rule, appErr := s.service.UpdatePricing(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, rule)
}

func (s *server) adminPricingVersions(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.PricingVersions(queryString(r, "capability", "")))
}

func (s *server) adminProviders(w http.ResponseWriter, r *http.Request) {
	providers, models := s.service.AdminProviders()
	writeSuccess(w, r, http.StatusOK, map[string]any{"providers": providers, "models": models})
}

func (s *server) adminModels(w http.ResponseWriter, r *http.Request) {
	_, models := s.service.AdminProviders()
	writeSuccess(w, r, http.StatusOK, models)
}

func (s *server) adminUpdateProvider(w http.ResponseWriter, r *http.Request) {
	providerID, err := requirePathParam(r, "providerID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ProviderUpdateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	provider, appErr := s.service.UpdateProvider(actorFrom(r), providerID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, provider)
}

func (s *server) adminUpdateModel(w http.ResponseWriter, r *http.Request) {
	modelID, err := requirePathParam(r, "modelID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ModelUpdateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	model, appErr := s.service.UpdateModel(actorFrom(r), modelID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, model)
}

func (s *server) adminJobs(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminJobs(queryString(r, "status", ""), queryString(r, "capability", "")))
}

func (s *server) adminRetryJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, appErr := s.service.AdminRetryJob(actorFrom(r), jobID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) adminCancelJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, appErr := s.service.AdminCancelJob(actorFrom(r), jobID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, job)
}

func (s *server) adminArticles(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminArticles(actorFrom(r)))
}

func (s *server) adminUpsertArticle(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[cms.Article](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if articleID := pathParam(r, "articleID"); articleID != "" {
		input.ID = articleID
	}
	article, appErr := s.service.UpsertArticle(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, article)
}

func (s *server) adminReviewArticle(w http.ResponseWriter, r *http.Request) {
	articleID, err := requirePathParam(r, "articleID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ArticleReviewInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	article, appErr := s.service.ReviewArticle(actorFrom(r), articleID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, article)
}

func (s *server) adminActivities(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminActivities(actorFrom(r)))
}

func (s *server) adminBanners(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminBanners(actorFrom(r)))
}

func (s *server) adminUpsertBanner(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[cms.Banner](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if bannerID := pathParam(r, "bannerID"); bannerID != "" {
		input.ID = bannerID
	}
	banner, appErr := s.service.UpsertBanner(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, banner)
}

func (s *server) adminNotices(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminNotices(actorFrom(r)))
}

func (s *server) adminUpsertNotice(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[cms.Notice](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if noticeID := pathParam(r, "noticeID"); noticeID != "" {
		input.ID = noticeID
	}
	notice, appErr := s.service.UpsertNotice(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, notice)
}

func (s *server) adminFAQs(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminFAQs(actorFrom(r)))
}

func (s *server) adminUpsertFAQ(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[cms.FAQ](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if faqID := pathParam(r, "faqID"); faqID != "" {
		input.ID = faqID
	}
	faq, appErr := s.service.UpsertFAQ(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, faq)
}

func (s *server) adminActivitySignups(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminActivitySignups(queryString(r, "activityId", ""), queryString(r, "status", "")))
}

func (s *server) adminExportActivitySignups(w http.ResponseWriter, r *http.Request) {
	activityID, err := requirePathParam(r, "activityID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	content, filename, err := s.service.ActivitySignupCSV(activityID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (s *server) adminReviewActivitySignup(w http.ResponseWriter, r *http.Request) {
	signupID, err := requirePathParam(r, "signupID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ActivitySignupReviewInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	signup, err := s.service.ReviewActivitySignup(actorFrom(r), signupID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, signup)
}

func (s *server) adminUpsertActivity(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[cms.Activity](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if activityID := pathParam(r, "activityID"); activityID != "" {
		input.ID = activityID
	}
	activity, appErr := s.service.UpdateActivity(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, activity)
}

func (s *server) adminBroadcastNotifications(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.NotificationBroadcastInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	broadcast, appErr := s.service.BroadcastNotification(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, broadcast)
}

func (s *server) adminBroadcasts(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminBroadcasts())
}

func (s *server) adminCancelBroadcast(w http.ResponseWriter, r *http.Request) {
	broadcastID, err := requirePathParam(r, "broadcastID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	broadcast, appErr := s.service.CancelBroadcast(actorFrom(r), broadcastID, input.Reason)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, broadcast)
}

func (s *server) adminNotificationTemplates(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminNotificationTemplates())
}

func (s *server) adminTopics(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminTopics(actorFrom(r)))
}

func (s *server) adminUpsertTopic(w http.ResponseWriter, r *http.Request) {
	topicID := chi.URLParam(r, "topicID")
	input, err := decodeJSON[cms.TopicInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	topic, appErr := s.service.UpsertTopic(actorFrom(r), topicID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, topic)
}

func (s *server) adminDeleteTopic(w http.ResponseWriter, r *http.Request) {
	topicID, err := requirePathParam(r, "topicID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteTopic(actorFrom(r), topicID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) adminUpsertNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	templateID := chi.URLParam(r, "templateID")
	input, err := decodeJSON[app.NotificationTemplateInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	template, appErr := s.service.UpsertNotificationTemplate(actorFrom(r), templateID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, template)
}

func (s *server) adminDeleteNotificationTemplate(w http.ResponseWriter, r *http.Request) {
	templateID, err := requirePathParam(r, "templateID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteNotificationTemplate(actorFrom(r), templateID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) adminFeedbacks(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminFeedbacks(queryString(r, "status", "")))
}

func (s *server) adminFeedbackArchive(w http.ResponseWriter, r *http.Request) {
	archive, err := s.service.ExportFeedbackArchive(actorFrom(r), queryString(r, "status", ""))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", archive.Filename))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(archive.Body)
}

func (s *server) adminInvites(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminInvites(queryString(r, "status", "")))
}

func (s *server) adminReviewInvite(w http.ResponseWriter, r *http.Request) {
	inviteID, err := requirePathParam(r, "inviteID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.InviteReviewInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	invite, err := s.service.ReviewInvite(actorFrom(r), inviteID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, invite)
}

func (s *server) adminReplyFeedback(w http.ResponseWriter, r *http.Request) {
	feedbackID, err := requirePathParam(r, "feedbackID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.FeedbackReplyInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	feedback, appErr := s.service.ReplyFeedback(actorFrom(r), feedbackID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, feedback)
}

func (s *server) adminUpdateFeedbackStatus(w http.ResponseWriter, r *http.Request) {
	feedbackID, err := requirePathParam(r, "feedbackID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[struct {
		Status string `json:"status"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	feedback, appErr := s.service.UpdateFeedbackStatus(actorFrom(r), feedbackID, input.Status)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, feedback)
}

func (s *server) adminAudits(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Audits(queryString(r, "prefix", "")))
}

func (s *server) adminFeatureFlags(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.FeatureFlags())
}

func (s *server) adminUpdateFeatureFlag(w http.ResponseWriter, r *http.Request) {
	flagKey, err := requirePathParam(r, "flagKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.FeatureFlagInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	flag, appErr := s.service.UpdateFeatureFlag(actorFrom(r), flagKey, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, flag)
}

func (s *server) adminSettings(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Settings())
}

func (s *server) adminUpdateSettings(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.SiteSettings](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	settings, appErr := s.service.UpdateSettings(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, settings)
}

func (s *server) adminExport(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminDataExport(actorFrom(r)))
}

func (s *server) adminExportCSV(w http.ResponseWriter, r *http.Request) {
	body, filename, err := s.service.AdminExportCSV(actorFrom(r), queryString(r, "table", "users"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *server) adminOrganizations(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminOrganizations())
}

func (s *server) adminCreateOrganization(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.AdminOrganizationInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	organization, appErr := s.service.CreateAdminOrganization(actorFrom(r), input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, organization)
}

func (s *server) adminBulkCreateOrganizations(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[[]app.AdminOrganizationInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	created, failures := s.service.BulkCreateAdminOrganizations(actorFrom(r), input)
	writeSuccess(w, r, http.StatusOK, map[string]any{"created": created, "failed": failures})
}

func (s *server) adminUpdateOrganization(w http.ResponseWriter, r *http.Request) {
	organizationID, err := requirePathParam(r, "organizationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AdminOrganizationPatch](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	organization, appErr := s.service.UpdateAdminOrganization(actorFrom(r), organizationID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, organization)
}

func (s *server) adminActivitySubmissions(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminActivitySubmissions(
		queryString(r, "activityId", ""), queryString(r, "status", ""),
	))
}

func (s *server) adminReviewActivitySubmission(w http.ResponseWriter, r *http.Request) {
	submissionID, err := requirePathParam(r, "submissionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ActivitySubmissionReviewInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	submission, appErr := s.service.ReviewActivitySubmission(actorFrom(r), submissionID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, submission)
}

func (s *server) adminScoreActivitySubmission(w http.ResponseWriter, r *http.Request) {
	submissionID, err := requirePathParam(r, "submissionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.ActivityScoreInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	submission, appErr := s.service.ScoreActivitySubmission(actorFrom(r), submissionID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, submission)
}

func (s *server) adminConsultations(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminConsultations())
}

func (s *server) adminCourses(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminCourses(
		queryString(r, "q", ""), queryString(r, "status", ""), queryString(r, "schoolId", ""),
	))
}

func (s *server) adminCourseSchools(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminCourseSchools())
}

func (s *server) adminTags(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminTags())
}

func (s *server) adminUpsertTag(w http.ResponseWriter, r *http.Request) {
	tagID := chi.URLParam(r, "tagID")
	input, err := decodeJSON[app.AdminTagInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	tag, appErr := s.service.UpsertAdminTag(actorFrom(r), tagID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, tag)
}

func (s *server) adminDeleteTag(w http.ResponseWriter, r *http.Request) {
	tagID, err := requirePathParam(r, "tagID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteAdminTag(actorFrom(r), tagID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) adminTagSuggestedWorks(w http.ResponseWriter, r *http.Request) {
	tagID, err := requirePathParam(r, "tagID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	limit := 8
	if value := queryString(r, "limit", ""); value != "" {
		if parsed, parseErr := strconv.Atoi(value); parseErr == nil {
			limit = parsed
		}
	}
	works, appErr := s.service.AdminTagSuggestedWorks(tagID, limit)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, works)
}

func (s *server) adminLearningAnalytics(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminLearningAnalytics())
}

func (s *server) adminLearningExport(w http.ResponseWriter, r *http.Request) {
	body, filename, appErr := s.service.AdminLearningExport(actorFrom(r))
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *server) adminExportJobs(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminExportJobs(queryString(r, "status", "")))
}

func (s *server) adminCreateExportJob(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		Table string `json:"table"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, appErr := s.service.StartAdminExportJob(actorFrom(r), input.Table)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) adminExportJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, appErr := s.service.AdminExportJob(jobID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, job)
}

func (s *server) adminDownloadExportJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := requirePathParam(r, "jobID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	artifact, body, appErr := s.service.AdminExportJobArtifact(jobID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	w.Header().Set("Content-Type", artifact.MimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", artifact.Name))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *server) adminUpsertCourse(w http.ResponseWriter, r *http.Request) {
	courseID := chi.URLParam(r, "courseID")
	input, decodeErr := decodeJSON[app.AdminCourseInput](w, r)
	if decodeErr != nil {
		writeError(w, r, decodeErr)
		return
	}
	course, appErr := s.service.UpsertAdminCourse(actorFrom(r), courseID, input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, course)
}

func (s *server) adminDeleteCourse(w http.ResponseWriter, r *http.Request) {
	courseID, err := requirePathParam(r, "courseID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if appErr := s.service.DeleteAdminCourse(actorFrom(r), courseID); appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}
