package httpserver

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) register(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.RegisterInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if device := requestDevice(r); device != "" {
		input.Device = device
	}
	if input.IP == "" {
		input.IP = clientIP(r)
	}
	if input.UserAgent == "" {
		input.UserAgent = r.UserAgent()
	}
	session, err := s.service.Register(input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, session)
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.LoginInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if input.Type == "sms" {
		input.SMS, err = smsRequest(r)
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	if device := requestDevice(r); device != "" {
		input.Device = device
	}
	if input.IP == "" {
		input.IP = clientIP(r)
	}
	if input.UserAgent == "" {
		input.UserAgent = r.UserAgent()
	}
	session, err := s.service.LoginContext(r.Context(), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, session)
}

func smsRequest(r *http.Request) (identity.SMSRequest, error) {
	for _, name := range []string{"X-Request-ID", "Idempotency-Key"} {
		values := r.Header.Values(name)
		if len(values) > 1 || len(values) == 1 && strings.TrimSpace(values[0]) == "" {
			return identity.SMSRequest{}, apperr.BadRequest("短信请求标识无效")
		}
	}
	return identity.SMSRequest{
		RequestID: middleware.GetReqID(r.Context()), IdempotencyKey: r.Header.Get("Idempotency-Key"),
	}, nil
}

func (s *server) sendSMS(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		Phone   string `json:"phone"`
		Purpose string `json:"purpose"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	request, err := smsRequest(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.SendSMSCodeContext(r.Context(), input.Phone, input.Purpose, request)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) refresh(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		RefreshToken string `json:"refreshToken"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	session, err := s.service.RefreshContext(r.Context(), input.RefreshToken)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, session)
}

func (s *server) resetPassword(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.ResetPasswordInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	input.SMS, err = smsRequest(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.ResetPasswordContext(r.Context(), input); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"reset": true})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	actor := actorFrom(r)
	s.service.RevokeUser(actor.TokenID)
	writeSuccess(w, r, http.StatusOK, map[string]bool{"signedOut": true})
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	profile, err := s.service.Profile(actorFrom(r).UserID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, profile)
}

func (s *server) patchMe(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.PatchMeInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	user, err := s.service.UpdateProfile(actorFrom(r).UserID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, user)
}

func (s *server) checkin(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.DailyCheckin(actorFrom(r).UserID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) notifications(w http.ResponseWriter, r *http.Request) {
	items, err := s.service.NotificationsContext(r.Context(), actorFrom(r).UserID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	unread := 0
	for _, item := range items {
		if !item.Read {
			unread++
		}
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{"items": items, "unread": unread})
}

func (s *server) readAllNotifications(w http.ResponseWriter, r *http.Request) {
	updated := s.service.MarkAllNotificationsRead(actorFrom(r).UserID)
	writeSuccess(w, r, http.StatusOK, map[string]any{"updated": updated})
}

func (s *server) readNotification(w http.ResponseWriter, r *http.Request) {
	notificationID, err := requirePathParam(r, "notificationID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.MarkNotificationRead(actorFrom(r).UserID, notificationID); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"read": true})
}

func (s *server) sessions(w http.ResponseWriter, r *http.Request) {
	actor := actorFrom(r)
	items, err := s.service.UserSessionsContext(r.Context(), actor.UserID, actor.TokenID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, items)
}

func (s *server) revokeSession(w http.ResponseWriter, r *http.Request) {
	sessionID, err := requirePathParam(r, "sessionID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.RevokeSession(actorFrom(r).UserID, sessionID); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"revoked": true})
}

func (s *server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	actor := actorFrom(r)
	count := s.service.RevokeOtherSessions(actor.UserID, actor.TokenID)
	writeSuccess(w, r, http.StatusOK, map[string]any{"revoked": count})
}

func requestDevice(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("X-Device-Name"))
}

func (s *server) agreements(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Agreements())
}

func (s *server) acceptAgreements(w http.ResponseWriter, r *http.Request) {
	user, err := s.service.AcceptAgreements(actorFrom(r).UserID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, user)
}

func (s *server) submitFeedback(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		Content string   `json:"content"`
		Contact string   `json:"contact"`
		Images  []string `json:"images"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	feedback, err := s.service.SubmitFeedback(actorFrom(r).UserID, input.Content, input.Contact, input.Images)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, feedback)
}

func (s *server) adminLogin(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	input, err := decodeJSON[app.AdminLoginInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	input.IP = clientIP(r)
	input.RequestID = middleware.GetReqID(r.Context())
	session, err := s.service.AdminLoginContext(r.Context(), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, session)
}

func (s *server) adminMe(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	adminUser, err := s.service.AdminProfileContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, adminUser)
}

func (s *server) orgLogin(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.OrgLoginInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	session, err := s.service.OrgLoginContext(r.Context(), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, session)
}

func (s *server) orgRefresh(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		RefreshToken string `json:"refreshToken"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	session, appErr := s.service.RefreshOrgSessionContext(r.Context(), input.RefreshToken)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, session)
}

func (s *server) orgMe(w http.ResponseWriter, r *http.Request) {
	profile, err := s.service.OrgProfile(actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, profile)
}

func (s *server) logoutOrg(w http.ResponseWriter, r *http.Request) {
	actor := actorFrom(r)
	refreshToken := ""
	if r.ContentLength != 0 {
		input, err := decodeJSON[struct {
			RefreshToken string `json:"refreshToken"`
		}](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		refreshToken = input.RefreshToken
	}
	if err := s.service.LogoutOrg(actor, refreshToken); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"signedOut": true})
}

func normalizeAccount(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func requireRole(r *http.Request, allowed ...string) error {
	actor := actorFrom(r)
	for _, role := range allowed {
		if role == actor.Role {
			return nil
		}
	}
	return apperr.Forbidden("当前角色无权限执行此操作")
}

func isAdmin(r *http.Request) bool {
	return actorFrom(r).AdminID != ""
}

func isOrgAdmin(r *http.Request) bool {
	return actorFrom(r).OrganizationID != "" && actorFrom(r).AdminID != ""
}

func userID(r *http.Request) string {
	return actorFrom(r).UserID
}
