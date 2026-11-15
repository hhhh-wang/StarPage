package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/media"
)

func (s *server) createNotary(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	record, err := s.service.CreateNotary(userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, record)
}

func (s *server) getNotary(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	record, err := s.service.GetNotaryContext(r.Context(), userID(r), workID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, record)
}

func (s *server) downloadNotaryCertificate(w http.ResponseWriter, r *http.Request) {
	workID, err := requirePathParam(r, "workID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var artifact *media.Artifact
	if r.Method == http.MethodGet {
		artifact, err = s.service.DownloadNotaryCertificateContext(r.Context(), userID(r), workID)
	} else {
		artifact, err = s.service.DownloadNotaryCertificate(userID(r), workID)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, artifact)
}

func (s *server) verifyNotary(w http.ResponseWriter, r *http.Request) {
	certificateNo, err := requirePathParam(r, "certificateNo")
	if err != nil {
		writeError(w, r, err)
		return
	}
	verification, err := s.service.VerifyNotaryContext(r.Context(), certificateNo)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, verification)
}
