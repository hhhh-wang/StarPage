package httpserver

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/version"
)

type serviceInfo struct {
	Name        string `json:"name"`
	Status      string `json:"status"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
	Time        string `json:"time"`
}

type server struct {
	cfg     config.Config
	logger  *slog.Logger
	service *app.Service
	limiter *rateLimiter
	alerts  *alertNotifier
}

// NewRouter keeps the original small constructor for tests and embedders.
func NewRouter(cfg config.Config, logger *slog.Logger) http.Handler {
	return NewRouterWithService(cfg, logger, app.New(cfg, logger))
}

func NewRouterWithService(cfg config.Config, logger *slog.Logger, service *app.Service) http.Handler {
	s := &server{
		cfg:     cfg,
		logger:  logger,
		service: service,
		limiter: newConfiguredRateLimiter(cfg.RedisURL, logger),
		alerts:  newAlertNotifier(cfg, logger),
	}
	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(adminResponseNoStore)
	router.Use(s.globalAPIRateLimit)
	router.Use(requestTimeout)
	router.Use(s.requestLogger)
	router.Use(securityHeaders)
	router.Use(s.persistMutations)
	router.Use(s.maintenanceGate)
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.AllowedOrigins,
		AllowedMethods:   []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID", "Idempotency-Key", "X-Admin-Token", "X-Org-Token"},
		ExposedHeaders:   []string{"X-Request-ID", "X-Trace-ID", "Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	router.Use(mutationOriginGuard(cfg.AllowedOrigins))

	router.Get("/", s.root)
	router.Get("/healthz", healthHandler(cfg, "api"))
	router.Get("/metrics", s.metrics)
	router.Post("/webhooks/payment", s.paymentWebhook)
	router.Post("/webhooks/wechat-pay", s.wechatPayWebhook)
	router.Post("/internal/jobs/{jobID}/process", s.processWorkerJob)
	router.Post("/internal/jobs/{jobID}/fail", s.failWorkerJob)

	router.Route("/api/v1", func(r chi.Router) {
		r.Use(privateNoStore)
		r.Get("/healthz", healthHandler(cfg, "user-api"))
		r.Get("/jobs/{jobID}/events", s.jobEvents)

		r.Group(func(r chi.Router) {
			r.Use(s.rateLimited(20, time.Minute, "auth"))
			r.Post("/auth/register", s.register)
			r.Post("/auth/login", s.login)
			r.Post("/auth/sms/send", s.sendSMS)
			r.Post("/auth/password/reset", s.resetPassword)
			r.Post("/auth/refresh", s.refresh)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireUser)
			r.Get("/media/assets/{assetID}/content", s.assetContent)
			r.Head("/media/assets/{assetID}/content", s.assetContent)
			r.Get("/media/assets/{assetID}/thumb", s.assetThumbnail)
			r.Head("/media/assets/{assetID}/thumb", s.assetThumbnail)
			r.Get("/media/artworks/{filename}", s.artwork)
			r.Head("/media/artworks/{filename}", s.artwork)

			r.Post("/auth/logout", s.logout)
			r.Get("/me", s.me)
			r.Patch("/me", s.patchMe)
			r.Post("/me/checkin", s.checkin)
			r.Get("/me/notifications", s.notifications)
			r.Post("/me/notifications/{notificationID}/read", s.readNotification)
			r.Post("/me/notifications/read-all", s.readAllNotifications)
			r.Get("/me/sessions", s.sessions)
			r.Delete("/me/sessions/{sessionID}", s.revokeSession)
			r.Post("/me/sessions/revoke-others", s.revokeOtherSessions)
			r.Get("/me/agreements", s.agreements)
			r.Post("/me/agreements/accept", s.acceptAgreements)
			r.Post("/me/feedback", s.submitFeedback)
			r.Post("/me/data-export", s.exportPersonalData)
			r.Get("/me/deletion", s.accountDeletionStatus)
			r.Post("/me/deletion", s.requestAccountDeletion)
			r.Delete("/me/deletion", s.cancelAccountDeletion)
			r.Get("/me/guardian-consent", s.guardianConsent)
			r.Post("/me/guardian-consent/request-code", s.requestGuardianConsentCode)
			r.Post("/me/guardian-consent", s.submitGuardianConsent)
			r.Delete("/me/guardian-consent", s.revokeGuardianConsent)

			r.Get("/works", s.listWorks)
			r.Get("/content-commands/{requestKey}", s.contentCommand)
			r.Post("/works", s.createWork)
			r.Get("/works/{workID}", s.getWork)
			r.Patch("/works/{workID}", s.patchWork)
			r.Delete("/works/{workID}", s.deleteWork)
			r.Post("/works/{workID}/duplicate", s.duplicateWork)
			r.Post("/works/{workID}/restore", s.restoreWork)
			r.Delete("/works/{workID}/purge", s.purgeWork)
			r.Get("/works/{workID}/book", s.getBook)
			r.Patch("/works/{workID}/book", s.patchBook)
			r.Get("/works/{workID}/video", s.getVideoProject)
			r.Patch("/works/{workID}/video", s.patchVideoProject)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/video/script/generate", s.generateVideoScript)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/video/storyboard/generate", s.generateVideoStoryboard)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/video/shots/{shotID}/generate", s.generateVideoShot)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/video/cover/generate", s.generateVideoCover)
			r.Get("/works/{workID}/video/export-options", s.videoExportOptions)
			r.Post("/works/{workID}/video/export-ticket", s.videoExportTicket)
			r.Post("/works/{workID}/video/export-ticket/{ticketID}/complete", s.completeVideoExport)
			r.Post("/works/{workID}/characters", s.addCharacter)
			r.Delete("/works/{workID}/characters/{characterID}", s.deleteCharacter)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/story/generate", s.generateStory)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/storyboard/generate", s.generateStoryboard)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/characters/generate", s.generateCharacter)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/pages/{pageID}/generate", s.generatePageArt)
			r.Get("/works/{workID}/pages/generation-estimate", s.estimateBatchPages)
			r.With(s.rateLimitedActor(10, time.Minute, "generation")).Post("/works/{workID}/pages/generate-all", s.generateAllPages)
			r.Post("/works/{workID}/pages/generation-cancel", s.cancelWorkJobs)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/works/{workID}/pages/{pageID}/tts", s.generateNarration)

			r.Get("/works/{workID}/editor", s.getDocument)
			r.Put("/works/{workID}/editor", s.saveDocument)
			r.Get("/works/{workID}/editor/commands/{requestKey}", s.editorCommand)
			r.Get("/works/{workID}/versions", s.listVersions)
			r.Post("/works/{workID}/versions", s.createVersion)
			r.Get("/works/{workID}/versions/{versionID}", s.getVersion)
			r.Get("/works/{workID}/versions/{versionID}/diff", s.diffVersion)
			r.Post("/works/{workID}/versions/{versionID}/restore", s.restoreVersion)
			r.Post("/works/{workID}/pages", s.addPage)
			r.Delete("/works/{workID}/pages/{pageID}", s.deletePage)
			r.Post("/works/{workID}/publish", s.publishWork)
			r.Post("/works/{workID}/unpublish", s.unpublishWork)
			r.Get("/works/{workID}/publication-commands/{requestKey}", s.publicationCommand)
			r.Get("/works/{workID}/notary", s.getNotary)
			r.Post("/works/{workID}/notary", s.createNotary)
			r.Get("/works/{workID}/notary/certificate", s.downloadNotaryCertificate)
			r.Post("/works/{workID}/notary/certificate", s.downloadNotaryCertificate)

			r.Get("/series", s.listSeries)
			r.Get("/series/{seriesID}", s.getSeries)
			r.Post("/series", s.createSeries)
			r.Patch("/series/{seriesID}", s.patchSeries)
			r.Post("/series/{seriesID}/reorder", s.reorderSeries)
			r.Post("/videos", s.createVideoProject)
			r.Post("/cards", s.createCardSet)
			r.Get("/cards/{workID}", s.getCardSet)
			r.Patch("/cards/{workID}", s.patchCardSet)
			r.Get("/cards/{workID}/export", s.exportCardSet)
			r.Post("/cards/{workID}/cards", s.addCard)
			r.Patch("/cards/{workID}/cards/{cardID}", s.patchCard)
			r.Delete("/cards/{workID}/cards/{cardID}", s.deleteCard)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/cards/{workID}/cards/{cardID}/generate", s.generateCardArt)
			r.Get("/characters", s.characterLibrary)
			r.Post("/characters", s.createLibraryCharacter)
			r.Get("/characters/{characterID}/versions", s.libraryCharacterVersions)
			r.Post("/characters/{characterID}/versions/{versionID}/restore", s.restoreLibraryCharacterVersion)
			r.Post("/characters/{characterID}/duplicate", s.duplicateLibraryCharacter)
			r.Post("/characters/{characterID}/use", s.useLibraryCharacter)
			r.Patch("/characters/{characterID}", s.updateLibraryCharacter)
			r.Delete("/characters/{characterID}", s.deleteLibraryCharacter)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/characters/{characterID}/generate", s.generateLibraryCharacter)
			r.Get("/jobs", s.listJobs)
			r.Post("/jobs/estimate", s.estimateJob)
			r.Get("/jobs/{jobID}", s.getJob)
			r.Delete("/jobs/{jobID}", s.deleteJob)
			r.Post("/jobs/{jobID}/cancel", s.cancelJob)
			r.Post("/jobs/{jobID}/retry", s.retryJob)

			r.Get("/tools", s.tools)
			r.Get("/tools/{toolKey}", s.tool)
			r.With(s.rateLimitedActor(30, time.Minute, "generation")).Post("/tools/{toolKey}/runs", s.runTool)
			r.Get("/presets", s.presets)
			r.Post("/presets", s.createPreset)
			r.Post("/presets/{presetID}/use", s.markPresetUsed)

			r.Get("/catalog/voices", s.voices)
			r.Get("/voice-clones", s.voiceClones)
			r.Delete("/voice-clones/{voiceID}", s.revokeVoiceClone)
			r.Get("/catalog/music", s.music)
			r.Get("/catalog/styles", s.styles)
			r.Get("/catalog/character-motion", s.characterMotionCatalog)
			r.Get("/catalog/card-themes", s.cardThemes)

			r.Get("/billing", s.billingOverview)
			r.Get("/billing/account", s.billingAccount)
			r.Get("/billing/free-quota", s.freeQuota)
			r.Post("/billing/free-quota/claim", s.claimDailyPoints)
			r.Get("/billing/ledger", s.billingLedger)
			r.Get("/billing/plans", s.billingPlans)
			r.Get("/billing/point-packages", s.billingPointPackages)
			r.Get("/billing/pricing", s.billingPricing)
			r.Get("/billing/subscription", s.billingSubscription)
			r.Get("/billing/orders", s.billingOrders)
			r.Post("/billing/orders", s.createOrder)
			r.Get("/billing/orders/{orderID}", s.billingOrder)
			r.Post("/billing/orders/{orderID}/pay", s.payOrder)
			r.Post("/billing/orders/{orderID}/wechat-native", s.createWeChatNativePayment)
			r.Post("/billing/orders/{orderID}/refund-request", s.requestRefund)
			r.Get("/billing/invoices", s.billingInvoices)
			r.Post("/billing/invoices", s.createInvoice)
			r.Get("/billing/invites", s.billingInvites)
			r.Get("/print/products", s.printProducts)
			r.Get("/me/addresses", s.printAddresses)
			r.Post("/me/addresses", s.createPrintAddress)
			r.Patch("/me/addresses/{addressID}", s.updatePrintAddress)
			r.Delete("/me/addresses/{addressID}", s.deletePrintAddress)
			r.Post("/works/{workID}/print/quote", s.printQuote)
			r.Get("/print/orders", s.printOrders)
			r.Post("/print/orders", s.createPrintOrder)
			r.Get("/print/orders/{printOrderID}", s.printOrder)
			r.Delete("/print/orders/{printOrderID}", s.cancelPrintOrder)

			r.Get("/community/favorites", s.favoritePublications)
			r.Get("/me/reading-progress/{publicationID}", s.getReadingProgress)
			r.Put("/me/reading-progress/{publicationID}", s.saveReadingProgress)
			r.Post("/community/publications/{publicationID}/like", s.toggleLike)
			r.Post("/community/publications/{publicationID}/favorite", s.toggleFavorite)
			r.Post("/community/publications/{publicationID}/comments", s.addComment)
			r.Post("/community/reports", s.submitReport)
			r.Get("/community/reports", s.myReports)
			r.Get("/me/activity-signups", s.myActivitySignups)
			r.Get("/me/assignments", s.myAssignments)
			r.Post("/me/assignments/{assignmentID}/submissions", s.submitAssignment)
			r.Get("/me/course-progress/{courseID}", s.courseLearningProgress)
			r.Get("/me/courses", s.studentCourses)
			r.Get("/me/courses/{courseID}", s.learningCourse)
			r.Post("/me/course-progress/{courseID}/lessons/{lessonID}/complete", s.completeCourseLesson)
			r.Delete("/me/course-progress/{courseID}/lessons/{lessonID}/complete", s.uncompleteCourseLesson)

			r.Get("/media/assets", s.mediaAssets)
			r.Get("/media/favorites", s.favoriteAssets)
			r.Get("/artifacts/{artifactID}/download", s.downloadArtifact)
			r.With(s.rateLimitedActor(20, time.Minute, "upload")).Post("/media/uploads", s.uploadAsset)
			r.With(s.rateLimitedActor(20, time.Minute, "upload")).Post("/media/direct-uploads", s.createDirectUploadTicket)
			r.With(s.rateLimitedActor(20, time.Minute, "upload")).Post("/media/direct-uploads/complete", s.completeDirectUpload)
			r.With(s.rateLimitedActor(20, time.Minute, "upload-ticket")).Post("/media/upload-tickets", s.createUploadTicket)
			r.With(s.rateLimitedActor(20, time.Minute, "upload")).Post("/media/uploads/ticket", s.uploadWithTicket)
			r.Post("/media/assets/{assetID}/favorite", s.toggleAssetFavorite)
			r.Delete("/media/assets/{assetID}", s.deleteAsset)

			r.With(s.rateLimitedActor(10, time.Minute, "export")).Post("/exports", s.createExport)
			r.Get("/exports", s.listExports)
		})
	})

	router.Route("/api/public/v1", func(r chi.Router) {
		r.Use(s.optionalUser)
		r.Group(func(r chi.Router) {
			r.Use(s.rateLimited(300, time.Minute, "public-read"))
			r.Get("/home", s.home)
			r.Get("/config/plans", s.billingPlans)
			r.Get("/config/pricing", s.billingPricing)
			r.Get("/community/publications", s.publications)
			r.Get("/community/publications/{publicationID}", s.publication)
			r.Get("/community/publications/{publicationID}/comments", s.publicComments)
			r.Get("/community/series/{seriesID}", s.publicSeries)
			r.Get("/cms/articles", s.articles)
			r.Get("/cms/articles/{slug}", s.article)
			r.Get("/cms/activities", s.activities)
			r.Get("/cms/activities/{activityID}", s.activity)
			r.Get("/cms/activities/{activityID}/competition", s.activityCompetition)
			r.Get("/cms/faqs", s.faqs)
			r.Get("/cms/notices", s.notices)
			r.Get("/cms/topics", s.publicTopics)
			r.Get("/cms/topics/{topicID}", s.publicTopic)
			r.Get("/edu/courses", s.courses)
			r.Get("/edu/courses/{courseID}", s.course)
			r.Get("/kids/home", s.kidsHome)
			r.Get("/notary/{certificateNo}", s.verifyNotary)
			r.Get("/artworks/{filename}", s.artwork)
			r.Head("/artworks/{filename}", s.artwork)
			r.Get("/assets/{assetID}/content", s.assetContent)
			r.Head("/assets/{assetID}/content", s.assetContent)
			r.Get("/assets/{assetID}/thumb", s.assetThumbnail)
			r.Head("/assets/{assetID}/thumb", s.assetThumbnail)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.rateLimited(30, time.Minute, "public-write"))
			r.Post("/community/publications/{publicationID}/view", s.recordView)
			r.Post("/edu/consultations", s.createConsultation)
			r.With(s.optionalUser).Post("/cms/activities/{activityID}/signup", s.signupActivity)
			r.Post("/cms/activities/{activityID}/submissions", s.submitActivityWork)
		})
	})

	router.Route("/api/v1/public", func(r chi.Router) {
		r.Use(s.optionalUser)
		r.Use(s.rateLimited(300, time.Minute, "public-read"))
		// 更具体的 /api/v1/public 子路由会覆盖 /api/v1 下的同名路径，
		// 因此公开配置必须注册在这里，否则始终 404。
		r.Get("/config", s.publicConfig)
		r.Get("/community/publications", s.publications)
		r.Get("/community/publications/{publicationID}", s.publication)
	})

	router.Route("/api/admin/v1", func(r chi.Router) {
		r.Get("/healthz", healthHandler(cfg, "admin-api"))
		r.With(s.rateLimited(12, time.Minute, "admin-auth")).Post("/auth/login", s.adminLogin)
		r.With(s.rateLimited(30, time.Minute, "admin-refresh")).Post("/auth/refresh", s.adminRefresh)
		r.With(s.rateLimited(30, time.Minute, "admin-mfa-enrollment")).Get("/auth/mfa/enrollments/{enrollmentID}", s.adminMFAEnrollment)
		r.With(s.rateLimited(20, time.Minute, "admin-mfa-confirm")).Post("/auth/mfa/enrollments/{enrollmentID}/confirm", s.adminMFAConfirm)
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin(""))
			r.Get("/media/assets/{assetID}/content", s.assetContent)
			r.Head("/media/assets/{assetID}/content", s.assetContent)
			r.Get("/media/assets/{assetID}/thumb", s.assetThumbnail)
			r.Head("/media/assets/{assetID}/thumb", s.assetThumbnail)
			r.Get("/media/artworks/{filename}", s.artwork)
			r.Head("/media/artworks/{filename}", s.artwork)
			r.Get("/auth/me", s.adminMe)
			r.Post("/auth/logout", s.adminLogout)
			r.Get("/auth/mfa/status", s.adminMFAStatus)
			r.Get("/content-commands/{requestKey}", s.contentCommand)
			r.With(s.rateLimitedActor(10, time.Minute, "admin-mfa-begin")).Post("/auth/mfa/begin", s.adminMFABegin)
			r.With(s.rateLimitedActor(10, time.Minute, "admin-mfa-disable")).Post("/auth/mfa/disable", s.adminMFADisable)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("dashboard.view"))
			r.Get("/dashboard", s.adminDashboard)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("billing.read"))
			r.Get("/analytics", s.adminAnalytics)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("users.read"))
			r.Get("/users", s.adminUsers)
			r.Get("/users/{userID}", s.adminUser)
			r.Get("/users/{userID}/sessions", s.adminUserSessions)
			r.Get("/organizations", s.adminOrganizations)
			r.Get("/consultations", s.adminConsultations)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("courses.read"))
			r.Get("/courses", s.adminCourses)
			r.Get("/course-schools", s.adminCourseSchools)
			r.Get("/learning-analytics", s.adminLearningAnalytics)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("courses.export"))
			r.Get("/learning-analytics/export", s.adminLearningExport)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("courses.write"))
			r.Post("/courses", s.adminUpsertCourse)
			r.Patch("/courses/{courseID}", s.adminUpsertCourse)
			r.Patch("/courses/{courseID}/status", s.adminCourseStatus)
			r.Delete("/courses/{courseID}", s.adminDeleteCourse)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("admins.read"))
			r.Get("/admins", s.adminAccounts)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("admins.write"))
			r.Post("/admins", s.adminCreateAccount)
			r.Patch("/admins/{adminID}", s.adminUpdateAccount)
			r.Get("/admins/commands/{requestKey}", s.adminAccountCommand)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("users.write"))
			r.Post("/users/batch/status", s.adminBatchUpdateUserStatus)
			r.Patch("/users/{userID}/status", s.adminUpdateUserStatus)
			r.Post("/users/{userID}/points", s.adminAdjustPoints)
			r.Post("/users/{userID}/sessions/revoke", s.adminRevokeUserSessions)
			r.Post("/users/{userID}/rate-limit", s.adminRateLimitUser)
			r.Post("/users/{userID}/rate-limit/clear", s.adminClearUserRateLimit)
			r.Post("/organizations", s.adminCreateOrganization)
			r.Post("/organizations/bulk", s.adminBulkCreateOrganizations)
			r.Patch("/organizations/{organizationID}", s.adminUpdateOrganization)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("works.preview"))
			r.Get("/publications/{publicationID}", s.adminPublication)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("works.read"))
			r.Get("/works", s.adminWorks)
			r.Get("/works/{workID}", s.adminWork)
			r.Get("/series", s.adminSeries)
			r.Get("/works/trash", s.adminDeletedWorks)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("reviews.write"))
			r.Post("/works/{workID}/takedown", s.adminTakeDownWork)
			r.Post("/works/{workID}/restore", s.adminRestoreWork)
			r.Post("/works/batch/takedown", s.adminBatchTakeDownWorks)
			r.Post("/works/batch/restore", s.adminBatchRestoreWorks)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("works.write"))
			r.Patch("/works/{workID}", s.adminPatchWork)
			r.Patch("/series/{seriesID}", s.adminPatchSeries)
			r.Post("/works/{workID}/trash/restore", s.adminRestoreDeletedWork)
			r.Delete("/works/{workID}/trash", s.adminPurgeWork)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("reviews.read"))
			r.Get("/reviews", s.adminReviews)
			r.Get("/moderation", s.adminModeration)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("reports.read"))
			r.Get("/reports", s.adminReports)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("reviews.write"))
			r.Post("/reviews/{reviewID}/approve", s.adminApproveReview)
			r.Post("/reviews/{reviewID}/reject", s.adminRejectReview)
			r.Get("/works/{workID}/publication-commands/{requestKey}", s.publicationCommand)
			r.Post("/moderation/{moderationID}/approve", s.adminApproveModeration)
			r.Post("/moderation/{moderationID}/reject", s.adminRejectModeration)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("reports.write"))
			r.Post("/reports/{reportID}/resolve", s.adminResolveReport)
			r.Post("/reports/batch", s.adminBatchResolveReports)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin(""))
			r.Get("/moderation-commands/{requestKey}", s.adminModerationCommand)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("billing.read"))
			r.Get("/orders", s.adminOrders)
			r.Get("/print/orders", s.adminPrintOrders)
			r.Get("/invoices", s.adminInvoices)
			r.Get("/plans", s.adminPlans)
			r.Get("/pricing", s.billingPricing)
			r.Get("/pricing/versions", s.adminPricingVersions)
			r.Get("/coupons", s.adminCoupons)
			r.Get("/channels", s.adminChannels)
			r.Get("/points/reconciliation", s.adminPointsReconciliation)
			r.Get("/points/users/{userID}/ledger", s.adminUserLedger)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("billing.write"))
			r.Post("/orders/{orderID}/refund", s.adminRefundOrder)
			r.Post("/orders/{orderID}/refund-review", s.adminReviewRefund)
			r.Post("/orders/{orderID}/close", s.adminCloseOrder)
			r.Post("/orders/{orderID}/reconcile", s.adminReconcileOrder)
			r.Post("/print/orders/{printOrderID}/production", s.adminStartPrintProduction)
			r.Post("/print/orders/{printOrderID}/ship", s.adminShipPrintOrder)
			r.Post("/print/orders/{printOrderID}/complete", s.adminCompletePrintOrder)
			r.Post("/invoices/{invoiceID}/issue", s.adminIssueInvoice)
			r.Post("/invoices/{invoiceID}/void", s.adminVoidInvoice)
			r.Post("/invoices/{invoiceID}/deliver", s.adminDeliverInvoice)
			r.Patch("/plans/{planID}", s.adminUpdatePlan)
			r.Patch("/pricing/{capability}", s.adminUpdatePricing)
			r.Post("/coupons", s.adminUpsertCoupon)
			r.Patch("/coupons/{couponID}", s.adminUpsertCoupon)
			r.Post("/channels", s.adminUpsertChannel)
			r.Patch("/channels/{channelID}", s.adminUpsertChannel)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("ai.read"))
			r.Get("/ai/providers", s.adminProviders)
			r.Get("/ai/models", s.adminModels)
			r.Get("/ai/catalog", s.adminCreativeCatalog)
			r.Get("/ai/presets", s.adminOfficialPresets)
			r.Get("/card-themes", s.adminCardThemes)
			r.Get("/card-themes/{themeID}/versions", s.adminCardThemeVersions)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("jobs.read"))
			r.Get("/jobs", s.adminJobs)
			r.Get("/jobs/{jobID}", s.adminJob)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("jobs.write"))
			r.Get("/jobs/{jobID}/retry-estimate", s.adminRetryEstimate)
			r.Post("/jobs/{jobID}/retry", s.adminRetryJob)
			r.Post("/jobs/{jobID}/cancel", s.adminCancelJob)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("ai.write"))
			r.Patch("/ai/providers/{providerID}", s.adminUpdateProvider)
			r.Patch("/ai/models/{modelID}", s.adminUpdateModel)
			r.Patch("/ai/catalog/voices/{voiceID}", s.adminUpdateVoice)
			r.Patch("/ai/catalog/music/{musicID}", s.adminUpdateMusic)
			r.Patch("/ai/catalog/styles/{styleID}", s.adminUpdateStyle)
			r.Post("/ai/presets", s.adminUpsertOfficialPreset)
			r.Patch("/ai/presets/{presetID}", s.adminUpsertOfficialPreset)
			r.Delete("/ai/presets/{presetID}", s.adminDeleteOfficialPreset)
			r.Post("/card-themes", s.adminUpsertCardTheme)
			r.Patch("/card-themes/{themeID}", s.adminUpsertCardTheme)
			r.Delete("/card-themes/{themeID}", s.adminDeleteCardTheme)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("cms.read"))
			r.Get("/cms/articles", s.adminArticles)
			r.Get("/cms/articles/{articleID}", s.adminArticle)
			// 编辑与撤下使用同一路径，由文章用例按动作分别核对写入和发布权限。
			r.Patch("/cms/articles/{articleID}", s.adminUpsertArticle)
			r.Get("/tags", s.adminTags)
			r.Get("/tags/{tagID}/suggested-works", s.adminTagSuggestedWorks)
			r.Get("/activities", s.adminActivities)
			r.Get("/activity-signups", s.adminActivitySignups)
			r.Get("/activities/{activityID}/signups/export", s.adminExportActivitySignups)
			r.Get("/banners", s.adminBanners)
			r.Get("/topics", s.adminTopics)
			r.Get("/notices", s.adminNotices)
			r.Get("/faqs", s.adminFAQs)
			r.Get("/feedback", s.adminFeedbacks)
			r.Get("/notifications/broadcasts", s.adminBroadcasts)
			r.Get("/notifications/templates", s.adminNotificationTemplates)
			r.Get("/invites", s.adminInvites)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("activities.read"))
			r.Get("/activity-submissions", s.adminActivitySubmissions)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("activities.review"))
			r.Post("/activity-submissions/{submissionID}/review", s.adminReviewActivitySubmission)
			r.Post("/activity-submissions/{submissionID}/score", s.adminScoreActivitySubmission)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("cms.write"))
			r.Post("/cms/articles", s.adminUpsertArticle)
			r.Post("/tags", s.adminUpsertTag)
			r.Patch("/tags/{tagID}", s.adminUpsertTag)
			r.Delete("/tags/{tagID}", s.adminDeleteTag)
			r.Post("/activities", s.adminUpsertActivity)
			r.Patch("/activities/{activityID}", s.adminUpsertActivity)
			r.Post("/banners", s.adminUpsertBanner)
			r.Patch("/banners/{bannerID}", s.adminUpsertBanner)
			r.Post("/topics", s.adminUpsertTopic)
			r.Patch("/topics/{topicID}", s.adminUpsertTopic)
			r.Delete("/topics/{topicID}", s.adminDeleteTopic)
			r.Post("/notices", s.adminUpsertNotice)
			r.Patch("/notices/{noticeID}", s.adminUpsertNotice)
			r.Post("/faqs", s.adminUpsertFAQ)
			r.Patch("/faqs/{faqID}", s.adminUpsertFAQ)
			r.Post("/activity-signups/{signupID}/review", s.adminReviewActivitySignup)
			r.Get("/feedback/archive.zip", s.adminFeedbackArchive)
			r.Post("/feedback/{feedbackID}/reply", s.adminReplyFeedback)
			r.Patch("/feedback/{feedbackID}/status", s.adminUpdateFeedbackStatus)
			r.Post("/notifications/broadcast", s.adminBroadcastNotifications)
			r.Post("/notifications/broadcasts/{broadcastID}/cancel", s.adminCancelBroadcast)
			r.Post("/notifications/templates", s.adminUpsertNotificationTemplate)
			r.Patch("/notifications/templates/{templateID}", s.adminUpsertNotificationTemplate)
			r.Delete("/notifications/templates/{templateID}", s.adminDeleteNotificationTemplate)
			r.Post("/invites/{inviteID}/review", s.adminReviewInvite)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("cms.review"))
			r.Post("/cms/articles/{articleID}/review", s.adminReviewArticle)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("audit.read"))
			r.Get("/audit", s.adminAudits)
			r.Get("/system/flags", s.adminFeatureFlags)
			r.Get("/system/settings", s.adminSettings)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("system.write"))
			r.Patch("/system/flags/{flagKey}", s.adminUpdateFeatureFlag)
			r.Patch("/system/settings", s.adminUpdateSettings)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin("data.export"))
			r.Get("/export", s.adminExport)
			r.Get("/export.csv", s.adminExportCSV)
			r.Get("/export-jobs", s.adminExportJobs)
			r.Post("/export-jobs", s.adminCreateExportJob)
			r.Get("/export-jobs/{jobID}", s.adminExportJob)
			r.Get("/export-jobs/{jobID}/download", s.adminDownloadExportJob)
		})
	})

	router.Route("/api/org/v1", func(r chi.Router) {
		r.Use(privateNoStore)
		r.Get("/healthz", healthHandler(cfg, "org-api"))
		r.With(s.rateLimited(12, time.Minute, "org-auth")).Post("/auth/login", s.orgLogin)
		r.With(s.rateLimited(30, time.Minute, "org-refresh")).Post("/auth/refresh", s.orgRefresh)
		r.Group(func(r chi.Router) {
			r.Use(s.requireOrg)
			r.Get("/media/assets/{assetID}/content", s.assetContent)
			r.Head("/media/assets/{assetID}/content", s.assetContent)
			r.Get("/media/assets/{assetID}/thumb", s.assetThumbnail)
			r.Head("/media/assets/{assetID}/thumb", s.assetThumbnail)
			r.Get("/media/artworks/{filename}", s.artwork)
			r.Head("/media/artworks/{filename}", s.artwork)
			r.Get("/auth/me", s.orgMe)
			r.Post("/auth/logout", s.logoutOrg)
			r.Get("/dashboard", s.orgDashboard)
			r.With(s.requireOrgPermission("members.read")).Get("/members", s.orgMembers)
			r.Post("/members", s.orgCreateMember)
			r.Post("/members/import", s.orgImportMembers)
			r.Patch("/members/{memberID}/status", s.orgUpdateMemberStatus)
			r.Patch("/members/{memberID}/guardian", s.orgUpdateMemberGuardian)
			r.With(s.requireOrgPermission("classes.read")).Get("/classes", s.orgClasses)
			r.Post("/classes", s.orgCreateClass)
			r.With(s.requireOrgPermission("courses.read")).Get("/courses", s.orgCourses)
			r.Post("/courses", s.orgUpsertCourseCommand)
			r.Patch("/courses/{courseID}", s.orgUpsertCourseCommand)
			r.With(s.requireOrgPermission("courses.read")).Get("/curriculum-commands/{requestKey}", s.orgCurriculumCommandResult)
			r.With(s.requireOrgPermission("courses.read")).Get("/templates", s.orgTemplates)
			r.Post("/templates", s.orgUpsertTemplateCommand)
			r.Patch("/templates/{templateID}", s.orgUpsertTemplateCommand)
			r.Post("/templates/{templateID}/use", s.orgUseTemplateCommand)
			r.With(s.requireOrgPermission("classes.read")).Get("/assignments", s.orgAssignments)
			r.Post("/assignments", s.orgCreateAssignment)
			r.Get("/assignments/{assignmentID}/submissions", s.orgAssignmentSubmissions)
			r.Post("/submissions/{submissionID}/review", s.orgReviewAssignmentSubmission)
			r.With(s.requireOrgPermission("works.read")).Get("/works", s.orgWorks)
			r.Get("/works/{workID}/preview", s.orgWorkPreview)
			r.With(s.requireOrgPermission("works.read")).Get("/exhibitions", s.orgExhibitions)
			r.Post("/exhibitions", s.orgUpsertExhibitionCommand)
			r.Patch("/exhibitions/{exhibitionID}", s.orgUpsertExhibitionCommand)
			r.Delete("/exhibitions/{exhibitionID}", s.orgDeleteExhibitionCommand)
			r.With(s.requireOrgPermission("works.write")).Get("/exhibition-commands/{requestKey}", s.orgExhibitionCommandResult)
			r.With(s.requireOrgPermission("works.read")).Get("/assets", s.orgAssets)
			r.With(s.requireOrgPermission("works.read")).Get("/works/featured", s.orgFeaturedWorks)
			r.Post("/works/{workID}/feature", s.orgFeatureWork)
			r.Delete("/works/{workID}/feature", s.orgUnfeatureWork)
			r.With(s.requireOrgPermission("quota.read")).Get("/quota", s.orgQuota)
			r.Post("/quota/allocate", s.orgAllocatePointsCommand)
			r.With(s.requireOrgPermission("quota.write")).Get("/quota/commands/{requestKey}", s.orgQuotaCommandResult)
			r.Patch("/settings", s.orgUpdateSettings)
			r.With(s.requireOrgPermission("audit.read")).Get("/audit", s.orgAudit)
			r.Get("/operations/{requestKey}", s.orgOperation)
			r.Get("/member-commands/{requestKey}", s.orgMemberCommandResult)
			r.Get("/learning/export", s.orgLearningExport)
		})
	})

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, apperr.NotFound("接口不存在"))
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, apperr.New(http.StatusMethodNotAllowed, 1008, "请求方法不被允许"))
	})

	logger.Debug("http router configured")
	return router
}

func (s *server) root(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, map[string]string{
		"service": "starpage-api",
		"docs":    "/api/v1/healthz",
		"openapi": "/api/openapi.yaml",
	})
}

func (s *server) publicConfig(w http.ResponseWriter, r *http.Request) {
	siteSettings, err := s.service.PublicSettingsContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{
		"environment": s.cfg.Environment,
		"features": map[string]bool{
			"mockPayments":  s.cfg.MockPaymentsEnabled(),
			"demoData":      true,
			"directUploads": strings.TrimSpace(s.cfg.ObjectStorageBrokerURL) != "",
			"wechatPay":     s.service.WeChatPayAvailable(),
		},
		"agreementVersion": "2026-01",
		"site":             siteSettings,
	})
}

func healthHandler(cfg config.Config, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, http.StatusOK, serviceInfo{
			Name:        name,
			Status:      "ok",
			Environment: cfg.Environment,
			Version:     version.Version,
			Time:        time.Now().UTC().Format(time.RFC3339),
		})
	}
}

func (s *server) rateLimited(limit int, window time.Duration, prefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := prefix + ":" + clientIP(r)
			if !s.limiter.allow(key, limit, window) {
				writeError(w, r, apperr.TooManyRequests("请求过于频繁，请稍后再试"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// rateLimitedActor buckets by the authenticated user, falling back to IP for
// routes that may be accessed anonymously. It must run after requireUser or
// optionalUser so a shared NAT address does not couple unrelated accounts.
func (s *server) rateLimitedActor(limit int, window time.Duration, prefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := actorFrom(r)
			key := prefix + ":user:" + firstNonEmptyString(actor.UserID, clientIP(r))
			if !s.limiter.allow(key, limit, window) {
				writeError(w, r, apperr.TooManyRequests("请求过于频繁，请稍后再试"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
