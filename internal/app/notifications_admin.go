package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type NotificationBroadcastInput struct {
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Link        string   `json:"link"`
	Audience    string   `json:"audience"`
	UserIDs     []string `json:"userIds"`
	Kind        string   `json:"kind"`
	ScheduledAt string   `json:"scheduledAt"`
	TemplateID  string   `json:"templateId"`
	Channels    []string `json:"channels"`
}

type NotificationBroadcast struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Body            string     `json:"body"`
	Link            string     `json:"link"`
	Audience        string     `json:"audience"`
	Recipients      int        `json:"recipients"`
	CreatedBy       string     `json:"createdBy"`
	CreatedAt       time.Time  `json:"createdAt"`
	Status          string     `json:"status"`
	ScheduledAt     *time.Time `json:"scheduledAt,omitempty"`
	SentAt          *time.Time `json:"sentAt,omitempty"`
	TemplateID      string     `json:"templateId,omitempty"`
	UserIDs         []string   `json:"userIds,omitempty"`
	Kind            string     `json:"kind,omitempty"`
	Channels        []string   `json:"channels"`
	ExternalQueued  int        `json:"externalQueued"`
	ExternalSkipped int        `json:"externalSkipped"`
}

type NotificationTemplate struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	Kind      string    `json:"kind"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type NotificationTemplateInput struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link"`
	Kind  string `json:"kind"`
}

// BroadcastNotification sends a站内信 to all, active users, members or an
// explicit user list. Audience is resolved server-side so the client cannot
// target users outside its own selection.
func (s *Service) BroadcastNotification(actor identity.Actor, input NotificationBroadcastInput) (*NotificationBroadcast, error) {
	title := strings.TrimSpace(input.Title)
	body := strings.TrimSpace(input.Body)
	audience := strings.ToLower(strings.TrimSpace(input.Audience))
	templateID := strings.TrimSpace(input.TemplateID)
	if audience == "" {
		audience = "all"
	}
	kind := firstNonEmpty(strings.TrimSpace(input.Kind), "system")
	channels, err := normalizeNotificationChannels(input.Channels)
	if err != nil {
		return nil, err
	}
	for _, channel := range channels {
		switch channel {
		case "sms":
			if strings.TrimSpace(s.cfg.SMSWebhookURL) == "" {
				return nil, apperr.BadRequest("短信通道尚未配置")
			}
		case "email":
			if strings.TrimSpace(s.cfg.SMTPAddr) == "" || strings.TrimSpace(firstNonEmpty(s.cfg.SMTPFrom, s.cfg.SMTPUsername)) == "" {
				return nil, apperr.BadRequest("邮件通道尚未配置")
			}
		case "wechat":
			if strings.TrimSpace(s.cfg.WeChatWebhookURL) == "" {
				return nil, apperr.BadRequest("微信模板消息通道尚未配置")
			}
		}
	}
	if audience != "all" && audience != "active" && audience != "members" && audience != "selected" {
		return nil, apperr.BadRequest("通知对象需为 all、active、members 或 selected")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if templateID != "" {
		template := s.notificationTemplates[templateID]
		if template == nil {
			return nil, apperr.NotFound("通知模板不存在")
		}
		if title == "" {
			title = template.Title
		}
		if body == "" {
			body = template.Body
		}
		if strings.TrimSpace(input.Link) == "" {
			input.Link = template.Link
		}
		if strings.TrimSpace(input.Kind) == "" {
			kind = template.Kind
		}
	}
	if title == "" || len([]rune(title)) > 60 {
		return nil, apperr.BadRequest("请填写 1-60 个字符的通知标题")
	}
	if body == "" || len([]rune(body)) > 500 {
		return nil, apperr.BadRequest("请填写 1-500 个字符的通知内容")
	}
	link := strings.TrimSpace(input.Link)
	if link != "" && !strings.HasPrefix(link, "/") {
		return nil, apperr.BadRequest("通知链接必须是站内路径")
	}
	scheduledAt, appErr := parseOptionalSchedule(input.ScheduledAt)
	if appErr != nil {
		return nil, appErr
	}
	now := time.Now().UTC()
	broadcast := &NotificationBroadcast{
		ID:         idgen.New("bct"),
		Title:      title,
		Body:       body,
		Link:       link,
		Audience:   audience,
		CreatedBy:  firstNonEmpty(actor.DisplayName, actor.AdminID),
		CreatedAt:  now,
		Status:     "sent",
		SentAt:     &now,
		TemplateID: templateID,
		UserIDs:    append([]string(nil), input.UserIDs...),
		Kind:       kind,
		Channels:   channels,
	}
	if scheduledAt != nil && scheduledAt.After(now) {
		broadcast.Status = "scheduled"
		broadcast.ScheduledAt = scheduledAt
		broadcast.SentAt = nil
		broadcast.Recipients = 0
	} else {
		recipients, queued, skipped, err := s.deliverBroadcastLocked(broadcast)
		if err != nil {
			return nil, err
		}
		broadcast.Recipients = recipients
		broadcast.ExternalQueued = queued
		broadcast.ExternalSkipped = skipped
	}
	s.broadcasts = append([]*NotificationBroadcast{broadcast}, s.broadcasts...)
	if len(s.broadcasts) > 100 {
		s.broadcasts = s.broadcasts[:100]
	}
	s.auditChangeLocked(actor, "admin.notification.broadcast", "notification", broadcast.ID,
		fmt.Sprintf("创建通知《%s》状态 %s", title, broadcast.Status), nil,
		map[string]any{"audience": audience, "status": broadcast.Status, "scheduledAt": broadcast.ScheduledAt, "channels": channels})
	result := copyValue(*broadcast)
	return &result, nil
}

// deliverBroadcastLocked resolves the audience at delivery time so a scheduled
// message reaches users who registered after it was queued. Explicit user
// selections are revalidated and unknown accounts are skipped.
func (s *Service) deliverBroadcastLocked(broadcast *NotificationBroadcast) (int, int, int, error) {
	targets := make([]string, 0)
	audience := broadcast.Audience
	switch audience {
	case "selected":
		if len(broadcast.UserIDs) == 0 {
			return 0, 0, 0, apperr.BadRequest("定向通知需要选择至少一个用户")
		}
		seen := map[string]bool{}
		for _, userID := range broadcast.UserIDs {
			user := s.users[userID]
			if user == nil || seen[userID] {
				continue
			}
			seen[userID] = true
			targets = append(targets, userID)
		}
		if len(targets) == 0 {
			return 0, 0, 0, apperr.BadRequest("所选用户不存在")
		}
	default:
		for _, user := range s.users {
			if user.Status != identity.StatusActive {
				continue
			}
			if audience == "members" && user.Role != identity.RoleMember {
				continue
			}
			targets = append(targets, user.ID)
		}
		sort.Strings(targets)
	}
	externalQueued, externalSkipped := 0, 0
	for _, userID := range targets {
		s.addNotificationLocked(userID, broadcast.Kind, broadcast.Title, broadcast.Body, broadcast.Link)
		user := s.users[userID]
		if user == nil {
			continue
		}
		for _, channel := range broadcast.Channels {
			if channel == "inapp" {
				continue
			}
			notification := externalNotification{
				Channel: channel, UserID: user.ID, Email: user.Email, Phone: user.Phone,
				Title: broadcast.Title, Body: broadcast.Body, Link: broadcast.Link,
			}
			if (channel == "sms" && notification.Phone == "") || (channel == "email" && notification.Email == "") {
				externalSkipped++
				continue
			}
			if s.enqueueExternalNotificationLocked(notification) {
				externalQueued++
			} else {
				externalSkipped++
			}
		}
	}
	return len(targets), externalQueued, externalSkipped, nil
}

func parseOptionalSchedule(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, apperr.BadRequest("定时发送时间需为 RFC3339 格式")
	}
	result := parsed.UTC()
	return &result, nil
}

// deliverScheduledBroadcasts sends due queued messages exactly once and keeps
// overdue messages after a restart so the first scheduler tick can recover them.
func (s *Service) deliverScheduledBroadcasts(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	delivered := 0
	for _, broadcast := range s.broadcasts {
		if broadcast.Status != "scheduled" || broadcast.ScheduledAt == nil || broadcast.ScheduledAt.After(now) {
			continue
		}
		recipients, queued, skipped, err := s.deliverBroadcastLocked(broadcast)
		if err != nil {
			broadcast.Status = "failed"
			broadcast.Recipients = 0
			continue
		}
		broadcast.Status = "sent"
		broadcast.Recipients = recipients
		broadcast.ExternalQueued = queued
		broadcast.ExternalSkipped = skipped
		broadcast.SentAt = broadcast.ScheduledAt
		delivered++
	}
	if delivered > 0 {
		s.markDirtyLocked()
	}
	return delivered
}

func normalizeNotificationChannels(values []string) ([]string, error) {
	if len(values) == 0 {
		return []string{"inapp"}, nil
	}
	allowed := map[string]bool{"inapp": true, "sms": true, "email": true, "wechat": true}
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		channel := strings.ToLower(strings.TrimSpace(raw))
		if channel == "" || seen[channel] {
			continue
		}
		if !allowed[channel] {
			return nil, apperr.BadRequest("通知渠道需为 inapp、sms、email 或 wechat")
		}
		seen[channel] = true
		result = append(result, channel)
	}
	if !seen["inapp"] {
		result = append([]string{"inapp"}, result...)
	}
	return result, nil
}

func (s *Service) CancelBroadcast(actor identity.Actor, broadcastID, reason string) (*NotificationBroadcast, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperr.BadRequest("请填写取消原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	broadcast := s.findBroadcastLocked(broadcastID)
	if broadcast == nil {
		return nil, apperr.NotFound("通知记录不存在")
	}
	if broadcast.Status != "scheduled" {
		return nil, apperr.Conflict("仅定时通知可以取消")
	}
	broadcast.Status = "canceled"
	s.auditChangeLocked(actor, "admin.notification.cancel", "notification", broadcast.ID, "取消定时通知："+reason,
		map[string]any{"status": "scheduled"}, map[string]any{"status": broadcast.Status, "reason": reason})
	result := copyValue(*broadcast)
	return &result, nil
}

func (s *Service) findBroadcastLocked(broadcastID string) *NotificationBroadcast {
	for _, broadcast := range s.broadcasts {
		if broadcast.ID == broadcastID {
			return broadcast
		}
	}
	return nil
}

func (s *Service) AdminNotificationTemplates() []NotificationTemplate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]NotificationTemplate, 0, len(s.notificationTemplates))
	for _, template := range s.notificationTemplates {
		result = append(result, copyValue(*template))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

func (s *Service) UpsertNotificationTemplate(actor identity.Actor, templateID string, input NotificationTemplateInput) (*NotificationTemplate, error) {
	name := strings.TrimSpace(input.Name)
	title := strings.TrimSpace(input.Title)
	body := strings.TrimSpace(input.Body)
	link := strings.TrimSpace(input.Link)
	if name == "" || len([]rune(name)) > 40 {
		return nil, apperr.BadRequest("请填写 1-40 个字符的模板名称")
	}
	if title == "" || len([]rune(title)) > 60 {
		return nil, apperr.BadRequest("请填写 1-60 个字符的通知标题")
	}
	if body == "" || len([]rune(body)) > 500 {
		return nil, apperr.BadRequest("请填写 1-500 个字符的通知内容")
	}
	if link != "" && !strings.HasPrefix(link, "/") {
		return nil, apperr.BadRequest("通知链接必须是站内路径")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if templateID != "" {
		template := s.notificationTemplates[templateID]
		if template == nil {
			return nil, apperr.NotFound("通知模板不存在")
		}
		before := copyValue(*template)
		template.Name = name
		template.Title = title
		template.Body = body
		template.Link = link
		template.Kind = firstNonEmpty(strings.TrimSpace(input.Kind), "system")
		template.UpdatedAt = now
		s.auditChangeLocked(actor, "admin.notification_template.update", "notification_template", template.ID, "更新通知模板："+name,
			map[string]any{"name": before.Name, "title": before.Title}, map[string]any{"name": template.Name, "title": template.Title})
		result := copyValue(*template)
		return &result, nil
	}
	template := &NotificationTemplate{
		ID: idgen.New("ntpl"), Name: name, Title: title, Body: body, Link: link,
		Kind:      firstNonEmpty(strings.TrimSpace(input.Kind), "system"),
		CreatedBy: firstNonEmpty(actor.DisplayName, actor.AdminID), CreatedAt: now, UpdatedAt: now,
	}
	s.notificationTemplates[template.ID] = template
	s.auditLocked(actor, "admin.notification_template.create", "notification_template", template.ID, "创建通知模板："+name)
	result := copyValue(*template)
	return &result, nil
}

func (s *Service) DeleteNotificationTemplate(actor identity.Actor, templateID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	template := s.notificationTemplates[templateID]
	if template == nil {
		return apperr.NotFound("通知模板不存在")
	}
	delete(s.notificationTemplates, templateID)
	s.auditLocked(actor, "admin.notification_template.delete", "notification_template", templateID, "删除通知模板："+template.Name)
	return nil
}

func (s *Service) AdminBroadcasts() []NotificationBroadcast {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]NotificationBroadcast, 0, len(s.broadcasts))
	for _, broadcast := range s.broadcasts {
		result = append(result, *broadcast)
	}
	return result
}
