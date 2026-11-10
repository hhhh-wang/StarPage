package httpserver

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) mediaAssets(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.Assets(userID(r)))
}

func (s *server) favoriteAssets(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, r, http.StatusOK, s.service.FavoriteAssets(userID(r)))
}

func (s *server) toggleAssetFavorite(w http.ResponseWriter, r *http.Request) {
	assetID, err := requirePathParam(r, "assetID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, appErr := s.service.ToggleAssetFavorite(userID(r), assetID)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}

func (s *server) uploadAsset(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeError(w, r, apperr.BadRequest("上传内容过大或格式不正确"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, apperr.BadRequest("请选择要上传的文件"))
		return
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, 10<<20+1))
	if err != nil {
		writeError(w, r, apperr.Internal("读取上传文件失败"))
		return
	}
	contentType := header.Header.Get("Content-Type")
	asset, err := s.service.UploadAsset(userID(r), header.Filename, contentType, body)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, asset)
}

func (s *server) createUploadTicket(w http.ResponseWriter, r *http.Request) {
	ticket, err := s.service.CreateUploadTicket(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusCreated, ticket)
}

func (s *server) createDirectUploadTicket(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		Filename    string `json:"filename"`
		ContentType string `json:"contentType"`
		Size        int64  `json:"size"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	ticket, appErr := s.service.CreateDirectUploadTicket(userID(r), input.Filename, input.ContentType, input.Size)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, ticket)
}

func (s *server) completeDirectUpload(w http.ResponseWriter, r *http.Request) {
	input, err := decodeJSON[struct {
		TicketID  string `json:"ticketId"`
		Signature string `json:"signature"`
		Size      int64  `json:"size"`
	}](w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	asset, appErr := s.service.CompleteDirectUpload(userID(r), input.TicketID, input.Signature, input.Size)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, asset)
}

// uploadWithTicket redeems a signed, single-use ticket. It still requires the
// authenticated owner, so a leaked URL alone cannot upload content.
func (s *server) uploadWithTicket(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeError(w, r, apperr.BadRequest("上传内容过大或格式不正确"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, apperr.BadRequest("请选择要上传的文件"))
		return
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, 10<<20+1))
	if err != nil {
		writeError(w, r, apperr.Internal("读取上传文件失败"))
		return
	}
	asset, appErr := s.service.UploadWithTicket(
		userID(r),
		firstNonEmptyString(r.Header.Get("X-Upload-Ticket"), r.FormValue("ticket")),
		firstNonEmptyString(r.Header.Get("X-Upload-Signature"), r.FormValue("signature")),
		header.Filename,
		header.Header.Get("Content-Type"),
		body,
	)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusCreated, asset)
}

func (s *server) deleteAsset(w http.ResponseWriter, r *http.Request) {
	assetID, err := requirePathParam(r, "assetID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.DeleteAsset(userID(r), assetID); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) assetContent(w http.ResponseWriter, r *http.Request) {
	assetID, err := requirePathParam(r, "assetID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	asset, body, err := s.service.AssetContent(assetID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", asset.MimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	if asset.Status == "pending" {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(asset.Name)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *server) assetThumbnail(w http.ResponseWriter, r *http.Request) {
	assetID, err := requirePathParam(r, "assetID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	asset, body, err := s.service.AssetThumbnail(assetID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", asset.MimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	if asset.Status == "pending" {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *server) artwork(w http.ResponseWriter, r *http.Request) {
	filename, err := requirePathParam(r, "filename")
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := strings.TrimSuffix(filename, ".svg")
	artwork, ok := s.service.Artwork(id)
	if !ok {
		writeError(w, r, apperr.NotFound("图片不存在"))
		return
	}
	w.Header().Set("Content-Type", artwork.MimeType)
	w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(artwork.Body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(artwork.Body)
}

func (s *server) downloadArtifact(w http.ResponseWriter, r *http.Request) {
	artifactID, err := requirePathParam(r, "artifactID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	artifact, body, ok := s.service.Artifact(artifactID)
	if !ok {
		writeError(w, r, apperr.NotFound("导出文件不存在或已过期"))
		return
	}
	if artifact.OwnerID != actorFrom(r).UserID {
		writeError(w, r, apperr.Forbidden("无权下载该导出文件"))
		return
	}
	w.Header().Set("Content-Type", artifact.MimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", artifact.Name))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
