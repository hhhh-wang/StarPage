package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
)

func TestAssetContentSupportsRangeAndHead(t *testing.T) {
	asset := &media.Asset{Name: "test.wav", MimeType: "audio/wav", Status: "pending", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	for _, tc := range []struct {
		method, byteRange, wantBody string
		status                      int
	}{
		{http.MethodGet, "bytes=2-5", "2345", 206},
		{http.MethodGet, "", "0123456789", 200},
		{http.MethodHead, "", "", 200},
		{http.MethodGet, "bytes=50-60", "invalid range: failed to overlap\n", 416},
	} {
		r := httptest.NewRequest(tc.method, "/asset/content", nil)
		if tc.byteRange != "" {
			r.Header.Set("Range", tc.byteRange)
		}
		w := httptest.NewRecorder()
		serveAssetBytes(w, r, asset, []byte("0123456789"))
		if w.Code != tc.status || w.Body.String() != tc.wantBody {
			t.Fatalf("%s %s: %d %q", tc.method, tc.byteRange, w.Code, w.Body.String())
		}
		if tc.status < 400 && (w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("Accept-Ranges") != "bytes") {
			t.Fatal("缓存策略或 Range 头错误")
		}
	}
}
