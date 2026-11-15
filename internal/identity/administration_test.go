package identity

import (
	"strings"
	"testing"
	"time"
)

func TestAdministrationReasonAndDeletedAccount(t *testing.T) {
	for _, value := range []string{"", "  ", strings.Repeat("星", 201)} {
		if _, err := AdministrationReason(value); err == nil {
			t.Fatal("无效原因通过")
		}
	}
	if normalized, err := AdministrationReason(" 核对恢复 "); err != nil || normalized != "核对恢复" {
		t.Fatal("规范化错误")
	}
	deleted := time.Now()
	if _, err := ValidateStatusChange(User{DeletedAt: &deleted}, StatusActive, "核对恢复"); err == nil {
		t.Fatal("注销账号被恢复")
	}
}
