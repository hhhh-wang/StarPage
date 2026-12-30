package identity

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type AdminAccountCommands interface {
	RunAdminAccountCommand(context.Context, Actor, AdminAccountCommand, AdminAuthenticationRuntime) (*AdminAccountReceipt, error)
	LoadAdminAccountCommand(context.Context, Actor, string, AdminAuthenticationRuntime) (*AdminAccountReceipt, error)
}

type AdminAccountReceipt struct {
	RequestKey          string    `json:"requestKey"`
	Operation           string    `json:"operation"`
	AdminID             string    `json:"adminId"`
	Admin               Admin     `json:"admin"`
	PasswordReset       bool      `json:"passwordReset"`
	SessionsInvalidated bool      `json:"sessionsInvalidated"`
	CreatedAt           time.Time `json:"createdAt"`
}

// 原输入只用于生成带密钥的请求摘要。耗时的密码派生在取得数据库行锁前完成。
type AdminAccountCommand struct {
	AdminID      string
	RequestKey   string
	Digest       string
	PasswordHash string `json:"-"`
	create       *AdminAccountInput
	patch        *AdminAccountPatch
}

type AdminAccountChange struct {
	Receipt AdminAccountReceipt
	Factor  AdminMFAFactor
	Summary string
	Before  map[string]any
	After   map[string]any
}

func AdminAccountRequestKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "." || key == ".." {
		return "", apperr.BadRequest("原请求标识格式无效")
	}
	return NormalizeAdminMFARequestKey(key)
}

func NewAdminAccountCreate(actorID string, input AdminAccountInput, cipher *MFACipher) (AdminAccountCommand, error) {
	input, err := NormalizeAdminAccount(input)
	if err != nil {
		return AdminAccountCommand{}, apperr.BadRequest(err.Error())
	}
	input.RequestKey, err = AdminAccountRequestKey(input.RequestKey)
	if err != nil {
		return AdminAccountCommand{}, err
	}
	command := AdminAccountCommand{RequestKey: input.RequestKey, create: &input}
	err = command.prepare(actorID, input.Password, cipher)
	input.Password = ""
	return command, err
}

func NewAdminAccountUpdate(actorID, adminID string, input AdminAccountPatch, cipher *MFACipher) (AdminAccountCommand, error) {
	if adminID == "" {
		return AdminAccountCommand{}, apperr.BadRequest("管理员账号标识不能为空")
	}
	var err error
	input.RequestKey, err = AdminAccountRequestKey(input.RequestKey)
	if err != nil {
		return AdminAccountCommand{}, err
	}
	input.Reason, err = AdministrationReason(input.Reason)
	if err != nil {
		return AdminAccountCommand{}, apperr.BadRequest(err.Error())
	}
	// 摘要与实际落库必须使用同一份值，不能持有调用方可继续修改的补丁指针。
	input.DisplayName = copyAccountField(input.DisplayName)
	input.Role = copyAccountField(input.Role)
	input.DataScope = copyAccountField(input.DataScope)
	input.Status = copyAccountField(input.Status)
	input.TwoFactor = copyAccountField(input.TwoFactor)
	input.ExpectedUpdatedAt = copyAccountField(input.ExpectedUpdatedAt)
	var password string
	if input.Password != nil {
		password = *input.Password
		input.Password = &password
		if err := ValidateAdminPassword(password); err != nil {
			return AdminAccountCommand{}, apperr.BadRequest(err.Error())
		}
	}
	command := AdminAccountCommand{AdminID: adminID, RequestKey: input.RequestKey, patch: &input}
	err = command.prepare(actorID, password, cipher)
	input.Password = nil
	return command, err
}

func copyAccountField[T any](field *T) *T {
	if field == nil {
		return nil
	}
	value := *field
	return &value
}

func (c *AdminAccountCommand) prepare(actorID, password string, cipher *MFACipher) error {
	digest, err := cipher.RequestDigest(struct {
		Scope   string
		ActorID string
		AdminID string
		Create  *AdminAccountInput
		Patch   *AdminAccountPatch
	}{"admin.account.v1", actorID, c.AdminID, c.create, c.patch})
	if err != nil {
		return apperr.ServiceUnavailable("管理员账号请求暂时无法核对")
	}
	c.Digest = digest
	if password == "" {
		return nil
	}
	if strings.Contains(c.RequestKey, password) {
		return apperr.BadRequest("请使用独立的原请求标识")
	}
	c.PasswordHash, err = HashPassword(password)
	if err != nil {
		return apperr.Internal("准备管理员凭据失败")
	}
	if c.create != nil {
		c.create.Reason = strings.ReplaceAll(c.create.Reason, password, "***")
	} else {
		c.patch.Reason = strings.ReplaceAll(c.patch.Reason, password, "***")
	}
	return nil
}

func adminAccountAudit(account Admin) map[string]any {
	return map[string]any{
		"username": "***", "displayName": account.DisplayName, "role": account.Role,
		"status": account.Status, "dataScope": account.AllowDataScope, "twoFactor": account.TwoFactor,
	}
}

func (c AdminAccountCommand) Create(actor Actor, requireMFA bool, now time.Time) (*AdminAccountChange, error) {
	if c.create == nil || c.PasswordHash == "" {
		return nil, apperr.BadRequest("管理员创建请求无效")
	}
	input := c.create
	if input.Role == "super_admin" && actor.Role != "super_admin" {
		return nil, apperr.Forbidden("只有超级管理员可以创建超级管理员")
	}
	account := Admin{
		ID: idgen.New("adm"), Username: input.Username, DisplayName: input.DisplayName,
		Role: input.Role, Status: StatusActive, TwoFactor: input.TwoFactor || requireMFA,
		CreatedAt: now, UpdatedAt: now, Permissions: AdminPermissions(input.Role), AllowDataScope: input.DataScope,
	}
	factor := AdminMFAFactor{AdminID: account.ID, LastCounter: -1, Required: account.TwoFactor, UpdatedAt: now}
	account.TwoFactorMode = AdminMFAMode(factor)
	return &AdminAccountChange{
		Receipt: AdminAccountReceipt{RequestKey: c.RequestKey, Operation: "create", AdminID: account.ID, Admin: account, CreatedAt: now},
		Factor:  factor, Summary: "创建管理员：" + input.Reason, After: adminAccountAudit(account),
	}, nil
}

func (c AdminAccountCommand) Update(actor Actor, current Admin, factor AdminMFAFactor, activeSupers int, requireMFA bool, now time.Time) (*AdminAccountChange, error) {
	if c.patch == nil || current.ID != c.AdminID || factor.AdminID != current.ID {
		return nil, apperr.BadRequest("管理员更新请求无效")
	}
	input := c.patch
	if input.TwoFactor != nil && !*input.TwoFactor && (requireMFA || current.TwoFactor || factor.Required || factor.Ciphertext != "") {
		return nil, apperr.Forbidden("不能通过账号编辑关闭动态验证，请由账号本人验证后在账号安全中操作")
	}
	if current.Role == "super_admin" && actor.Role != "super_admin" {
		return nil, apperr.Forbidden("只有超级管理员可以修改超级管理员账号")
	}
	if current.TwoFactor != (factor.Required || factor.Ciphertext != "") ||
		current.TwoFactorMode != "" && current.TwoFactorMode != AdminMFAMode(factor) {
		return nil, apperr.ServiceUnavailable("管理员动态验证状态暂时无法核对")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, current.UpdatedAt) {
		return nil, apperr.Conflict("账号已被其他管理员修改，请重新读取后核对")
	}
	next, err := PrepareAdminAccount(current, *input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if next.Role == "super_admin" && actor.Role != "super_admin" {
		return nil, apperr.Forbidden("只有超级管理员可以授予超级管理员角色")
	}
	roleOrStatus := next.Role != current.Role || next.Status != current.Status
	if actor.AdminID == current.ID && roleOrStatus {
		return nil, apperr.Forbidden("不能修改自己的管理员角色或启停状态")
	}
	if current.Role == "super_admin" && current.Status == StatusActive && roleOrStatus && activeSupers <= 1 {
		return nil, apperr.Conflict("必须保留至少一个启用中的超级管理员")
	}
	next.UpdatedAt = timestamp.Next(current.UpdatedAt, now)
	if !factor.Required && (requireMFA || next.TwoFactor && !current.TwoFactor) {
		factor.Required = true
		factor.UpdatedAt = next.UpdatedAt
	}
	next.TwoFactor = factor.Required || factor.Ciphertext != ""
	next.TwoFactorMode = AdminMFAMode(factor)
	reset := c.PasswordHash != ""
	invalidate := reset || roleOrStatus || next.TwoFactor != current.TwoFactor || next.AllowDataScope != current.AllowDataScope
	if invalidate {
		if current.SessionVersion == math.MaxInt64 {
			return nil, apperr.Conflict("账号会话版本已达到上限")
		}
		next.SessionVersion++
	}
	after := adminAccountAudit(next)
	after["passwordReset"], after["sessionsInvalidated"] = reset, invalidate
	return &AdminAccountChange{
		Receipt: AdminAccountReceipt{
			RequestKey: c.RequestKey, Operation: "update", AdminID: next.ID, Admin: next,
			PasswordReset: reset, SessionsInvalidated: invalidate, CreatedAt: now,
		},
		Factor: factor, Summary: "更新管理员：" + input.Reason, Before: adminAccountAudit(current), After: after,
	}, nil
}
