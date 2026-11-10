package httpserver

import "net/http"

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
	record, err := s.service.GetNotary(userID(r), workID)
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
	artifact, err := s.service.DownloadNotaryCertificate(userID(r), workID)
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
	verification, err := s.service.VerifyNotary(certificateNo)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, verification)
}
