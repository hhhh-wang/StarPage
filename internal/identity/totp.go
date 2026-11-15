package identity

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrTOTPCode = errors.New("动态验证码不正确、已使用或已过期")

func NewTOTPSecret() (string, error) {
	key := make([]byte, 20)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(key), nil
}

func totpKey(secret string) ([]byte, error) {
	secret = strings.TrimSpace(secret)
	if len(secret) < 32 || len(secret) > 128 || secret != strings.ToUpper(secret) {
		return nil, errors.New("动态验证密钥格式无效")
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(key) < 20 || len(key) > 80 {
		return nil, errors.New("动态验证密钥格式无效")
	}
	return key, nil
}

func totpAtCounter(key []byte, counter int64, digits int) string {
	var movingFactor [8]byte
	binary.BigEndian.PutUint64(movingFactor[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(movingFactor[:])
	digest := mac.Sum(nil)
	offset := digest[len(digest)-1] & 15
	value := binary.BigEndian.Uint32(digest[offset:offset+4]) & 0x7fffffff
	modulus := uint32(1_000_000)
	if digits == 8 {
		modulus = 100_000_000
	}
	return fmt.Sprintf("%0*d", digits, value%modulus)
}

func TOTPCode(secret string, at time.Time, digits int) (string, error) {
	if at.Unix() < 0 || digits != 6 && digits != 8 {
		return "", errors.New("动态验证时间或位数无效")
	}
	key, err := totpKey(secret)
	if err != nil {
		return "", err
	}
	return totpAtCounter(key, at.Unix()/30, digits), nil
}

// RFC 6238的30秒窗口允许相邻一步时钟偏差，已消费窗口不能再次通过。
func ConsumeTOTP(secret, code string, at time.Time, lastCounter int64) (int64, error) {
	if len(code) != 6 || at.Unix() < 0 || lastCounter < -1 {
		return -1, ErrTOTPCode
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return -1, ErrTOTPCode
		}
	}
	key, err := totpKey(secret)
	if err != nil {
		return -1, err
	}
	counter, matched := at.Unix()/30, int64(-1)
	for candidate := counter - 1; candidate <= counter+1; candidate++ {
		if candidate < 0 {
			continue
		}
		expected := totpAtCounter(key, candidate, 6)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 && candidate > lastCounter {
			matched = candidate
		}
	}
	if matched < 0 {
		return -1, ErrTOTPCode
	}
	return matched, nil
}
