package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/print"
	"github.com/hhhh-wang/starpage/internal/video"
)

const applicationStateVersion = 1

type snapshotStore interface {
	Save(context.Context, int, []byte) error
	Close()
}

type persistedAsset struct {
	Asset      media.Asset `json:"asset"`
	StorageKey string      `json:"storageKey"`
}

type persistedArtwork struct {
	ID             string    `json:"id"`
	OwnerID        string    `json:"ownerId,omitempty"`
	OrganizationID string    `json:"organizationId,omitempty"`
	URL            string    `json:"url,omitempty"`
	Hash           string    `json:"hash,omitempty"`
	Size           int64     `json:"size,omitempty"`
	MimeType       string    `json:"mimeType"`
	CreatedAt      time.Time `json:"createdAt"`
}

type persistedUserSecurity struct {
	PasswordChangeRequired bool       `json:"passwordChangeRequired"`
	FailedLoginAttempts    int        `json:"failedLoginAttempts"`
	LockedUntil            *time.Time `json:"lockedUntil,omitempty"`
	DeletedAt              *time.Time `json:"deletedAt,omitempty"`
}

type persistedState struct {
	SchemaVersion int       `json:"schemaVersion"`
	SavedAt       time.Time `json:"savedAt"`

	Users                 map[string]*identity.User                     `json:"users"`
	UserSecurity          map[string]persistedUserSecurity              `json:"userSecurity,omitempty"`
	UserCredentials       map[string]credential                         `json:"userCredentials"`
	Notifications         map[string]*identity.Notification             `json:"notifications"`
	Broadcasts            []*NotificationBroadcast                      `json:"broadcasts"`
	NotificationTemplates map[string]*NotificationTemplate              `json:"notificationTemplates"`
	PaymentEvents         map[string]bool                               `json:"paymentEvents"`
	Settings              *SiteSettings                                 `json:"settings"`
	RevokedTokens         map[string]time.Time                          `json:"revokedTokens"`
	SessionsByID          map[string]*identity.SessionRecord            `json:"sessionsById"`
	Admins                map[string]*identity.Admin                    `json:"admins"`
	AdminCredentials      map[string]credential                         `json:"adminCredentials"`
	AdminMFAFactors       map[string]identity.AdminMFAFactor            `json:"adminMfaFactors,omitempty"`
	AdminMFAEnrollments   map[string]identity.AdminMFAEnrollment        `json:"adminMfaEnrollments,omitempty"`
	AdminAuthReceipts     map[string]identity.StoredAdminAuthentication `json:"adminAuthReceipts,omitempty"`
	AdminMFACommands      map[string]identity.AdminMFACommandReceipt    `json:"adminMfaCommands,omitempty"`
	AdminAccountCommands  map[string]identity.StoredAdminAccountCommand `json:"adminAccountCommands,omitempty"`
	LoginFailures         map[string]loginFailure                       `json:"loginFailures"`
	Organizations         map[string]*identity.Organization             `json:"organizations"`
	OrgAdmins             map[string]*identity.OrgAdmin                 `json:"orgAdmins"`
	OrgCredentials        map[string]credential                         `json:"orgCredentials"`
	OrgMembers            map[string]*identity.OrgMember                `json:"orgMembers"`
	DeletionRequests      map[string]*identity.DeletionRequest          `json:"deletionRequests"`
	GuardianConsents      map[string][]*identity.GuardianConsent        `json:"guardianConsents"`
	OutboundNotifications map[string]cms.OutboundNotification           `json:"outboundNotifications,omitempty"`
	OutboundDeliveryState map[string]cms.NotificationDeliveryState      `json:"outboundDeliveryState,omitempty"`

	Works               map[string]*content.Work                      `json:"works"`
	Books               map[string]*content.Book                      `json:"books"`
	Characters          map[string]*content.LibraryCharacter          `json:"characters"`
	CharacterVersions   map[string][]*content.CharacterVersion        `json:"characterVersions"`
	Series              map[string]*content.Series                    `json:"series"`
	Documents           map[string]*editor.Document                   `json:"documents"`
	ExportSources       map[string]editor.ExportSource                `json:"exportSources,omitempty"`
	Revisions           map[string][]*editor.Revision                 `json:"revisions"`
	EditorCommands      map[string]editor.StoredCommand               `json:"editorCommands,omitempty"`
	Publications        map[string]*editor.Publication                `json:"publications"`
	PublicationCommands map[string]community.StoredPublicationCommand `json:"publicationCommands,omitempty"`
	ModerationCommands  map[string]community.StoredModerationCommand  `json:"moderationCommands,omitempty"`
	ContentCommands     map[string]content.StoredCommand              `json:"contentCommands,omitempty"`
	Videos              map[string]*video.Project                     `json:"videos"`
	VideoExports        map[string][]time.Time                        `json:"videoExports"`
	VideoExportSources  map[string]video.ExportSource                 `json:"videoExportSources,omitempty"`
	VideoTickets        map[string]video.BrowserExport                `json:"videoTickets,omitempty"`
	CardThemes          map[string]*cards.Theme                       `json:"cardThemes"`
	CardThemeVersions   map[string][]*cards.ThemeVersion              `json:"cardThemeVersions"`
	CardSets            map[string]*cards.Set                         `json:"cardSets"`
	CardsByID           map[string]*cards.Card                        `json:"cardsById"`
	Notaries            map[string]*notary.Record                     `json:"notaries"`
	Voices              map[string]VoiceOption                        `json:"voices"`
	VoiceClones         map[string]*personalVoice                     `json:"voiceClones,omitempty"`
	Music               map[string]MusicOption                        `json:"music"`
	Styles              map[string]StyleOption                        `json:"styles"`
	DailyGrants         map[string]time.Time                          `json:"dailyGrants"`
	PrintProducts       map[string]*print.Product                     `json:"printProducts"`
	Addresses           map[string]*print.Address                     `json:"addresses"`
	PrintOrders         map[string]*print.Order                       `json:"printOrders"`

	JobsByID      map[string]*ai.Job           `json:"jobsById"`
	JobExecutions map[string]ai.Execution      `json:"jobExecutions,omitempty"`
	CircuitEpochs map[string]string            `json:"circuitEpochs,omitempty"`
	Providers     map[string]*ai.Provider      `json:"providers"`
	Models        map[string]*ai.ModelInfo     `json:"models"`
	Tools         map[string]ai.ToolDefinition `json:"tools"`
	Presets       map[string]*ai.Preset        `json:"presets"`
	JobCanceled   map[string]bool              `json:"jobCanceled"`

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

	Assets         map[string]persistedAsset   `json:"assets"`
	Artifacts      map[string]media.Artifact   `json:"artifacts"`
	ArtifactHashes map[string]string           `json:"artifactHashes,omitempty"`
	Artworks       map[string]persistedArtwork `json:"artworks"`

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
	OrgOperations         map[string]*orgadmin.StoredOperation       `json:"orgOperations"`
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
	if _, err := s.adminAuthenticationRuntime(); err != nil {
		return err
	}
	if s.cfg.BootstrapAdminPassword != "" {
		if err := identity.ValidateAdminPassword(s.cfg.BootstrapAdminPassword); err != nil {
			return errors.New("初始管理员密码配置必须符合管理员密码要求")
		}
	}
	if strings.TrimSpace(s.cfg.DatabaseURL) == "" {
		s.seed()
		if err := s.prepareAdminAuthentication(ctx); err != nil {
			return err
		}
		s.startRuntime()
		return nil
	}

	store, err := database.OpenStateStore(ctx, s.cfg.DatabaseURL, s.cfg.DatabaseSchema)
	if err != nil {
		return s.bootstrapFallback(strict, fmt.Errorf("open database: %w", err))
	}
	s.stateStore = store
	store.EnableWorkerQueue(true)
	s.workerStore = store
	s.documentStore = store
	s.contentStore = store
	s.adminContentStore = store
	s.adminDirectoryStore = store
	s.videoStore = store
	s.cardStore = store
	s.mediaStore = store
	s.mediaAccessStore = store
	s.notaryStore = store
	s.printStore = store
	s.artifactStore = store
	s.generationStore = store
	s.adminGenerationStore = store
	s.aiConfigurationStore = store
	s.billingStore = store
	s.identityStore = store
	s.commerceStore = store
	s.cmsStore = store
	s.communityStore = store
	s.educationStore = store
	s.outboxStore = store
	s.dispatchQueue = store
	s.operationsStore = store
	s.statisticsStore = store
	s.orgStatisticsStore = store
	s.orgLibraryStore = store
	s.notificationStore = store
	s.orgOperationStore = store

	version, payload, err := store.Load(ctx)
	if err != nil {
		return s.bootstrapFallback(strict, err)
	}
	if len(payload) == 0 {
		s.seed()
		if err := s.persist(ctx, true); err != nil {
			if errors.Is(err, database.ErrStateConflict) {
				loadedVersion, loadedPayload, loadErr := store.Load(ctx)
				if loadErr != nil || loadedVersion > applicationStateVersion || len(loadedPayload) == 0 {
					return s.bootstrapFallbackAfterSeed(strict, err)
				}
				var loadedState persistedState
				if err := json.Unmarshal(loadedPayload, &loadedState); err != nil {
					return s.bootstrapFallbackAfterSeed(strict, err)
				}
				if err := s.applyPersistedState(loadedState); err != nil {
					return s.bootstrapFallbackAfterSeed(strict, err)
				}
				s.stateConflict = false
				s.stateCommitUnconfirmed = false
				if err := store.InitializeEditorProjection(ctx, loadedVersion, loadedPayload); err != nil {
					return s.bootstrapFallbackAfterSeed(strict, err)
				}
				if err := s.prepareAdminAuthentication(ctx); err != nil {
					return s.bootstrapFallbackAfterSeed(strict, err)
				}
				s.startRuntime()
				return nil
			}
			return s.bootstrapFallbackAfterSeed(strict, err)
		}
		if err := s.prepareAdminAuthentication(ctx); err != nil {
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
	if err := store.InitializeEditorProjection(ctx, version, payload); err != nil {
		return s.bootstrapFallback(strict, fmt.Errorf("initialize editor repository: %w", err))
	}
	missing, err := store.MissingWorkerTasks(ctx, payload)
	if err != nil {
		return s.bootstrapFallback(strict, err)
	}
	if missing {
		s.MarkDirty()
	}
	if err := s.prepareAdminAuthentication(ctx); err != nil {
		return s.bootstrapFallback(strict, err)
	}
	s.startRuntime()
	s.logger.Info("application state restored", "schemaVersion", state.SchemaVersion, "savedAt", state.SavedAt)
	return nil
}

func (s *Service) bootstrapFallback(strict bool, cause error) error {
	if s.stateStore != nil {
		s.stateStore.Close()
		s.stateStore = nil
		s.documentStore = nil
		s.contentStore = nil
		s.adminContentStore = nil
		s.adminDirectoryStore = nil
		s.videoStore = nil
		s.cardStore = nil
		s.mediaStore = nil
		s.mediaAccessStore = nil
		s.notaryStore = nil
		s.printStore = nil
		s.artifactStore = nil
		s.generationStore = nil
		s.adminGenerationStore = nil
		s.aiConfigurationStore = nil
		s.billingStore = nil
		s.identityStore = nil
		s.commerceStore = nil
		s.cmsStore = nil
		s.communityStore = nil
		s.educationStore = nil
		s.outboxStore = nil
		s.dispatchQueue = nil
		s.operationsStore = nil
		s.statisticsStore = nil
		s.orgStatisticsStore = nil
		s.orgLibraryStore = nil
		s.notificationStore = nil
		s.orgOperationStore = nil
		s.workerStore = nil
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
		s.documentStore = nil
		s.contentStore = nil
		s.adminContentStore = nil
		s.adminDirectoryStore = nil
		s.videoStore = nil
		s.cardStore = nil
		s.mediaStore = nil
		s.mediaAccessStore = nil
		s.notaryStore = nil
		s.printStore = nil
		s.artifactStore = nil
		s.generationStore = nil
		s.adminGenerationStore = nil
		s.aiConfigurationStore = nil
		s.billingStore = nil
		s.identityStore = nil
		s.commerceStore = nil
		s.cmsStore = nil
		s.communityStore = nil
		s.educationStore = nil
		s.outboxStore = nil
		s.dispatchQueue = nil
		s.operationsStore = nil
		s.statisticsStore = nil
		s.orgStatisticsStore = nil
		s.orgLibraryStore = nil
		s.notificationStore = nil
		s.orgOperationStore = nil
		s.workerStore = nil
	}
	if strict {
		return cause
	}
	s.logger.Warn("initial application state save failed; using in-memory state", "error", cause)
	s.stateConflict = false
	s.stateCommitUnconfirmed = false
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
		if queue := s.workerStore; queue != nil {
			for i := 0; i < 3; i++ {
				s.background.Add(1)
				go s.persistentWorker(queue)
			}
		} else {
			for i := 0; i < 3; i++ {
				s.background.Add(1)
				go s.worker()
			}
		}
	}
	s.background.Add(1)
	go s.deletionLoop()
	s.background.Add(1)
	go s.schedulerLoop()
	if s.voiceGateway != nil {
		s.background.Add(1)
		go s.voiceRevokeLoop()
	}
	s.background.Add(1)
	go s.externalNotificationLoop()
	if s.dispatchQueue != nil {
		s.background.Add(1)
		go s.dispatchLoop(s.dispatchQueue)
	}
	if s.stateStore != nil {
		s.background.Add(1)
		go s.persistenceLoop()
	}
	if s.mediaStore != nil {
		s.background.Add(1)
		go s.assetCleanupLoop()
	}
	if _, ok := s.stateStore.(media.GeneratedFileRepository); ok {
		s.background.Add(1)
		go s.generatedFileCleanupLoop()
	}
}

// schedulerLoop commits scheduled content, notifications and billing periods every 30 seconds.
func (s *Service) schedulerLoop() {
	defer s.background.Done()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			var published, delivered int
			var expired int64
			if err := s.runBackgroundStateStep("scheduler", func() error {
				published = s.publishScheduledArticles(now.UTC())
				delivered = s.runScheduledBroadcasts(now.UTC())
				expired = s.expirePointLots(now.UTC())
				s.processMemberships(now.UTC())
				return nil
			}); err != nil {
				continue
			}
			if published > 0 {
				s.logger.Info("scheduled articles published", "count", published)
			}
			if delivered > 0 {
				s.logger.Info("scheduled notifications delivered", "count", delivered)
			}
			if expired > 0 {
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
			_ = s.runBackgroundStateStep("periodic persistence", func() error { return nil })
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
	if s.stateConflict || s.stateCommitUnconfirmed || s.pendingKnownRollback {
		s.mu.RUnlock()
		return apperr.CommitUnconfirmed()
	}
	if !force && !s.dirty {
		s.mu.RUnlock()
		return nil
	}
	state, artworkBodies, artifactBodies := s.snapshotLocked()
	payload, err := json.Marshal(state)
	revision := s.stateRev
	s.mu.RUnlock()

	if err != nil {
		s.markKnownStateRollback()
		return fmt.Errorf("encode application state: %w", err)
	}
	if err := s.writeStateBodies(ctx, artworkBodies, artifactBodies, state); err != nil {
		s.markKnownStateRollback()
		return err
	}
	if err := s.stateStore.Save(ctx, applicationStateVersion, payload); err != nil {
		var unknown *database.StateCommitUnconfirmedError
		if errors.Is(err, database.ErrStateConflict) || errors.As(err, &unknown) {
			s.mu.Lock()
			s.stateConflict = errors.Is(err, database.ErrStateConflict)
			s.stateCommitUnconfirmed = unknown != nil
			s.pendingState = append([]byte(nil), payload...)
			s.pendingKnownRollback = s.stateConflict
			s.mu.Unlock()
		} else {
			s.markKnownStateRollback()
		}
		return err
	}

	s.mu.Lock()
	s.confirmStateBodiesLocked(state, artworkBodies, artifactBodies)
	if s.stateRev == revision {
		s.dirty = false
	}
	s.mu.Unlock()
	return nil
}

func (s *Service) snapshotLocked() (persistedState, map[string][]byte, map[string][]byte) {
	artworks := make(map[string][]byte)
	artifacts := make(map[string][]byte)
	state := s.collectStateLocked(artworks, artifacts)
	return state, artworks, artifacts
}

// 媒体鉴权只需要元数据与引用关系，避免每读取一张图都复制整套故事和导出文件。
func (s *Service) mediaStateLocked() persistedState {
	return s.collectStateLocked(nil, nil)
}

func (s *Service) collectStateLocked(artworkBodies, artifactBodies map[string][]byte) persistedState {
	security := make(map[string]persistedUserSecurity, len(s.users))
	for id, user := range s.users {
		if user != nil {
			security[id] = persistedUserSecurity{PasswordChangeRequired: user.PasswordChangeRequired, FailedLoginAttempts: user.FailedLoginAttempts, LockedUntil: user.LockedUntil, DeletedAt: user.DeletedAt}
		}
	}
	assets := make(map[string]persistedAsset, len(s.assets))
	for id, asset := range s.assets {
		assets[id] = persistedAsset{Asset: copyValue(*asset), StorageKey: asset.StorageKey}
	}
	artifacts := make(map[string]media.Artifact, len(s.artifacts))
	artifactHashes := make(map[string]string, len(s.artifacts))
	for id, artifact := range s.artifacts {
		artifacts[id] = copyValue(artifact.Artifact)
		artifactHashes[id] = artifact.Hash
		if artifactBodies != nil && len(artifact.Body) > 0 {
			digest := sha256.Sum256(artifact.Body)
			artifactHashes[id] = hex.EncodeToString(digest[:])
			if artifact.committed != (committedBody{artifactHashes[id], artifact.OwnerID, artifact.URL}) {
				artifactBodies[id] = append([]byte(nil), artifact.Body...)
			}
		}
	}
	artworks := make(map[string]persistedArtwork, len(s.artworks))
	for id, artwork := range s.artworks {
		hash, size := artwork.Hash, artwork.Size
		if len(artwork.Body) > 0 && (artworkBodies != nil || hash == "") {
			digest := sha256.Sum256(artwork.Body)
			hash, size = hex.EncodeToString(digest[:]), int64(len(artwork.Body))
		}
		artworks[id] = persistedArtwork{
			ID:             artwork.ID,
			OwnerID:        artwork.OwnerID,
			OrganizationID: artwork.OrganizationID,
			URL:            s.generatedURL(id),
			Hash:           hash,
			Size:           size,
			MimeType:       artwork.MimeType,
			CreatedAt:      artwork.CreatedAt,
		}
		if artworkBodies != nil && len(artwork.Body) > 0 && artwork.committed != (committedBody{hash, artwork.OwnerID, artworks[id].URL}) {
			artworkBodies[id] = append([]byte(nil), artwork.Body...)
		}
	}
	return persistedState{
		SchemaVersion:         applicationStateVersion,
		SavedAt:               time.Now().UTC(),
		Users:                 s.users,
		UserSecurity:          security,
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
		AdminMFAFactors:       s.adminMFAFactors,
		AdminMFAEnrollments:   s.adminMFAEnrollments,
		AdminAuthReceipts:     s.adminAuthReceipts,
		AdminMFACommands:      s.adminMFACommands,
		AdminAccountCommands:  s.adminAccountCommands,
		LoginFailures:         s.loginFailures,
		Organizations:         s.organizations,
		OrgAdmins:             s.orgAdmins,
		OrgCredentials:        s.orgCredentials,
		OrgMembers:            s.orgMembers,
		DeletionRequests:      s.deletionRequests,
		GuardianConsents:      s.guardianConsents,
		OutboundNotifications: s.outboundNotifications,
		OutboundDeliveryState: s.outboundDeliveryState,
		Works:                 s.works,
		Books:                 s.books,
		Characters:            s.characters,
		CharacterVersions:     s.characterVersions,
		Series:                s.series,
		Documents:             s.documents,
		ExportSources:         s.exportSources,
		Revisions:             s.revisions,
		EditorCommands:        s.editorCommands,
		Publications:          s.publications,
		PublicationCommands:   s.publicationCommands,
		ModerationCommands:    s.moderationCommands,
		ContentCommands:       s.contentCommands,
		Videos:                s.videos,
		VideoExports:          s.videoExports,
		VideoExportSources:    s.videoExportSources,
		VideoTickets:          s.videoTickets,
		CardThemes:            s.cardThemes,
		CardThemeVersions:     s.cardThemeVersions,
		CardSets:              s.cardSets,
		CardsByID:             s.cardsByID,
		Notaries:              s.notaries,
		Voices:                s.voices,
		VoiceClones:           s.voiceClones,
		Music:                 s.music,
		Styles:                s.styles,
		DailyGrants:           s.dailyGrants,
		PrintProducts:         s.printProducts,
		Addresses:             s.addresses,
		PrintOrders:           s.printOrders,
		JobsByID:              s.jobsByID,
		JobExecutions:         s.jobExecutions,
		CircuitEpochs:         s.providerEpochs,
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
		ArtifactHashes:        artifactHashes,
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
		OrgOperations:         s.orgOperations,
		Consultations:         s.consultations,
		CourseLessonProgress:  s.courseLessonProgress,
	}
}

func (s *Service) applyPersistedState(state persistedState) error {
	return s.applyPersistedStateMode(state, true)
}

func (s *Service) applyPersistedStateMode(state persistedState, bootstrap bool) error {
	if state.SchemaVersion <= 0 {
		return errors.New("application state schema version is missing")
	}
	if state.SchemaVersion > applicationStateVersion {
		return fmt.Errorf("application state schema %d is newer than supported %d", state.SchemaVersion, applicationStateVersion)
	}

	s.users = ensureMap(state.Users)
	for id, security := range state.UserSecurity {
		if user := s.users[id]; user != nil {
			user.PasswordChangeRequired, user.FailedLoginAttempts = security.PasswordChangeRequired, security.FailedLoginAttempts
			user.LockedUntil, user.DeletedAt = security.LockedUntil, security.DeletedAt
		}
	}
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
	s.adminMFAFactors = ensureMap(state.AdminMFAFactors)
	s.adminMFAEnrollments = ensureMap(state.AdminMFAEnrollments)
	s.adminAuthReceipts = ensureMap(state.AdminAuthReceipts)
	s.adminMFACommands = ensureMap(state.AdminMFACommands)
	s.adminAccountCommands = ensureMap(state.AdminAccountCommands)
	s.loginFailures = ensureMap(state.LoginFailures)
	s.organizations = ensureMap(state.Organizations)
	s.orgAdmins = ensureMap(state.OrgAdmins)
	s.orgCredentials = ensureMap(state.OrgCredentials)
	s.orgMembers = ensureMap(state.OrgMembers)
	s.deletionRequests = ensureMap(state.DeletionRequests)
	s.guardianConsents = ensureMap(state.GuardianConsents)
	s.outboundNotifications = ensureMap(state.OutboundNotifications)
	s.outboundDeliveryState = ensureMap(state.OutboundDeliveryState)
	s.works = ensureMap(state.Works)
	s.books = ensureMap(state.Books)
	s.characters = ensureMap(state.Characters)
	s.characterVersions = ensureMap(state.CharacterVersions)
	s.series = ensureMap(state.Series)
	s.documents = ensureMap(state.Documents)
	s.exportSources = ensureMap(state.ExportSources)
	s.revisions = ensureMap(state.Revisions)
	s.editorCommands = ensureMap(state.EditorCommands)
	for workID, revisions := range s.revisions {
		if revisions == nil {
			s.revisions[workID] = []*editor.Revision{}
		}
	}
	s.publications = ensureMap(state.Publications)
	s.publicationCommands = ensureMap(state.PublicationCommands)
	s.moderationCommands = ensureMap(state.ModerationCommands)
	s.contentCommands = ensureMap(state.ContentCommands)
	s.videos = ensureMap(state.Videos)
	s.videoExports = ensureMap(state.VideoExports)
	s.videoExportSources = ensureMap(state.VideoExportSources)
	s.videoTickets = ensureMap(state.VideoTickets)
	s.cardThemes = ensureMap(state.CardThemes)
	s.cardThemeVersions = ensureMap(state.CardThemeVersions)
	for id, theme := range s.cardThemes {
		if !bootstrap {
			continue
		}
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
	s.voiceClones = ensureMap(state.VoiceClones)
	s.music = ensureMap(state.Music)
	s.styles = ensureMap(state.Styles)
	s.dailyGrants = ensureMap(state.DailyGrants)
	s.printProducts = ensureMap(state.PrintProducts)
	s.addresses = ensureMap(state.Addresses)
	s.printOrders = ensureMap(state.PrintOrders)
	s.jobsByID = ensureMap(state.JobsByID)
	s.jobExecutions = ensureMap(state.JobExecutions)
	s.providerEpochs = ensureMap(state.CircuitEpochs)
	s.providers = ensureMap(state.Providers)
	s.models = ensureMap(state.Models)
	s.tools = ensureMap(state.Tools)
	s.presets = ensureMap(state.Presets)
	s.jobCanceled = ensureMap(state.JobCanceled)
	s.accounts = ensureMap(state.Accounts)
	s.ledger = append([]*billing.LedgerEntry(nil), state.Ledger...)
	s.plans = ensureMap(state.Plans)
	for _, plan := range s.plans {
		if plan != nil && plan.MonthlyPoints == nil {
			points := plan.GrantPoints()
			plan.MonthlyPoints = &points
		}
	}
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
		body, err := os.ReadFile(s.stateBodyPath("artifacts", id, ".bin"))
		if err != nil {
			if bootstrap {
				s.logger.Warn("artifact body missing during state restore", "artifactId", id, "error", err)
			}
			body = nil
		}
		value := copyValue(artifact)
		s.artifacts[id] = &artifactRecord{Artifact: value, Body: body, Hash: state.ArtifactHashes[id],
			committed: committedBody{state.ArtifactHashes[id], artifact.OwnerID, artifact.URL}}
	}
	s.artworks = make(map[string]*generatedArtwork, len(state.Artworks))
	for id, artwork := range state.Artworks {
		body, err := os.ReadFile(s.stateBodyPath("artworks", id, ".svg"))
		if err != nil {
			if bootstrap {
				s.logger.Warn("artwork body missing during state restore", "artworkId", id, "error", err)
			}
			body = nil
		}
		s.artworks[id] = &generatedArtwork{
			committed:      committedBody{artwork.Hash, artwork.OwnerID, artwork.URL},
			ID:             artwork.ID,
			OwnerID:        artwork.OwnerID,
			OrganizationID: artwork.OrganizationID,
			Hash:           artwork.Hash,
			Size:           artwork.Size,
			MimeType:       artwork.MimeType,
			Body:           body,
			CreatedAt:      artwork.CreatedAt,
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
	s.orgOperations = ensureMap(state.OrgOperations)
	s.consultations = ensureMap(state.Consultations)
	s.courseLessonProgress = ensureMap(state.CourseLessonProgress)
	s.dirty = false
	s.stateRev = 0
	// 目录与旧存档共用 map。先还原历史画稿，再补充空目录并记录写回，以免预览引用被覆盖。
	if bootstrap {
		if len(s.printProducts) == 0 {
			s.seedPrintProducts()
			s.markDirtyLocked()
		}
		if len(s.cardThemes) == 0 {
			s.seedCardThemes()
			s.markDirtyLocked()
		}
		if len(s.voices) == 0 || len(s.music) == 0 || len(s.styles) == 0 {
			s.seedCreativeCatalog()
			s.markDirtyLocked()
		}
	}
	s.search.mu.Lock()
	s.search.works, s.search.publications = nil, nil
	s.search.mu.Unlock()
	return nil
}

// 只有状态事务成功后才能复用文件登记。回滚、同名内容变化或所有者补录仍需重新核对。
func (s *Service) confirmStateBodiesLocked(state persistedState, artworks, artifacts map[string][]byte) {
	for id := range artworks {
		if current := s.artworks[id]; current != nil {
			saved := state.Artworks[id]
			current.committed = committedBody{saved.Hash, saved.OwnerID, saved.URL}
		}
	}
	for id := range artifacts {
		if current := s.artifacts[id]; current != nil {
			saved := state.Artifacts[id]
			current.committed = committedBody{state.ArtifactHashes[id], saved.OwnerID, saved.URL}
		}
	}
}

func (s *Service) writeStateBodies(ctx context.Context, artworks, artifacts map[string][]byte, state persistedState) error {
	for id, body := range artworks {
		if !safeStateFileID(id) {
			return fmt.Errorf("unsafe artwork id %q", id)
		}
		key := filepath.ToSlash(filepath.Join("state", "artworks", id+".svg"))
		record := media.GeneratedFile{StorageKey: key, Kind: "artwork", ResourceID: id, OwnerID: state.Artworks[id].OwnerID, URL: state.Artworks[id].URL, Hash: state.Artworks[id].Hash, Size: int64(len(body))}
		if err := s.writeGeneratedFile(ctx, record, s.stateBodyPath("artworks", id, ".svg"), body); err != nil {
			return fmt.Errorf("save artwork %s: %w", id, err)
		}
	}
	for id, body := range artifacts {
		if !safeStateFileID(id) {
			return fmt.Errorf("unsafe artifact id %q", id)
		}
		key := filepath.ToSlash(filepath.Join("state", "artifacts", id+".bin"))
		record := media.GeneratedFile{StorageKey: key, Kind: "artifact", ResourceID: id, OwnerID: state.Artifacts[id].OwnerID, URL: state.Artifacts[id].URL, Hash: state.ArtifactHashes[id], Size: int64(len(body))}
		if err := s.writeGeneratedFile(ctx, record, s.stateBodyPath("artifacts", id, ".bin"), body); err != nil {
			return fmt.Errorf("save artifact %s: %w", id, err)
		}
	}
	return nil
}

func (s *Service) stateBodyPath(kind, id, extension string) string {
	return filepath.Join(s.cfg.UploadDir, "state", kind, id+extension)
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
