package httpserver

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func adminAuthenticationHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
}

func adminAuthenticationNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/admin/v1/auth/") {
			adminAuthenticationHeaders(w)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) adminMFAStatus(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	status, err := s.service.AdminMFAStatusContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, status)
}

func (s *server) adminMFABegin(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	input, err := decodeJSON[identity.AdminMFABeginInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	setup, err := s.service.BeginAdminMFAContext(r.Context(), actorFrom(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]any{"mfaSetup": setup})
}

func (s *server) adminMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	enrollmentID, err := requirePathParam(r, "enrollmentID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	status, err := s.service.AdminMFAEnrollmentContext(r.Context(), bearerToken(r), enrollmentID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, status)
}

func (s *server) adminMFAConfirm(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	enrollmentID, err := requirePathParam(r, "enrollmentID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[identity.AdminMFAConfirmInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	input.RequestID = middleware.GetReqID(r.Context())
	status, err := s.service.ConfirmAdminMFAContext(r.Context(), bearerToken(r), enrollmentID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, status)
}

func (s *server) adminMFADisable(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	input, err := decodeJSON[identity.AdminMFADisableInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	status, err := s.service.DisableAdminMFAContext(r.Context(), actorFrom(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, status)
}

func (s *server) adminLogout(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	if err := s.service.LogoutAdminContext(r.Context(), actorFrom(r)); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"signedOut": true})
}
