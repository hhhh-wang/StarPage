package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

const (
	SMSLogin    = "login"
	SMSReset    = "reset"
	SMSGuardian = "guardian_consent"

	smsCooldown     = time.Minute
	smsLifetime     = 5 * time.Minute
	smsRetention    = 15 * time.Minute
	smsAttemptLimit = 5
)

type SMSRequest struct {
	RequestID      string
	IdempotencyKey string
}

func (r SMSRequest) normalize() (SMSRequest, error) {
	if r.RequestID == "" {
		r.RequestID = idgen.New("sms")
	}
	if r.IdempotencyKey == "" {
		r.IdempotencyKey = r.RequestID
	}
	for _, value := range []string{r.RequestID, r.IdempotencyKey} {
		if len(value) > 128 || strings.IndexFunc(value, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
			return r, apperr.BadRequest("短信请求标识无效")
		}
	}
	return r, nil
}

type SMSKey struct {
	Scope   string
	Purpose string
}

type SMSAction int

const (
	SMSUnchanged SMSAction = iota
	SMSReserved
	SMSUpdated
	SMSConsumed
)

// 同一手机号和用途的变更串行执行。错误尝试也要提交，外发在两次短事务之间进行。
type SMSChange func(*SMSState, time.Time) (SMSAction, error)

type SMSRepository interface {
	UpdateSMS(context.Context, SMSKey, SMSChange) error
}

type smsDispatch struct {
	ID     string    `json:"id"`
	Key    string    `json:"key"`
	At     time.Time `json:"at"`
	Status string    `json:"status"`
}

type SMSChallenge struct {
	ID         string    `json:"id"`
	Owner      string    `json:"owner"`
	Digest     string    `json:"digest,omitempty"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Failures   []string  `json:"failures,omitempty"`
	ConsumedBy string    `json:"consumedBy,omitempty"`
}

type SMSState struct {
	Requests []smsDispatch `json:"requests"`
	Active   *SMSChallenge `json:"active,omitempty"`
}

func (s *SMSState) PruneAt() time.Time {
	if len(s.Requests) == 0 {
		return time.Time{}
	}
	return s.Requests[len(s.Requests)-1].At.Add(smsRetention)
}

func (s *SMSState) usable(now time.Time) bool {
	return s.Active != nil && s.Active.Digest != "" && s.Active.ConsumedBy == "" &&
		s.Active.ExpiresAt.After(now) && len(s.Active.Failures) < smsAttemptLimit
}

func (s *SMSState) CanConsume(id, request string, now time.Time) bool {
	return s.usable(now) && s.Active.ID == id && !slices.Contains(s.Active.Failures, request)
}

func (s *SMSState) Consume(id, request string, now time.Time) bool {
	if !s.CanConsume(id, request, now) {
		return false
	}
	s.Active.ConsumedBy = request
	s.Active.Digest = ""
	return true
}

type MemorySMS struct {
	mu        sync.Mutex
	state     SMSState
	createdAt time.Time
}

func NewMemorySMS(now time.Time) *MemorySMS {
	return &MemorySMS{createdAt: now}
}

func (m *MemorySMS) Expired(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.createdAt.Add(smsRetention).After(now) && !m.state.PruneAt().After(now)
}

func (m *MemorySMS) UpdateSMS(ctx context.Context, _ SMSKey, change SMSChange) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := change(&m.state, time.Now().UTC())
	return err
}

func (v *SMSVerifier) digest(parts ...string) string {
	mac := hmac.New(sha256.New, v.secret)
	mac.Write([]byte("starpage.sms.v1\x00"))
	for _, part := range parts {
		mac.Write([]byte(part))
		mac.Write([]byte{0})
	}
	return hex.EncodeToString(mac.Sum(nil))
}

func (v *SMSVerifier) key(phone, purpose string) SMSKey {
	mode := "provider"
	if v.debug {
		mode = "debug"
	}
	return SMSKey{Scope: v.digest("scope", mode, purpose, phone), Purpose: purpose}
}

func SMSUnavailable() *apperr.Error {
	return apperr.New(503, 1505, "短信通道暂不可用，请稍后重试")
}

func smsError(err error) error {
	var business *apperr.Error
	if err == nil || errors.As(err, &business) {
		return err
	}
	return SMSUnavailable()
}

func (s *SMSState) reserve(now time.Time, dispatch smsDispatch) (SMSAction, error) {
	for _, previous := range s.Requests {
		if previous.Key != dispatch.Key || !previous.At.Add(smsRetention).After(now) {
			continue
		}
		switch previous.Status {
		case "failed":
			return SMSUnchanged, SMSUnavailable()
		case "pending":
			if previous.At.Add(smsCooldown).After(now) {
				return SMSUnchanged, apperr.TooManyRequests("验证码正在发送，请稍后再试")
			}
			return SMSUnchanged, apperr.CommitUnconfirmed()
		case "sent":
			if s.usable(now) && s.Active.ID == previous.ID {
				return SMSUnchanged, nil
			}
			return SMSUnchanged, apperr.Conflict("该请求的验证码已失效，请重新获取")
		}
	}
	if n := len(s.Requests); n > 0 && s.Requests[n-1].At.Add(smsCooldown).After(now) {
		return SMSUnchanged, apperr.TooManyRequests("验证码发送过于频繁，请稍后再试")
	}
	s.Requests = slices.DeleteFunc(s.Requests, func(r smsDispatch) bool { return !r.At.Add(smsRetention).After(now) })
	dispatch.At = now
	s.Requests = append(s.Requests, dispatch)
	return SMSReserved, nil
}

func (v *SMSVerifier) Send(ctx context.Context, repo SMSRepository, phone, purpose, owner string, request SMSRequest) (map[string]any, error) {
	if !v.Available() || repo == nil {
		return nil, SMSUnavailable()
	}
	request, err := request.normalize()
	if err != nil {
		return nil, err
	}
	scope := v.key(phone, purpose)
	subject := v.digest("owner", scope.Scope, owner)
	dispatch := smsDispatch{
		ID: rand.Text(), Key: v.digest("send", subject, request.IdempotencyKey), Status: "pending",
	}
	value, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return nil, SMSUnavailable()
	}
	code := fmt.Sprintf("%06d", value.Int64())
	expiresIn := int(smsLifetime / time.Second)
	var reserved bool
	err = repo.UpdateSMS(ctx, scope, func(state *SMSState, now time.Time) (SMSAction, error) {
		action, err := state.reserve(now, dispatch)
		reserved = action == SMSReserved
		if err == nil && !reserved {
			remaining := state.Active.ExpiresAt.Sub(now)
			expiresIn = int((remaining + time.Second - 1) / time.Second)
		}
		return action, err
	})
	if err != nil {
		return nil, smsError(err)
	}
	response := map[string]any{"expiresIn": expiresIn, "message": "验证码已发送"}
	if !reserved {
		return response, nil
	}

	accepted := v.deliver(ctx, smsMessage{
		Phone: phone, Purpose: purpose, Code: code, ExpiresIn: expiresIn,
		RequestID: request.RequestID, IdempotencyKey: dispatch.ID,
	})
	// 即便客户端已断开也确认本次结果。迟到回执不能覆盖后续请求，失败保留上一条有效码。
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err = repo.UpdateSMS(settle, scope, func(state *SMSState, now time.Time) (SMSAction, error) {
		if len(state.Requests) == 0 {
			return SMSUnchanged, apperr.CommitUnconfirmed()
		}
		last := &state.Requests[len(state.Requests)-1]
		if last.ID != dispatch.ID || last.Status != "pending" || !last.At.Add(smsCooldown).After(now) {
			return SMSUnchanged, apperr.CommitUnconfirmed()
		}
		if !accepted {
			last.Status = "failed"
			return SMSUpdated, SMSUnavailable()
		}
		last.Status = "sent"
		state.Active = &SMSChallenge{
			ID: dispatch.ID, Owner: subject, Digest: v.digest("code", subject, dispatch.ID, code),
			ExpiresAt: now.Add(smsLifetime),
		}
		return SMSUpdated, nil
	})
	if err != nil {
		if accepted {
			return nil, apperr.CommitUnconfirmed()
		}
		return nil, smsError(err)
	}
	if v.debug {
		response["devCode"] = code
	}
	return response, nil
}

func ValidSMSCode(code string) bool {
	return len(code) == 6 && strings.Trim(code, "0123456789") == ""
}

func (v *SMSVerifier) Verify(ctx context.Context, repo SMSRepository, phone, purpose, owner, code string, request SMSRequest) error {
	return v.verify(ctx, repo, phone, purpose, owner, code, request, nil)
}

// 先验证持码人再反馈账号状态。重置无法执行时，内存模式和数据库模式都保留有效码。
func (v *SMSVerifier) VerifyPasswordReset(ctx context.Context, repo SMSRepository, phone, code string, user *User, request SMSRequest) error {
	var owner string
	var denied error
	if user == nil {
		denied = apperr.NotFound("账号不存在")
	} else {
		owner = user.ID
		if user.Status != StatusActive || user.DeletedAt != nil {
			denied = apperr.Forbidden("账号状态无效")
		}
	}
	return v.verify(ctx, repo, phone, SMSReset, owner, code, request, denied)
}

func (v *SMSVerifier) verify(ctx context.Context, repo SMSRepository, phone, purpose, owner, code string, request SMSRequest, denied error) error {
	if !v.Available() || repo == nil {
		return SMSUnavailable()
	}
	request, err := request.normalize()
	if err != nil {
		return err
	}
	scope := v.key(phone, purpose)
	subject := v.digest("owner", scope.Scope, owner)
	attempt := v.digest("verify", subject, request.IdempotencyKey)
	invalid := apperr.Unauthorized("验证码无效或已过期")
	if purpose == SMSGuardian {
		invalid = apperr.BadRequest("验证码无效或已过期")
	}
	err = repo.UpdateSMS(ctx, scope, func(state *SMSState, now time.Time) (SMSAction, error) {
		active := state.Active
		if active == nil || active.Owner != subject {
			return SMSUnchanged, invalid
		}
		if active.ConsumedBy == attempt || slices.Contains(active.Failures, attempt) {
			return SMSUnchanged, apperr.Conflict("该验证请求已处理，请使用新请求")
		}
		if !state.usable(now) {
			return SMSUnchanged, invalid
		}
		expected := v.digest("code", subject, active.ID, code)
		if !hmac.Equal([]byte(active.Digest), []byte(expected)) {
			active.Failures = append(active.Failures, attempt)
			if len(active.Failures) >= smsAttemptLimit {
				active.Digest = ""
				return SMSUpdated, apperr.TooManyRequests("验证码错误次数过多，请重新获取")
			}
			return SMSUpdated, invalid
		}
		if denied != nil {
			return SMSUnchanged, denied
		}
		if !state.Consume(active.ID, attempt, now) {
			return SMSUnchanged, invalid
		}
		return SMSConsumed, nil
	})
	return smsError(err)
}
