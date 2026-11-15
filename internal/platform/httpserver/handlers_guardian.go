package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/app"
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
	input, err := decodeJSON[struct {
		GuardianPhone string `json:"guardianPhone"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.RequestGuardianConsentCode(userID(r), input.GuardianPhone)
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
	consent, err := s.service.SubmitGuardianConsent(userID(r), input)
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
