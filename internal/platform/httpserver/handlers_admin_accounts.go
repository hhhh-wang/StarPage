package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/app"
)

func (s *server) adminRefresh(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		RefreshToken string `json:"refreshToken"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	session, appErr := s.service.RefreshAdminSession(input.RefreshToken)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, session)
}

func (s *server) adminAccounts(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.AdminAccounts())
}

func (s *server) adminCreateAccount(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.AdminAccountInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	account, err := s.service.CreateAdminAccount(actorFrom(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, account)
}

func (s *server) adminUpdateAccount(w http.ResponseWriter, r *http.Request) {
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
	account, err := s.service.UpdateAdminAccount(actorFrom(r), adminID, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, account)
}
