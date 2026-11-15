package httpserver

import "net/http"

func (s *server) adminModerationCommand(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	key, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	value, err := s.service.ModerationCommandContext(r.Context(), actorFrom(r), key)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, value)
}
