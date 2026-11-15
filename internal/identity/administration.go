package identity

import (
	"errors"
	"strings"
	"unicode/utf8"
)

func AdministrationReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 200 {
		return "", errors.New("请填写 1-200 个字符的操作原因")
	}
	return reason, nil
}

func ValidateStatusChange(user User, status, reason string) (string, error) {
	if status != StatusActive && status != StatusDisabled {
		return "", errors.New("用户状态无效")
	}
	if user.DeletedAt != nil {
		return "", errors.New("已注销账号不能通过状态变更恢复")
	}
	return AdministrationReason(reason)
}
