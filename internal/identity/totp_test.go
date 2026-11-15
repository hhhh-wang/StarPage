package identity

import (
	"errors"
	"testing"
	"time"
)

func TestTOTPRFC6238SHA1Vectors(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	for _, vector := range []struct {
		seconds int64
		code    string
	}{{59, "94287082"}, {1111111109, "07081804"}, {1111111111, "14050471"}, {1234567890, "89005924"}, {2000000000, "69279037"}, {20000000000, "65353130"}} {
		code, err := TOTPCode(secret, time.Unix(vector.seconds, 0), 8)
		if err != nil || code != vector.code {
			t.Fatal("RFC6238公开测试向量不匹配", vector.seconds, err)
		}
	}
}

func TestTOTPWindowConsumptionRejectsReplayAndLargeClockDrift(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	at := time.Unix(1800000000, 0)
	for _, delta := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		code, err := TOTPCode(secret, at.Add(delta), 6)
		if err != nil {
			t.Fatal(err)
		}
		counter, err := ConsumeTOTP(secret, code, at, -1)
		if err != nil || counter != at.Add(delta).Unix()/30 {
			t.Fatal("相邻窗口未正确校验", err)
		}
		if _, err := ConsumeTOTP(secret, code, at, counter); !errors.Is(err, ErrTOTPCode) {
			t.Fatal("同一动态码窗口可重复消费", err)
		}
	}
	old, _ := TOTPCode(secret, at.Add(-2*time.Minute), 6)
	if _, err := ConsumeTOTP(secret, old, at, -1); !errors.Is(err, ErrTOTPCode) {
		t.Fatal("接受了超过窗口的动态码", err)
	}
	for _, code := range []string{"", "12345", "1234567", "１２３４５６", "12345x"} {
		if _, err := ConsumeTOTP(secret, code, at, -1); !errors.Is(err, ErrTOTPCode) {
			t.Fatal("非法动态码格式被接受")
		}
	}
}

func TestMFACipherBindsAccountAndRejectsTampering(t *testing.T) {
	master, err := NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := NewMFACipher(master)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := NewTOTPSecret()
	first, err := cipher.Seal("admin-first", secret)
	if err != nil {
		t.Fatal(err)
	}
	second, err := cipher.Seal("admin-first", secret)
	if err != nil || first == second {
		t.Fatal("加密没有独立随机nonce", err)
	}
	plain, err := cipher.Open("admin-first", first)
	if err != nil || plain != secret {
		t.Fatal("本账号密钥不能解密", err)
	}
	if _, err := cipher.Open("admin-second", first); err == nil {
		t.Fatal("密文可交换至其他账号")
	}
	if _, err := cipher.Open("admin-first", first[:len(first)-4]+"AAAA"); err == nil {
		t.Fatal("篡改密文仍通过认证")
	}
	if _, err := NewMFACipher("short"); err == nil {
		t.Fatal("接受过短的加密主密钥")
	}
}
