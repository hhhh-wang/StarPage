package identity

import (
	"strings"
	"testing"
)

func TestPasswordVerificationRejectsMalformedRecord(t *testing.T) {
	password := strings.Repeat("x", 12)
	record, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(record, password) || VerifyPassword(record, password+"y") {
		t.Fatal("密码校验结果错误")
	}
	parts := strings.Split(record, "$")
	for _, malformed := range []string{
		"pbkdf2-sha256$1$$",
		strings.Join(parts[:3], "$") + "$",
		"pbkdf2-sha256$1$$" + parts[3],
		"pbkdf2-sha256$1$YQ$YQ",
		"pbkdf2-sha256$1000001$" + parts[2] + "$" + parts[3],
	} {
		if VerifyPassword(malformed, password) {
			t.Fatal("损坏的密码记录通过了验证")
		}
	}
}
