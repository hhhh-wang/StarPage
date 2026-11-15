package httpserver

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) mediaAssets(w http.ResponseWriter, r *http.Request) {
	assets, err := s.service.Assets(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, assets)
}

func (s *server) favoriteAssets(w http.ResponseWriter, r *http.Request) {
	assets, err := s.service.FavoriteAssets(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, assets)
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
	asset, body, err := s.service.AssetContentContext(r.Context(), mediaPrincipal(r), assetID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(asset.Name)))
	serveAssetBytes(w, r, asset, body)
}

func (s *server) assetThumbnail(w http.ResponseWriter, r *http.Request) {
	assetID, err := requirePathParam(r, "assetID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	asset, body, err := s.service.AssetThumbnailContext(r.Context(), mediaPrincipal(r), assetID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	serveAssetBytes(w, r, asset, body)
}

func serveAssetBytes(w http.ResponseWriter, r *http.Request, asset *media.Asset, body []byte) {
	w.Header().Set("Content-Type", asset.MimeType)
	w.Header().Set("Cache-Control", "private, no-store")
	// 标准 Range/HEAD 响应用于音视频拖动与断点下载，避免每次播放都重复返回整个文件。
	http.ServeContent(w, r, asset.Name, asset.CreatedAt, bytes.NewReader(body))
}

func (s *server) artwork(w http.ResponseWriter, r *http.Request) {
	filename, err := requirePathParam(r, "filename")
	if err != nil {
		writeError(w, r, err)
		return
	}
	id := strings.TrimSuffix(filename, ".svg")
	asset, body, err := s.service.ArtworkContext(r.Context(), mediaPrincipal(r), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	serveAssetBytes(w, r, asset, body)
}

func mediaPrincipal(r *http.Request) media.AccessPrincipal {
	principal := media.AccessPrincipal{Kind: media.AccessPublic}
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/admin/v1/media/"):
		principal.Kind, principal.Actor = media.AccessAdmin, actorFrom(r)
	case strings.HasPrefix(r.URL.Path, "/api/org/v1/media/"):
		principal.Kind, principal.Actor = media.AccessOrg, actorFrom(r)
	case strings.HasPrefix(r.URL.Path, "/api/v1/media/"):
		principal.Kind, principal.Actor = media.AccessUser, actorFrom(r)
	}
	return principal
}

func (s *server) downloadArtifact(w http.ResponseWriter, r *http.Request) {
	artifactID, err := requirePathParam(r, "artifactID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	artifact, body, err := s.service.ArtifactContext(r.Context(), actorFrom(r).UserID, artifactID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", artifact.MimeType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", artifact.Name))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
