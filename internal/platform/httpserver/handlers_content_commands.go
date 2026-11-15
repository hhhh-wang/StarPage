package httpserver

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/hhhh-wang/starpage/internal/content"
)

func contentRequestKey(r *http.Request, explicit string) string {
	if explicit != "" {
		return explicit
	}
	if key := queryString(r, "requestKey", ""); key != "" {
		return key
	}
	requestID := middleware.GetReqID(r.Context())
	if _, err := content.NormalizeCommand(content.Command{Operation: "delete_work", WorkID: "request-key-validation", RequestKey: requestID}); err == nil {
		return requestID
	}
	digest := sha256.Sum256([]byte(requestID))
	return "request_" + hex.EncodeToString(digest[:])
}

func decodeContentOperation(w http.ResponseWriter, r *http.Request) (content.Command, error) {
	input := content.Command{RequestKey: contentRequestKey(r, "")}
	if r.ContentLength == 0 {
		return input, nil
	}
	options, err := decodeJSON[struct {
		RequestKey        string     `json:"requestKey,omitempty"`
		ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	}](w, r)
	if err != nil {
		return content.Command{}, err
	}
	input.RequestKey, input.ExpectedUpdatedAt = contentRequestKey(r, options.RequestKey), options.ExpectedUpdatedAt
	return input, nil
}

func (s *server) contentCommand(w http.ResponseWriter, r *http.Request) {
	key, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	value, err := s.service.ContentCommandContext(r.Context(), actorFrom(r), key)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, value)
}

func (s *server) orgMemberCommandResult(w http.ResponseWriter, r *http.Request) {
	key, err := requirePathParam(r, "requestKey")
	if err != nil {
		writeError(w, r, err)
		return
	}
	value, err := s.service.OrgMemberCommandResultContext(r.Context(), actorFrom(r), key)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeSuccess(w, r, http.StatusOK, value)
}
