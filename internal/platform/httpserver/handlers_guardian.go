package httpserver

import (
	"net/http"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) guardianConsent(w http.ResponseWriter, r *http.Request) {
	consent, err := s.service.GuardianConsentContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, consent)
}

func (s *server) requestGuardianConsentCode(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("sms:guardian:"+userID(r), 20, time.Minute) {
		writeError(w, r, apperr.TooManyRequests("请求过于频繁，请稍后再试"))
		return
	}
	input, err := decodeJSON[struct {
		GuardianPhone string `json:"guardianPhone"`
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
	result, err := s.service.RequestGuardianConsentCodeContext(r.Context(), userID(r), input.GuardianPhone, request)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) submitGuardianConsent(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.GuardianConsentInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	input.SMS, err = smsRequest(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	consent, err := s.service.SubmitGuardianConsentContext(r.Context(), userID(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, consent)
}

func (s *server) revokeGuardianConsent(w http.ResponseWriter, r *http.Request) {
	consent, err := s.service.RevokeGuardianConsent(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, consent)
}
