package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicSMSRejectsPrivateVerificationPurposesBeforeService(t *testing.T) {
	s := &server{}
	for _, purpose := range []string{"guardian_consent", "unexpected", " guardian_consent "} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"1`+strings.Repeat("0", 10)+`","purpose":"`+purpose+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.sendSMS(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("私有验证码用途未拒绝：%d", w.Code)
		}
	}
}
