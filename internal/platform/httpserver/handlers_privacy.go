package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/app"
)

func (s *server) exportPersonalData(w http.ResponseWriter, r *http.Request) {
	artifact, err := s.service.ExportPersonalData(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, artifact)
}

func (s *server) accountDeletionStatus(w http.ResponseWriter, r *http.Request) {
	request, err := s.service.AccountDeletionContext(r.Context(), actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, request)
}

func (s *server) requestAccountDeletion(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[app.AccountDeletionInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	request, err := s.service.RequestAccountDeletion(userID(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, request)
}

func (s *server) cancelAccountDeletion(w http.ResponseWriter, r *http.Request) {
	request, err := s.service.CancelAccountDeletion(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, request)
}
