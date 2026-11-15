package app

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func profileServiceFixture() *Service {
	return &Service{
		users:           map[string]*identity.User{"owner-test": {ID: "owner-test", Phone: "1" + strings.Repeat("0", 10), Nickname: "原昵称", Bio: "原简介", Status: identity.StatusActive}},
		accounts:        map[string]*billing.Account{},
		userCredentials: map[string]credential{},
		smsCodes:        map[string]verificationCode{},
		sessionsByID:    map[string]*identity.SessionRecord{},
		revokedTokens:   map[string]time.Time{},
		notifications:   map[string]*identity.Notification{},
	}
}

func TestUpdateProfileValidatesBeforeMutation(t *testing.T) {
	s := profileServiceFixture()
	before := *s.users["owner-test"]
	nickname, invalid := "新昵称", strings.Repeat("星", 31)
	_, err := s.UpdateProfile("owner-test", PatchMeInput{Nickname: &nickname, ExportWatermark: &invalid})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Status != http.StatusBadRequest {
		t.Fatalf("校验结果错误：%v", err)
	}
	if !reflect.DeepEqual(before, *s.users["owner-test"]) {
		t.Fatal("无效水印导致部分资料写入")
	}
	if _, err := s.UpdateProfile("other-test", PatchMeInput{Nickname: &nickname}); err == nil {
		t.Fatal("不存在的用户更新了资料")
	}
	result, err := s.UpdateProfile("owner-test", PatchMeInput{Nickname: &nickname})
	if err != nil || result.Nickname != nickname {
		t.Fatal("合法修改未生效")
	}
	result.Nickname = "修改返回结果"
	if s.users["owner-test"].Nickname != nickname {
		t.Fatal("返回资料与内部状态共享")
	}
}

func TestProfileReadAndPatchConcurrent(t *testing.T) {
	s := profileServiceFixture()
	s.accounts["owner-test"] = &billing.Account{UserID: "owner-test"}
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 8; j++ {
				nickname := "星页创作者"
				if _, err := s.Profile("owner-test"); err != nil {
					t.Error(err)
				}
				if _, err := s.UpdateProfile("owner-test", PatchMeInput{Nickname: &nickname}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	group.Wait()
}

func TestPasswordResetRevokesOnlyOwnersSessions(t *testing.T) {
	s := profileServiceFixture()
	phone := s.users["owner-test"].Phone
	code := strings.Repeat("1", 6)
	s.smsCodes[phone+":reset"] = verificationCode{Code: code, ExpiresAt: time.Now().Add(time.Minute)}
	s.sessionsByID["old-session"] = &identity.SessionRecord{UserID: "owner-test", AccessJTI: "access-owner", RefreshJTI: "refresh-owner", ExpiresAt: time.Now().Add(time.Hour)}
	s.sessionsByID["other-session"] = &identity.SessionRecord{UserID: "other-test", AccessJTI: "access-other", RefreshJTI: "refresh-other", ExpiresAt: time.Now().Add(time.Hour)}
	s.users["owner-test"].FailedLoginAttempts = 5
	s.users["owner-test"].PasswordChangeRequired = true
	password := strings.Repeat("x", 12)
	if err := s.ResetPassword(ResetPasswordInput{Phone: phone, Code: code, NewPassword: password}); err != nil {
		t.Fatal(err)
	}
	if !identity.VerifyPassword(s.userCredentials["owner-test"].Hash, password) {
		t.Fatal("新密码未保存")
	}
	if s.sessionsByID["old-session"].RevokedAt == nil || len(s.revokedTokens) != 2 || s.sessionsByID["other-session"].RevokedAt != nil {
		t.Fatal("旧会话撤销范围错误")
	}
	if _, exists := s.smsCodes[phone+":reset"]; exists {
		t.Fatal("验证码未消费")
	}
	if s.users["owner-test"].FailedLoginAttempts != 0 || s.users["owner-test"].PasswordChangeRequired {
		t.Fatal("重置后保留了旧的登录锁定")
	}
}

func TestPasswordResetInvalidAttemptsDoNotChangeCredentials(t *testing.T) {
	s := profileServiceFixture()
	phone := s.users["owner-test"].Phone
	s.smsCodes[phone+":reset"] = verificationCode{Code: strings.Repeat("1", 6), ExpiresAt: time.Now().Add(time.Minute)}
	for attempt := 1; attempt <= 5; attempt++ {
		err := s.ResetPassword(ResetPasswordInput{Phone: phone, Code: strings.Repeat("2", 6), NewPassword: strings.Repeat("x", 12)})
		var appErr *apperr.Error
		if !errors.As(err, &appErr) {
			t.Fatalf("错误验证码被接受：%v", err)
		}
		if attempt == 5 && appErr.Status != http.StatusTooManyRequests {
			t.Fatal("未限制验证码尝试次数")
		}
	}
	if len(s.userCredentials) != 0 || len(s.notifications) != 0 {
		t.Fatal("失败修改了凭据或通知")
	}
	if _, exists := s.smsCodes[phone+":reset"]; exists {
		t.Fatal("五次失败后验证码仍然有效")
	}
}
