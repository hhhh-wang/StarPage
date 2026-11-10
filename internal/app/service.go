package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strings"
	"sync"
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
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/wechatpay"
	"github.com/hhhh-wang/starpage/internal/print"
	"github.com/hhhh-wang/starpage/internal/video"
)

type credential struct {
	Hash string
}

type verificationCode struct {
	Code      string
	Purpose   string
	ExpiresAt time.Time
	Attempts  int
}

type loginFailure struct {
	Count    int
	LockedAt time.Time
}

type generatedArtwork struct {
	ID        string
	MimeType  string
	Body      []byte
	CreatedAt time.Time
}

type artifactRecord struct {
	media.Artifact
	Body []byte
}

type Service struct {
	mu     sync.RWMutex
	cfg    config.Config
	logger *slog.Logger

	stateStore *database.StateStore
	persistMu  sync.Mutex
	background sync.WaitGroup
	dirty      bool
	stateRev   uint64
	runtime    bool

	userTokens    *identity.TokenManager
	adminTokens   *identity.TokenManager
	orgTokens     *identity.TokenManager
	uploadTickets *uploadTicketManager

	ctx    context.Context
	cancel context.CancelFunc
	jobs   chan string

	users                 map[string]*identity.User
	userCredentials       map[string]credential
	notifications         map[string]*identity.Notification
	broadcasts            []*NotificationBroadcast
	notificationTemplates map[string]*NotificationTemplate
	paymentEvents         map[string]bool
	settings              *SiteSettings
	revokedTokens         map[string]time.Time
	sessionsByID          map[string]*identity.SessionRecord
	smsCodes              map[string]verificationCode
	admins                map[string]*identity.Admin
	adminCredentials      map[string]credential
	loginFailures         map[string]loginFailure
	organizations         map[string]*identity.Organization
	orgAdmins             map[string]*identity.OrgAdmin
	orgCredentials        map[string]credential
	orgMembers            map[string]*identity.OrgMember
	deletionRequests      map[string]*identity.DeletionRequest
	guardianConsents      map[string][]*identity.GuardianConsent

	works             map[string]*content.Work
	books             map[string]*content.Book
	characters        map[string]*content.LibraryCharacter
	characterVersions map[string][]*content.CharacterVersion
	series            map[string]*content.Series
	documents         map[string]*editor.Document
	revisions         map[string][]*editor.Revision
	publications      map[string]*editor.Publication
	videos            map[string]*video.Project
	videoExports      map[string][]time.Time
	cardThemes        map[string]*cards.Theme
	cardThemeVersions map[string][]*cards.ThemeVersion
	cardSets          map[string]*cards.Set
	cardsByID         map[string]*cards.Card
	notaries          map[string]*notary.Record
	voices            map[string]VoiceOption
	music             map[string]MusicOption
	styles            map[string]StyleOption
	dailyGrants       map[string]time.Time
	printProducts     map[string]*print.Product
	addresses         map[string]*print.Address
	printOrders       map[string]*print.Order

	jobsByID    map[string]*ai.Job
	providers   map[string]*ai.Provider
	models      map[string]*ai.ModelInfo
	tools       map[string]ai.ToolDefinition
	presets     map[string]*ai.Preset
	jobCanceled map[string]bool

	accounts          map[string]*billing.Account
	ledger            []*billing.LedgerEntry
	plans             map[string]*billing.Plan
	pricing           map[string]billing.PricingRule
	pricingVersions   []*billing.PricingVersion
	subscriptions     map[string]*billing.Subscription
	orders            map[string]*billing.Order
	invoices          map[string]*billing.Invoice
	invites           map[string]*billing.Invite
	coupons           map[string]*billing.Coupon
	couponRedemptions []*billing.CouponRedemption
	channels          map[string]*billing.Channel

	likes           map[string]map[string]time.Time
	favorites       map[string]map[string]time.Time
	assetFavorites  map[string]map[string]time.Time
	reports         map[string]*community.Report
	comments        map[string][]*community.Comment
	readingProgress map[string]map[string]*ReadingProgress

	articles            map[string]*cms.Article
	banners             map[string]*cms.Banner
	topics              map[string]*cms.Topic
	activities          map[string]*cms.Activity
	signups             map[string]*cms.ActivitySignup
	activitySubmissions map[string]*cms.ActivitySubmission
	faqs                map[string]*cms.FAQ
	notices             map[string]*cms.Notice
	feedbacks           map[string]*cms.Feedback

	assets    map[string]*media.Asset
	artifacts map[string]*artifactRecord
	artworks  map[string]*generatedArtwork

	reviews      map[string]*admin.ReviewItem
	moderation   map[string]*admin.ModerationItem
	audits       []*admin.AuditLog
	userEvents   []*admin.UserEvent
	tags         map[string]*admin.TagDefinition
	featureFlags map[string]*admin.FeatureFlag
	exportJobs   map[string]*admin.ExportJob

	courses               map[string]*education.Course
	orgTemplates          map[string]*education.OrgTemplate
	classes               map[string]*education.ClassGroup
	assignments           map[string]*education.Assignment
	assignmentSubmissions map[string]*education.AssignmentSubmission
	orgFeaturedWorks      map[string]*education.OrgFeaturedWork
	orgExhibitions        map[string]*education.OrgExhibition
	consultations         map[string]*education.Consultation
	courseLessonProgress  map[string]map[string]map[string]time.Time
	externalNotifications chan externalNotification
	search                searchIndexCache
	wechatPay             *wechatpay.Client
}

type BuildInfo struct {
	DemoMode bool
	SeededAt time.Time
}

func newService(cfg config.Config, logger *slog.Logger) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	service := &Service{
		cfg:                   cfg,
		logger:                logger,
		userTokens:            identity.NewTokenManager(cfg.SessionSecret, 2*time.Hour, 30*24*time.Hour),
		adminTokens:           identity.NewTokenManager(cfg.AdminSessionSecret, 90*time.Minute, 7*24*time.Hour),
		orgTokens:             identity.NewTokenManager(cfg.OrgSessionSecret, 2*time.Hour, 30*24*time.Hour),
		uploadTickets:         newUploadTicketManager(cfg.SessionSecret, 10*time.Minute),
		ctx:                   ctx,
		cancel:                cancel,
		jobs:                  make(chan string, 128),
		users:                 map[string]*identity.User{},
		userCredentials:       map[string]credential{},
		notifications:         map[string]*identity.Notification{},
		notificationTemplates: map[string]*NotificationTemplate{},
		paymentEvents:         map[string]bool{},
		settings:              defaultSiteSettings(),
		revokedTokens:         map[string]time.Time{},
		sessionsByID:          map[string]*identity.SessionRecord{},
		smsCodes:              map[string]verificationCode{},
		admins:                map[string]*identity.Admin{},
		adminCredentials:      map[string]credential{},
		loginFailures:         map[string]loginFailure{},
		organizations:         map[string]*identity.Organization{},
		orgAdmins:             map[string]*identity.OrgAdmin{},
		orgCredentials:        map[string]credential{},
		orgMembers:            map[string]*identity.OrgMember{},
		deletionRequests:      map[string]*identity.DeletionRequest{},
		guardianConsents:      map[string][]*identity.GuardianConsent{},
		works:                 map[string]*content.Work{},
		books:                 map[string]*content.Book{},
		characters:            map[string]*content.LibraryCharacter{},
		characterVersions:     map[string][]*content.CharacterVersion{},
		series:                map[string]*content.Series{},
		documents:             map[string]*editor.Document{},
		revisions:             map[string][]*editor.Revision{},
		publications:          map[string]*editor.Publication{},
		videos:                map[string]*video.Project{},
		videoExports:          map[string][]time.Time{},
		cardThemes:            map[string]*cards.Theme{},
		cardThemeVersions:     map[string][]*cards.ThemeVersion{},
		cardSets:              map[string]*cards.Set{},
		cardsByID:             map[string]*cards.Card{},
		notaries:              map[string]*notary.Record{},
		voices:                map[string]VoiceOption{},
		music:                 map[string]MusicOption{},
		styles:                map[string]StyleOption{},
		dailyGrants:           map[string]time.Time{},
		printProducts:         map[string]*print.Product{},
		addresses:             map[string]*print.Address{},
		printOrders:           map[string]*print.Order{},
		jobsByID:              map[string]*ai.Job{},
		providers:             map[string]*ai.Provider{},
		models:                map[string]*ai.ModelInfo{},
		tools:                 map[string]ai.ToolDefinition{},
		presets:               map[string]*ai.Preset{},
		jobCanceled:           map[string]bool{},
		accounts:              map[string]*billing.Account{},
		plans:                 map[string]*billing.Plan{},
		pricing:               map[string]billing.PricingRule{},
		pricingVersions:       []*billing.PricingVersion{},
		subscriptions:         map[string]*billing.Subscription{},
		orders:                map[string]*billing.Order{},
		invoices:              map[string]*billing.Invoice{},
		invites:               map[string]*billing.Invite{},
		coupons:               map[string]*billing.Coupon{},
		couponRedemptions:     []*billing.CouponRedemption{},
		channels:              map[string]*billing.Channel{},
		likes:                 map[string]map[string]time.Time{},
		favorites:             map[string]map[string]time.Time{},
		assetFavorites:        map[string]map[string]time.Time{},
		reports:               map[string]*community.Report{},
		comments:              map[string][]*community.Comment{},
		readingProgress:       map[string]map[string]*ReadingProgress{},
		articles:              map[string]*cms.Article{},
		banners:               map[string]*cms.Banner{},
		topics:                map[string]*cms.Topic{},
		activities:            map[string]*cms.Activity{},
		signups:               map[string]*cms.ActivitySignup{},
		activitySubmissions:   map[string]*cms.ActivitySubmission{},
		faqs:                  map[string]*cms.FAQ{},
		notices:               map[string]*cms.Notice{},
		feedbacks:             map[string]*cms.Feedback{},
		assets:                map[string]*media.Asset{},
		artifacts:             map[string]*artifactRecord{},
		artworks:              map[string]*generatedArtwork{},
		reviews:               map[string]*admin.ReviewItem{},
		moderation:            map[string]*admin.ModerationItem{},
		userEvents:            []*admin.UserEvent{},
		tags:                  map[string]*admin.TagDefinition{},
		featureFlags:          map[string]*admin.FeatureFlag{},
		exportJobs:            map[string]*admin.ExportJob{},
		courses:               map[string]*education.Course{},
		orgTemplates:          map[string]*education.OrgTemplate{},
		classes:               map[string]*education.ClassGroup{},
		assignments:           map[string]*education.Assignment{},
		assignmentSubmissions: map[string]*education.AssignmentSubmission{},
		orgFeaturedWorks:      map[string]*education.OrgFeaturedWork{},
		orgExhibitions:        map[string]*education.OrgExhibition{},
		consultations:         map[string]*education.Consultation{},
		courseLessonProgress:  map[string]map[string]map[string]time.Time{},
		externalNotifications: make(chan externalNotification, 512),
	}
	if cfg.WeChatPayConfigured() {
		client, err := wechatpay.New(wechatpay.Config{
			BaseURL: cfg.WeChatPayBaseURL, MchID: cfg.WeChatPayMchID, AppID: cfg.WeChatPayAppID,
			SerialNo: cfg.WeChatPaySerialNo, PrivateKeyPEM: cfg.WeChatPayPrivateKeyPEM,
			APIv3Key: cfg.WeChatPayAPIv3Key, PlatformCertificatePEM: cfg.WeChatPayPlatformCertPEM,
			NotifyURL:         cfg.WeChatPayNotifyURL,
			AllowInsecureHTTP: cfg.Environment != "production" && cfg.WeChatPayAllowInsecureHTTP,
		})
		if err != nil {
			logger.Warn("wechat pay disabled", "error", err)
		} else {
			service.wechatPay = client
		}
	}
	return service
}

func (s *Service) Close() {
	s.cancel()
	s.background.Wait()
	if s.stateStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := s.persist(ctx, true); err != nil {
			s.logger.Error("final application state save failed", "error", err)
		}
		cancel()
		s.stateStore.Close()
		s.stateStore = nil
	}
}

func (s *Service) Context() context.Context {
	return s.ctx
}

func (s *Service) worker() {
	defer s.background.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case jobID := <-s.jobs:
			s.processJob(jobID)
		}
	}
}

func (s *Service) enqueue(jobID string) {
	select {
	case s.jobs <- jobID:
	default:
		go s.processJob(jobID)
	}
}

func (s *Service) VerifyUserToken(token string) (identity.Actor, error) {
	claims, err := s.userTokens.Parse(token)
	if err != nil {
		return identity.Actor{}, apperr.Unauthorized("登录状态已失效，请重新登录")
	}
	if claims.Type != "access" {
		return identity.Actor{}, apperr.Unauthorized("令牌类型无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, revoked := s.revokedTokens[claims.JTI]; revoked {
		return identity.Actor{}, apperr.Unauthorized("登录状态已失效，请重新登录")
	}
	s.touchSessionLocked(claims.JTI)
	user := s.users[claims.Subject]
	if user == nil || user.Status != identity.StatusActive {
		return identity.Actor{}, apperr.Forbidden("账号不可用")
	}
	return identity.Actor{
		UserID:      user.ID,
		Role:        user.Role,
		DisplayName: user.Nickname,
		TokenID:     claims.JTI,
	}, nil
}

func (s *Service) touchSessionLocked(accessJTI string) {
	now := time.Now().UTC()
	for _, record := range s.sessionsByID {
		if record.AccessJTI == accessJTI && record.RevokedAt == nil {
			record.LastActive = now
			return
		}
	}
}

func (s *Service) VerifyAdminToken(token string) (identity.Actor, error) {
	claims, err := s.adminTokens.Parse(token)
	if err != nil {
		return identity.Actor{}, apperr.Unauthorized("管理员登录已失效")
	}
	if claims.Type != "admin" {
		return identity.Actor{}, apperr.Forbidden("管理员令牌无效")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, revoked := s.revokedTokens[claims.JTI]; revoked {
		return identity.Actor{}, apperr.Unauthorized("管理员登录已失效")
	}
	adminUser := s.admins[claims.Subject]
	if adminUser == nil || adminUser.Status != identity.StatusActive {
		return identity.Actor{}, apperr.Forbidden("管理员账号不可用")
	}
	return identity.Actor{
		AdminID:     adminUser.ID,
		Role:        adminUser.Role,
		DisplayName: adminUser.DisplayName,
		TokenID:     claims.JTI,
	}, nil
}

func (s *Service) VerifyOrgToken(token string) (identity.Actor, error) {
	claims, err := s.orgTokens.Parse(token)
	if err != nil {
		return identity.Actor{}, apperr.Unauthorized("机构登录已失效")
	}
	if claims.Type != "org" || claims.OrganizationID == "" {
		return identity.Actor{}, apperr.Forbidden("机构令牌无效")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, revoked := s.revokedTokens[claims.JTI]; revoked {
		return identity.Actor{}, apperr.Unauthorized("机构登录已失效")
	}
	principal, _, principalErr := s.resolveOrgPrincipalLocked(claims.Subject, claims.OrganizationID)
	if principalErr != nil {
		return identity.Actor{}, principalErr
	}
	adminID := principal.ID
	userIDValue := ""
	if s.orgAdmins[principal.ID] == nil {
		adminID = ""
		userIDValue = principal.ID
	}
	return identity.Actor{
		AdminID:        adminID,
		UserID:         userIDValue,
		OrganizationID: principal.OrganizationID,
		Role:           principal.Role,
		DisplayName:    principal.DisplayName,
		TokenID:        claims.JTI,
	}, nil
}

func (s *Service) RevokeUser(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sessionID != "" {
		s.revokedTokens[sessionID] = time.Now().UTC().Add(31 * 24 * time.Hour)
	}
	s.pruneRevokedLocked()
}

func (s *Service) pruneRevokedLocked() {
	now := time.Now().UTC()
	for tokenID, expiresAt := range s.revokedTokens {
		if expiresAt.Before(now) {
			delete(s.revokedTokens, tokenID)
		}
	}
}

func (s *Service) currentUserLocked(userID string) (*identity.User, *apperr.Error) {
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive {
		return nil, apperr.NotFound("用户不存在")
	}
	return user, nil
}

func (s *Service) currentWorkLocked(ownerID, workID string) (*content.Work, *apperr.Error) {
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("作品不存在")
	}
	if work.OwnerID != ownerID {
		return nil, apperr.Forbidden("无权访问该作品")
	}
	return work, nil
}

func (s *Service) accountLocked(userID string) *billing.Account {
	account := s.accounts[userID]
	if account == nil {
		account = &billing.Account{UserID: userID, UpdatedAt: time.Now().UTC()}
		s.accounts[userID] = account
	}
	s.refreshAccountExpiryLocked(account)
	return account
}

func (s *Service) accountViewLocked(userID string) billing.Account {
	if account := s.accounts[userID]; account != nil {
		s.refreshAccountExpiryLocked(account)
		return copyValue(*account)
	}
	return billing.Account{UserID: userID}
}

func (s *Service) pageLimitLocked(userID string) int {
	_, plan := s.activeSubscriptionLocked(userID)
	if plan == nil {
		return 12
	}
	switch plan.Level {
	case 1:
		return 30
	case 2:
		return 80
	case 3, 4:
		return 200
	default:
		return 12
	}
}

func (s *Service) appendLedgerLocked(entry billing.LedgerEntry) {
	if entry.ID == "" {
		entry.ID = idgen.New("led")
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	s.applyPointLotLocked(&entry)
	s.ledger = append(s.ledger, &entry)
}

func (s *Service) addNotificationLocked(userID, kind, title, body, link string) {
	notification := &identity.Notification{
		ID:        idgen.New("ntf"),
		UserID:    userID,
		Kind:      kind,
		Title:     title,
		Body:      body,
		Link:      link,
		CreatedAt: time.Now().UTC(),
	}
	s.notifications[notification.ID] = notification
}

func (s *Service) auditLocked(actor identity.Actor, action, resourceType, resourceID, summary string) {
	s.auditChangeLocked(actor, action, resourceType, resourceID, summary, nil, nil)
}

// auditChangeLocked records before/after values so operators can reconstruct
// what changed, not just that something changed. Nil maps mean "not captured".
func (s *Service) auditChangeLocked(actor identity.Actor, action, resourceType, resourceID, summary string, before, after map[string]any) {
	s.audits = append([]*admin.AuditLog{{
		ID:           idgen.New("aud"),
		ActorID:      firstNonEmpty(actor.AdminID, actor.UserID),
		ActorName:    actor.DisplayName,
		ActorType:    actorType(actor),
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Summary:      summary,
		Before:       before,
		After:        after,
		IP:           actor.IP,
		RequestID:    actor.RequestID,
		CreatedAt:    time.Now().UTC(),
	}}, s.audits...)
}

func actorType(actor identity.Actor) string {
	if actor.AdminID != "" {
		return "admin"
	}
	if actor.OrganizationID != "" {
		return "organization"
	}
	return "user"
}

func (s *Service) generatedURL(id string) string {
	return s.absoluteURL("/api/public/v1/artworks/" + id + ".svg")
}

func (s *Service) absoluteURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if s.cfg.AssetCDNBaseURL != "" && strings.HasPrefix(path, "/api/public/v1/") {
		return strings.TrimRight(s.cfg.AssetCDNBaseURL, "/") + "/" + strings.TrimLeft(path, "/")
	}
	base := strings.TrimRight(s.cfg.PublicBaseURL, "/")
	if base == "" {
		return path
	}
	return base + "/" + strings.TrimLeft(path, "/")
}

func (s *Service) Artwork(id string) (*generatedArtwork, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	artwork, ok := s.artworks[id]
	return artwork, ok
}

func (s *Service) Artifact(id string) (*media.Artifact, []byte, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	artifact, ok := s.artifacts[id]
	if !ok || artifact.ExpiresAt.Before(time.Now().UTC()) {
		return nil, nil, false
	}
	meta := artifact.Artifact
	return &meta, append([]byte(nil), artifact.Body...), true
}

func copyValue[T any](value T) T {
	var result T
	body, err := json.Marshal(value)
	if err != nil {
		return result
	}
	_ = json.Unmarshal(body, &result)
	return result
}

func sortedBy[T any](items []T, less func(a, b T) bool) []T {
	result := append([]T(nil), items...)
	sort.SliceStable(result, func(i, j int) bool { return less(result[i], result[j]) })
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(value, target) {
			return true
		}
	}
	return false
}
