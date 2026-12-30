package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/app"
)

func (s *server) adminRefresh(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	input, err := decodeJSON[struct {
		RefreshToken string `json:"refreshToken"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	session, appErr := s.service.RefreshAdminSessionContext(r.Context(), input.RefreshToken)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, session)
}

func (s *server) adminAccounts(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	rows, err := s.service.AdminAccountsContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, rows)
}

func (s *server) adminCreateAccount(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	input, err := decodeJSON[app.AdminAccountInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	account, err := s.service.CreateAdminAccountContext(r.Context(), actorFrom(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, account)
}

func (s *server) adminUpdateAccount(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	adminID, err := requirePathParam(r, "adminID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	input, err := decodeJSON[app.AdminAccountPatch](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	account, err := s.service.UpdateAdminAccountContext(r.Context(), actorFrom(r), adminID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, account)
}

func (s *server) adminAccountCommand(w http.ResponseWriter, r *http.Request) {
	adminAuthenticationHeaders(w)
	key, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.service.AdminAccountCommandContext(r.Context(), actorFrom(r), key)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}
