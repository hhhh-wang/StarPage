package httpserver

import "net/http"

func (s *server) freeQuota(w http.ResponseWriter, r *http.Request) {
	quota, err := s.service.FreeQuota(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, quota)
}

func (s *server) claimDailyPoints(w http.ResponseWriter, r *http.Request) {
	quota, err := s.service.ClaimDailyPoints(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, quota)
}

func (s *server) adminPointsReconciliation(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.ReconcilePointsSummary())
}
