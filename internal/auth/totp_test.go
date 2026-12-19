package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPVerify(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) < 16 {
		t.Fatalf("密钥过短: %s", secret)
	}
	now := time.Now()
	code, err := TOTPCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 6 {
		t.Fatalf("验证码不是6位: %s", code)
	}
	if !VerifyTOTP(secret, code) {
		t.Fatal("当前时间验证码校验失败")
	}
	// 前后一个窗口应通过
	prev, _ := TOTPCode(secret, now.Add(-30*time.Second))
	next, _ := TOTPCode(secret, now.Add(30*time.Second))
	if !VerifyTOTP(secret, prev) || !VerifyTOTP(secret, next) {
		t.Fatal("时间窗口容差失败")
	}
	// 错误验证码
	if VerifyTOTP(secret, "000000") && code != "000000" {
		t.Fatal("错误验证码被接受")
	}
	if VerifyTOTP(secret, "123") {
		t.Fatal("长度不足的验证码被接受")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, err := GenerateRecoveryCodes(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 {
		t.Fatalf("恢复码数量错误: %d", len(codes))
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 14 || strings.Count(c, "-") != 2 {
			t.Fatalf("恢复码格式错误: %s", c)
		}
		if seen[c] {
			t.Fatalf("恢复码重复: %s", c)
		}
		seen[c] = true
		// bcrypt 哈希可校验
		h, err := HashPassword(c)
		if err != nil || !CheckPassword(h, c) {
			t.Fatalf("恢复码哈希校验失败: %s", c)
		}
	}
}

func TestProvisionURI(t *testing.T) {
	uri := TOTPProvisionURI("ABC123", "test user", "CICD")
	for _, want := range []string{"otpauth://totp/", "secret=ABC123", "issuer=CICD", "digits=6", "period=30"} {
		if !strings.Contains(uri, want) {
			t.Fatalf("URI 缺少 %q: %s", want, uri)
		}
	}
}
