package identity

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type AdminAccountInput struct {
	RequestKey  string `json:"requestKey,omitempty"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
	Role        string `json:"role"`
	DataScope   string `json:"dataScope"`
	TwoFactor   bool   `json:"twoFactor"`
	Reason      string `json:"reason"`
}

type AdminAccountPatch struct {
	RequestKey        string     `json:"requestKey,omitempty"`
	DisplayName       *string    `json:"displayName"`
	Role              *string    `json:"role"`
	DataScope         *string    `json:"dataScope"`
	Status            *string    `json:"status"`
	Password          *string    `json:"password"`
	TwoFactor         *bool      `json:"twoFactor"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
	Reason            string     `json:"reason"`
}

func ValidateAdminPassword(value string) error {
	if count := utf8.RuneCountInString(value); count < 8 || count > 128 {
		return errors.New("管理员密码需为 8–128 个字符")
	}
	return nil
}

func validateAdminFields(value Admin) error {
	if value.DisplayName == "" || utf8.RuneCountInString(value.DisplayName) > 30 {
		return errors.New("管理员姓名需为 1–30 个字符")
	}
	if len(AdminPermissions(value.Role)) == 0 {
		return errors.New("不支持的管理员角色")
	}
	if value.Status != StatusActive && value.Status != StatusDisabled {
		return errors.New("管理员状态无效")
	}
	if utf8.RuneCountInString(value.AllowDataScope) > 80 {
		return errors.New("范围备注不能超过 80 个字符")
	}
	return nil
}

func NormalizeAdminAccount(input AdminAccountInput) (AdminAccountInput, error) {
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	if len(input.Username) < 3 || len(input.Username) > 32 {
		return input, errors.New("管理员账号需为 3–32 个字符")
	}
	for _, r := range input.Username {
		if !(r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return input, errors.New("管理员账号只能包含字母、数字、下划线和短横线")
		}
	}
	input.DisplayName, input.Role, input.DataScope = strings.TrimSpace(input.DisplayName), strings.TrimSpace(input.Role), strings.TrimSpace(input.DataScope)
	if input.DataScope == "" {
		input.DataScope = "all"
	}
	var err error
	input.Reason, err = AdministrationReason(input.Reason)
	if err != nil {
		return input, err
	}
	if err := ValidateAdminPassword(input.Password); err != nil {
		return input, err
	}
	return input, validateAdminFields(Admin{DisplayName: input.DisplayName, Role: input.Role, Status: StatusActive, AllowDataScope: input.DataScope})
}

func PrepareAdminAccount(current Admin, patch AdminAccountPatch) (Admin, error) {
	next := current
	if patch.DisplayName != nil {
		next.DisplayName = strings.TrimSpace(*patch.DisplayName)
	}
	if patch.Role != nil {
		next.Role = strings.TrimSpace(*patch.Role)
	}
	if patch.DataScope != nil {
		next.AllowDataScope = strings.TrimSpace(*patch.DataScope)
		if next.AllowDataScope == "" {
			next.AllowDataScope = "all"
		}
	}
	if patch.Status != nil {
		next.Status = strings.TrimSpace(*patch.Status)
	}
	if patch.TwoFactor != nil {
		if !*patch.TwoFactor && current.TwoFactor {
			return current, errors.New("账号编辑不能关闭动态验证，请由本人在账号安全中验证后操作")
		}
		next.TwoFactor = *patch.TwoFactor
	}
	if patch.Password != nil {
		if err := ValidateAdminPassword(*patch.Password); err != nil {
			return current, err
		}
	}
	if err := validateAdminFields(next); err != nil {
		return current, err
	}
	next.Permissions = AdminPermissions(next.Role)
	return next, nil
}
