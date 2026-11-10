package httpserver

import (
	"net/http"

	"github.com/hhhh-wang/starpage/internal/ai"
)

func (s *server) estimateJob(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[ai.CreateJobInput](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	estimate, err := s.service.EstimateJob(userID(r), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, estimate)
}
