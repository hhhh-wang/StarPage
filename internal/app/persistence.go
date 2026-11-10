package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/print"
	"github.com/hhhh-wang/starpage/internal/video"
)

const applicationStateVersion = 1

type persistedAsset struct {
	Asset      media.Asset `json:"asset"`
	StorageKey string      `json:"storageKey"`
}

type persistedArtwork struct {
	ID        string    `json:"id"`
	MimeType  string    `json:"mimeType"`
	CreatedAt time.Time `json:"createdAt"`
}

type persistedState struct {
	SchemaVersion int       `json:"schemaVersion"`
	SavedAt       time.Time `json:"savedAt"`

	Users                 map[string]*identity.User              `json:"users"`
	UserCredentials       map[string]credential                  `json:"userCredentials"`
	Notifications         map[string]*identity.Notification      `json:"notifications"`
	Broadcasts            []*NotificationBroadcast               `json:"broadcasts"`
	NotificationTemplates map[string]*NotificationTemplate       `json:"notificationTemplates"`
	PaymentEvents         map[string]bool                        `json:"paymentEvents"`
	Settings              *SiteSettings                          `json:"settings"`
	RevokedTokens         map[string]time.Time                   `json:"revokedTokens"`
	SessionsByID          map[string]*identity.SessionRecord     `json:"sessionsById"`
	Admins                map[string]*identity.Admin             `json:"admins"`
	AdminCredentials      map[string]credential                  `json:"adminCredentials"`
	LoginFailures         map[string]loginFailure                `json:"loginFailures"`
	Organizations         map[string]*identity.Organization      `json:"organizations"`
	OrgAdmins             map[string]*identity.OrgAdmin          `json:"orgAdmins"`
	OrgCredentials        map[string]credential                  `json:"orgCredentials"`
	OrgMembers            map[string]*identity.OrgMember         `json:"orgMembers"`
	DeletionRequests      map[string]*identity.DeletionRequest   `json:"deletionRequests"`
	GuardianConsents      map[string][]*identity.GuardianConsent `json:"guardianConsents"`

	Works             map[string]*content.Work               `json:"works"`
	Books             map[string]*content.Book               `json:"books"`
	Characters        map[string]*content.LibraryCharacter   `json:"characters"`
	CharacterVersions map[string][]*content.CharacterVersion `json:"characterVersions"`
	Series            map[string]*content.Series             `json:"series"`
	Documents         map[string]*editor.Document            `json:"documents"`
	Revisions         map[string][]*editor.Revision          `json:"revisions"`
	Publications      map[string]*editor.Publication         `json:"publications"`
	Videos            map[string]*video.Project              `json:"videos"`
	VideoExports      map[string][]time.Time                 `json:"videoExports"`
	CardThemes        map[string]*cards.Theme                `json:"cardThemes"`
	CardThemeVersions map[string][]*cards.ThemeVersion       `json:"cardThemeVersions"`
	CardSets          map[string]*cards.Set                  `json:"cardSets"`
	CardsByID         map[string]*cards.Card                 `json:"cardsById"`
	Notaries          map[string]*notary.Record              `json:"notaries"`
	Voices            map[string]VoiceOption                 `json:"voices"`
	Music             map[string]MusicOption                 `json:"music"`
	Styles            map[string]StyleOption                 `json:"styles"`
	DailyGrants       map[string]time.Time                   `json:"dailyGrants"`
	PrintProducts     map[string]*print.Product              `json:"printProducts"`
	Addresses         map[string]*print.Address              `json:"addresses"`
	PrintOrders       map[string]*print.Order                `json:"printOrders"`

	JobsByID    map[string]*ai.Job           `json:"jobsById"`
	Providers   map[string]*ai.Provider      `json:"providers"`
	Models      map[string]*ai.ModelInfo     `json:"models"`
	Tools       map[string]ai.ToolDefinition `json:"tools"`
	Presets     map[string]*ai.Preset        `json:"presets"`
	JobCanceled map[string]bool              `json:"jobCanceled"`

	Accounts          map[string]*billing.Account      `json:"accounts"`
	Ledger            []*billing.LedgerEntry           `json:"ledger"`
	Plans             map[string]*billing.Plan         `json:"plans"`
	Pricing           map[string]billing.PricingRule   `json:"pricing"`
	PricingVersions   []*billing.PricingVersion        `json:"pricingVersions"`
	Subscriptions     map[string]*billing.Subscription `json:"subscriptions"`
	Orders            map[string]*billing.Order        `json:"orders"`
	Invoices          map[string]*billing.Invoice      `json:"invoices"`
	Invites           map[string]*billing.Invite       `json:"invites"`
	Coupons           map[string]*billing.Coupon       `json:"coupons"`
	CouponRedemptions []*billing.CouponRedemption      `json:"couponRedemptions"`
	Channels          map[string]*billing.Channel      `json:"channels"`

	Likes           map[string]map[string]time.Time        `json:"likes"`
	Favorites       map[string]map[string]time.Time        `json:"favorites"`
	AssetFavorites  map[string]map[string]time.Time        `json:"assetFavorites"`
	Reports         map[string]*community.Report           `json:"reports"`
	Comments        map[string][]*community.Comment        `json:"comments"`
	ReadingProgress map[string]map[string]*ReadingProgress `json:"readingProgress"`

	Articles            map[string]*cms.Article            `json:"articles"`
	Banners             map[string]*cms.Banner             `json:"banners"`
	Topics              map[string]*cms.Topic              `json:"topics"`
	Activities          map[string]*cms.Activity           `json:"activities"`
	Signups             map[string]*cms.ActivitySignup     `json:"signups"`
	ActivitySubmissions map[string]*cms.ActivitySubmission `json:"activitySubmissions"`
	FAQs                map[string]*cms.FAQ                `json:"faqs"`
	Notices             map[string]*cms.Notice             `json:"notices"`
	Feedbacks           map[string]*cms.Feedback           `json:"feedbacks"`

	Assets    map[string]persistedAsset   `json:"assets"`
	Artifacts map[string]media.Artifact   `json:"artifacts"`
	Artworks  map[string]persistedArtwork `json:"artworks"`

	Reviews      map[string]*admin.ReviewItem     `json:"reviews"`
	Moderation   map[string]*admin.ModerationItem `json:"moderation"`
	Audits       []*admin.AuditLog                `json:"audits"`
	UserEvents   []*admin.UserEvent               `json:"userEvents"`
	Tags         map[string]*admin.TagDefinition  `json:"tags"`
	FeatureFlags map[string]*admin.FeatureFlag    `json:"featureFlags"`
	ExportJobs   map[string]*admin.ExportJob      `json:"exportJobs"`

	Courses               map[string]*education.Course               `json:"courses"`
	OrgTemplates          map[string]*education.OrgTemplate          `json:"orgTemplates"`
	Classes               map[string]*education.ClassGroup           `json:"classes"`
	Assignments           map[string]*education.Assignment           `json:"assignments"`
	AssignmentSubmissions map[string]*education.AssignmentSubmission `json:"assignmentSubmissions"`
	OrgFeaturedWorks      map[string]*education.OrgFeaturedWork      `json:"orgFeaturedWorks"`
	OrgExhibitions        map[string]*education.OrgExhibition        `json:"orgExhibitions"`
	Consultations         map[string]*education.Consultation         `json:"consultations"`
	CourseLessonProgress  map[string]map[string]map[string]time.Time `json:"courseLessonProgress"`
}

// Open creates a service and requires configured persistence to load correctly.
// API processes should use Open so a broken database never silently falls back
// to a process-local demo state.
func Open(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Service, error) {
	service := newService(cfg, logger)
	if err := service.bootstrap(ctx, true); err != nil {
		service.cancel()
		return nil, err
	}
	return service, nil
}

// New keeps the lightweight constructor used by tests and embedders. When a
// database URL is supplied and unavailable it logs the failure and keeps the
// in-memory demo usable; production entrypoints use Open instead.
func New(cfg config.Config, logger *slog.Logger) *Service {
	service := newService(cfg, logger)
	if err := service.bootstrap(context.Background(), false); err != nil {
		logger.Error("application state bootstrap failed", "error", err)
	}
	return service
}

func (s *Service) bootstrap(ctx context.Context, strict bool) error {
	if strings.TrimSpace(s.cfg.DatabaseURL) == "" {
		s.seed()
		s.startRuntime()
		return nil
	}

	store, err := database.OpenStateStore(ctx, s.cfg.DatabaseURL, s.cfg.DatabaseSchema)
	if err != nil {
		return s.bootstrapFallback(strict, fmt.Errorf("open database: %w", err))
	}
	s.stateStore = store

	version, payload, err := store.Load(ctx)
	if err != nil {
		return s.bootstrapFallback(strict, err)
	}
	if len(payload) == 0 {
		s.seed()
		if err := s.persist(ctx, true); err != nil {
			return s.bootstrapFallbackAfterSeed(strict, err)
		}
		s.startRuntime()
		s.logger.Info("application state initialized", "schemaVersion", applicationStateVersion)
		return nil
	}
	if version > applicationStateVersion {
		return s.bootstrapFallback(strict, fmt.Errorf("application state schema %d is newer than supported %d", version, applicationStateVersion))
	}
	var state persistedState
	if err := json.Unmarshal(payload, &state); err != nil {
		return s.bootstrapFallback(strict, fmt.Errorf("decode application state: %w", err))
	}
	if err := s.applyPersistedState(state); err != nil {
		return s.bootstrapFallback(strict, err)
	}
	if len(state.CardThemes) == 0 || len(state.PrintProducts) == 0 {
		s.MarkDirty()
	}
	s.startRuntime()
	s.logger.Info("application state restored", "schemaVersion", state.SchemaVersion, "savedAt", state.SavedAt)
	return nil
}

func (s *Service) bootstrapFallback(strict bool, cause error) error {
	if s.stateStore != nil {
		s.stateStore.Close()
		s.stateStore = nil
	}
	if strict {
		return cause
	}
	s.logger.Warn("database persistence unavailable; using in-memory state", "error", cause)
	s.seed()
	s.startRuntime()
	return nil
}

func (s *Service) bootstrapFallbackAfterSeed(strict bool, cause error) error {
	if s.stateStore != nil {
		s.stateStore.Close()
		s.stateStore = nil
	}
	if strict {
		return cause
	}
	s.logger.Warn("initial application state save failed; using in-memory state", "error", cause)
	s.startRuntime()
	return nil
}

func (s *Service) startRuntime() {
	s.mu.Lock()
	if s.runtime {
		s.mu.Unlock()
		return
	}
	s.runtime = true
	s.mu.Unlock()

	if !s.cfg.ExternalWorker {
		for i := 0; i < 3; i++ {
			s.background.Add(1)
			go s.worker()
		}
	}
	s.background.Add(1)
	go s.deletionLoop()
	s.background.Add(1)
	go s.schedulerLoop()
	s.background.Add(1)
	go s.externalNotificationLoop()
	if s.stateStore != nil {
		s.background.Add(1)
		go s.persistenceLoop()
	}
}

// schedulerLoop publishes due CMS articles every 30 seconds, independent of the
// persistence tick so a slow database cannot delay scheduled releases.
func (s *Service) schedulerLoop() {
	defer s.background.Done()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			if published := s.publishScheduledArticles(now.UTC()); published > 0 {
				s.logger.Info("scheduled articles published", "count", published)
			}
			if delivered := s.runScheduledBroadcasts(now.UTC()); delivered > 0 {
				s.logger.Info("scheduled notifications delivered", "count", delivered)
			}
			if expired := s.expirePointLots(now.UTC()); expired > 0 {
				s.logger.Info("expired point lots reclaimed", "points", expired)
			}
		}
	}
}

func (s *Service) persistenceLoop() {
	defer s.background.Done()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := s.persist(ctx, false); err != nil {
				s.logger.Error("periodic application state save failed", "error", err)
			}
			cancel()
		}
	}
}

// MarkDirty records that a mutation must be flushed. HTTP writes call it after
// the handler completes; background workers call it at each durable state step.
func (s *Service) MarkDirty() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markDirtyLocked()
}

func (s *Service) markDirtyLocked() {
	s.dirty = true
	s.stateRev++
}

// Persist writes the current state when there are pending mutations.
func (s *Service) Persist(ctx context.Context) error {
	return s.persist(ctx, false)
}

func (s *Service) persist(ctx context.Context, force bool) error {
	if s.stateStore == nil {
		return nil
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()

	s.mu.RLock()
	if !force && !s.dirty {
		s.mu.RUnlock()
		return nil
	}
	state, artworkBodies, artifactBodies := s.snapshotLocked()
	payload, err := json.Marshal(state)
	revision := s.stateRev
	s.mu.RUnlock()

	if err != nil {
		return fmt.Errorf("encode application state: %w", err)
	}
	if err := s.writeStateBodies(artworkBodies, artifactBodies); err != nil {
		return err
	}
	if err := s.stateStore.Save(ctx, applicationStateVersion, payload); err != nil {
		return err
	}

	s.mu.Lock()
	if s.stateRev == revision {
		s.dirty = false
	}
	s.mu.Unlock()
	return nil
}

func (s *Service) snapshotLocked() (persistedState, map[string][]byte, map[string][]byte) {
	assets := make(map[string]persistedAsset, len(s.assets))
	for id, asset := range s.assets {
		assets[id] = persistedAsset{Asset: copyValue(*asset), StorageKey: asset.StorageKey}
	}
	artifacts := make(map[string]media.Artifact, len(s.artifacts))
	artifactBodies := make(map[string][]byte, len(s.artifacts))
	for id, artifact := range s.artifacts {
		artifacts[id] = copyValue(artifact.Artifact)
		artifactBodies[id] = append([]byte(nil), artifact.Body...)
	}
	artworks := make(map[string]persistedArtwork, len(s.artworks))
	artworkBodies := make(map[string][]byte, len(s.artworks))
	for id, artwork := range s.artworks {
		artworks[id] = persistedArtwork{
			ID:        artwork.ID,
			MimeType:  artwork.MimeType,
			CreatedAt: artwork.CreatedAt,
		}
		artworkBodies[id] = append([]byte(nil), artwork.Body...)
	}
	return persistedState{
		SchemaVersion:         applicationStateVersion,
		SavedAt:               time.Now().UTC(),
		Users:                 s.users,
		UserCredentials:       s.userCredentials,
		Notifications:         s.notifications,
		Broadcasts:            s.broadcasts,
		NotificationTemplates: s.notificationTemplates,
		PaymentEvents:         s.paymentEvents,
		Settings:              s.settings,
		RevokedTokens:         s.revokedTokens,
		SessionsByID:          s.sessionsByID,
		Admins:                s.admins,
		AdminCredentials:      s.adminCredentials,
		LoginFailures:         s.loginFailures,
		Organizations:         s.organizations,
		OrgAdmins:             s.orgAdmins,
		OrgCredentials:        s.orgCredentials,
		OrgMembers:            s.orgMembers,
		DeletionRequests:      s.deletionRequests,
		GuardianConsents:      s.guardianConsents,
		Works:                 s.works,
		Books:                 s.books,
		Characters:            s.characters,
		CharacterVersions:     s.characterVersions,
		Series:                s.series,
		Documents:             s.documents,
		Revisions:             s.revisions,
		Publications:          s.publications,
		Videos:                s.videos,
		VideoExports:          s.videoExports,
		CardThemes:            s.cardThemes,
		CardThemeVersions:     s.cardThemeVersions,
		CardSets:              s.cardSets,
		CardsByID:             s.cardsByID,
		Notaries:              s.notaries,
		Voices:                s.voices,
		Music:                 s.music,
		Styles:                s.styles,
		DailyGrants:           s.dailyGrants,
		PrintProducts:         s.printProducts,
		Addresses:             s.addresses,
		PrintOrders:           s.printOrders,
		JobsByID:              s.jobsByID,
		Providers:             s.providers,
		Models:                s.models,
		Tools:                 s.tools,
		Presets:               s.presets,
		JobCanceled:           s.jobCanceled,
		Accounts:              s.accounts,
		Ledger:                s.ledger,
		Plans:                 s.plans,
		Pricing:               s.pricing,
		PricingVersions:       s.pricingVersions,
		Subscriptions:         s.subscriptions,
		Orders:                s.orders,
		Invoices:              s.invoices,
		Invites:               s.invites,
		Coupons:               s.coupons,
		CouponRedemptions:     s.couponRedemptions,
		Channels:              s.channels,
		Likes:                 s.likes,
		Favorites:             s.favorites,
		AssetFavorites:        s.assetFavorites,
		Reports:               s.reports,
		Comments:              s.comments,
		ReadingProgress:       s.readingProgress,
		Articles:              s.articles,
		Banners:               s.banners,
		Topics:                s.topics,
		Activities:            s.activities,
		Signups:               s.signups,
		ActivitySubmissions:   s.activitySubmissions,
		FAQs:                  s.faqs,
		Notices:               s.notices,
		Feedbacks:             s.feedbacks,
		Assets:                assets,
		Artifacts:             artifacts,
		Artworks:              artworks,
		Reviews:               s.reviews,
		Moderation:            s.moderation,
		Audits:                s.audits,
		UserEvents:            s.userEvents,
		Tags:                  s.tags,
		FeatureFlags:          s.featureFlags,
		ExportJobs:            s.exportJobs,
		Courses:               s.courses,
		OrgTemplates:          s.orgTemplates,
		Classes:               s.classes,
		Assignments:           s.assignments,
		AssignmentSubmissions: s.assignmentSubmissions,
		OrgFeaturedWorks:      s.orgFeaturedWorks,
		OrgExhibitions:        s.orgExhibitions,
		Consultations:         s.consultations,
		CourseLessonProgress:  s.courseLessonProgress,
	}, artworkBodies, artifactBodies
}

func (s *Service) applyPersistedState(state persistedState) error {
	if state.SchemaVersion <= 0 {
		return errors.New("application state schema version is missing")
	}
	if state.SchemaVersion > applicationStateVersion {
		return fmt.Errorf("application state schema %d is newer than supported %d", state.SchemaVersion, applicationStateVersion)
	}

	s.users = ensureMap(state.Users)
	s.userCredentials = ensureMap(state.UserCredentials)
	s.notifications = ensureMap(state.Notifications)
	s.broadcasts = state.Broadcasts
	s.notificationTemplates = ensureMap(state.NotificationTemplates)
	s.paymentEvents = ensureMap(state.PaymentEvents)
	if state.Settings != nil {
		s.settings = state.Settings
	}
	s.revokedTokens = ensureMap(state.RevokedTokens)
	s.sessionsByID = ensureMap(state.SessionsByID)
	s.admins = ensureMap(state.Admins)
	s.adminCredentials = ensureMap(state.AdminCredentials)
	s.loginFailures = ensureMap(state.LoginFailures)
	s.organizations = ensureMap(state.Organizations)
	s.orgAdmins = ensureMap(state.OrgAdmins)
	s.orgCredentials = ensureMap(state.OrgCredentials)
	s.orgMembers = ensureMap(state.OrgMembers)
	s.deletionRequests = ensureMap(state.DeletionRequests)
	s.guardianConsents = ensureMap(state.GuardianConsents)
	s.works = ensureMap(state.Works)
	s.books = ensureMap(state.Books)
	s.characters = ensureMap(state.Characters)
	s.characterVersions = ensureMap(state.CharacterVersions)
	s.series = ensureMap(state.Series)
	s.documents = ensureMap(state.Documents)
	s.revisions = ensureMap(state.Revisions)
	for workID, revisions := range s.revisions {
		if revisions == nil {
			s.revisions[workID] = []*editor.Revision{}
		}
	}
	s.publications = ensureMap(state.Publications)
	s.videos = ensureMap(state.Videos)
	s.videoExports = ensureMap(state.VideoExports)
	s.cardThemes = ensureMap(state.CardThemes)
	s.cardThemeVersions = ensureMap(state.CardThemeVersions)
	for id, theme := range s.cardThemes {
		if theme.Version <= 0 {
			theme.Version = 1
			theme.Enabled = true
		}
		if theme.CreatedAt.IsZero() {
			theme.CreatedAt = time.Now().UTC()
		}
		if theme.UpdatedAt.IsZero() {
			theme.UpdatedAt = theme.CreatedAt
		}
		s.cardThemes[id] = theme
	}
	s.cardSets = ensureMap(state.CardSets)
	s.cardsByID = ensureMap(state.CardsByID)
	s.notaries = ensureMap(state.Notaries)
	s.voices = ensureMap(state.Voices)
	s.music = ensureMap(state.Music)
	s.styles = ensureMap(state.Styles)
	s.dailyGrants = ensureMap(state.DailyGrants)
	s.printProducts = ensureMap(state.PrintProducts)
	s.addresses = ensureMap(state.Addresses)
	s.printOrders = ensureMap(state.PrintOrders)
	if len(s.printProducts) == 0 {
		s.seedPrintProducts()
	}
	if len(s.cardThemes) == 0 {
		s.seedCardThemes()
	}
	if len(s.voices) == 0 || len(s.music) == 0 || len(s.styles) == 0 {
		s.seedCreativeCatalog()
	}
	s.jobsByID = ensureMap(state.JobsByID)
	s.providers = ensureMap(state.Providers)
	s.models = ensureMap(state.Models)
	s.tools = ensureMap(state.Tools)
	s.presets = ensureMap(state.Presets)
	s.jobCanceled = ensureMap(state.JobCanceled)
	s.accounts = ensureMap(state.Accounts)
	s.ledger = append([]*billing.LedgerEntry(nil), state.Ledger...)
	s.plans = ensureMap(state.Plans)
	s.pricing = ensureMap(state.Pricing)
	s.pricingVersions = append([]*billing.PricingVersion(nil), state.PricingVersions...)
	s.subscriptions = ensureMap(state.Subscriptions)
	s.orders = ensureMap(state.Orders)
	s.invoices = ensureMap(state.Invoices)
	s.invites = ensureMap(state.Invites)
	s.coupons = ensureMap(state.Coupons)
	s.couponRedemptions = append([]*billing.CouponRedemption(nil), state.CouponRedemptions...)
	s.channels = ensureMap(state.Channels)
	s.likes = ensureMap(state.Likes)
	s.favorites = ensureMap(state.Favorites)
	s.assetFavorites = ensureMap(state.AssetFavorites)
	s.reports = ensureMap(state.Reports)
	s.comments = ensureMap(state.Comments)
	s.readingProgress = ensureMap(state.ReadingProgress)
	for publicationID, comments := range s.comments {
		if comments == nil {
			s.comments[publicationID] = []*community.Comment{}
		}
	}
	s.articles = ensureMap(state.Articles)
	s.banners = ensureMap(state.Banners)
	s.topics = ensureMap(state.Topics)
	s.activities = ensureMap(state.Activities)
	s.signups = ensureMap(state.Signups)
	s.activitySubmissions = ensureMap(state.ActivitySubmissions)
	s.faqs = ensureMap(state.FAQs)
	s.notices = ensureMap(state.Notices)
	s.feedbacks = ensureMap(state.Feedbacks)
	s.assets = make(map[string]*media.Asset, len(state.Assets))
	for id, asset := range state.Assets {
		value := copyValue(asset.Asset)
		value.StorageKey = asset.StorageKey
		s.assets[id] = &value
	}
	s.artifacts = make(map[string]*artifactRecord, len(state.Artifacts))
	for id, artifact := range state.Artifacts {
		if artifact.ExpiresAt.Before(time.Now().UTC()) {
			continue
		}
		body, err := os.ReadFile(s.stateBodyPath("artifacts", id, ".bin"))
		if err != nil {
			s.logger.Warn("artifact body missing during state restore", "artifactId", id, "error", err)
			continue
		}
		value := copyValue(artifact)
		s.artifacts[id] = &artifactRecord{Artifact: value, Body: body}
	}
	s.artworks = make(map[string]*generatedArtwork, len(state.Artworks))
	for id, artwork := range state.Artworks {
		body, err := os.ReadFile(s.stateBodyPath("artworks", id, ".svg"))
		if err != nil {
			s.logger.Warn("artwork body missing during state restore", "artworkId", id, "error", err)
			continue
		}
		s.artworks[id] = &generatedArtwork{
			ID:        artwork.ID,
			MimeType:  artwork.MimeType,
			Body:      body,
			CreatedAt: artwork.CreatedAt,
		}
	}
	s.reviews = ensureMap(state.Reviews)
	s.moderation = ensureMap(state.Moderation)
	s.audits = append([]*admin.AuditLog(nil), state.Audits...)
	s.userEvents = append([]*admin.UserEvent(nil), state.UserEvents...)
	s.tags = ensureMap(state.Tags)
	s.featureFlags = ensureMap(state.FeatureFlags)
	s.exportJobs = ensureMap(state.ExportJobs)
	s.courses = ensureMap(state.Courses)
	s.orgTemplates = ensureMap(state.OrgTemplates)
	s.classes = ensureMap(state.Classes)
	s.assignments = ensureMap(state.Assignments)
	s.assignmentSubmissions = ensureMap(state.AssignmentSubmissions)
	s.orgFeaturedWorks = ensureMap(state.OrgFeaturedWorks)
	s.orgExhibitions = ensureMap(state.OrgExhibitions)
	s.consultations = ensureMap(state.Consultations)
	s.courseLessonProgress = ensureMap(state.CourseLessonProgress)
	s.dirty = false
	s.stateRev = 0
	return nil
}

func (s *Service) writeStateBodies(artworks, artifacts map[string][]byte) error {
	dir := filepath.Join(s.cfg.UploadDir, "state")
	if err := os.MkdirAll(filepath.Join(dir, "artworks"), 0o750); err != nil {
		return fmt.Errorf("create artwork state directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "artifacts"), 0o750); err != nil {
		return fmt.Errorf("create artifact state directory: %w", err)
	}
	for id, body := range artworks {
		if !safeStateFileID(id) {
			return fmt.Errorf("unsafe artwork id %q", id)
		}
		if err := writeFileAtomic(s.stateBodyPath("artworks", id, ".svg"), body); err != nil {
			return fmt.Errorf("save artwork %s: %w", id, err)
		}
	}
	for id, body := range artifacts {
		if !safeStateFileID(id) {
			return fmt.Errorf("unsafe artifact id %q", id)
		}
		if err := writeFileAtomic(s.stateBodyPath("artifacts", id, ".bin"), body); err != nil {
			return fmt.Errorf("save artifact %s: %w", id, err)
		}
	}
	return nil
}

func (s *Service) stateBodyPath(kind, id, extension string) string {
	return filepath.Join(s.cfg.UploadDir, "state", kind, id+extension)
}

func writeFileAtomic(path string, body []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".starpage-state-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer func() {
		_ = os.Remove(tempName)
	}()
	if err := temp.Chmod(0o640); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(body); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func safeStateFileID(id string) bool {
	return id != "" && id != "." && id != ".." && filepath.Base(id) == id && !strings.ContainsAny(id, `/\\`)
}

func ensureMap[K comparable, V any](value map[K]V) map[K]V {
	if value == nil {
		return map[K]V{}
	}
	return value
}
