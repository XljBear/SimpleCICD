package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"math/big"
	"strings"
	"time"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret 生成 20 字节随机密钥的 Base32 编码（供验证器 App 使用）。
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return b32.EncodeToString(b), nil
}

// TOTPCode 计算给定密钥在指定时间点的 6 位 TOTP（RFC 6238，SHA1/30s/6位）。
func TOTPCode(secret string, t time.Time) (string, error) {
	key, err := b32.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return "", err
	}
	counter := uint64(t.Unix() / 30)
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(buf)
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", code%1000000), nil
}

// VerifyTOTP 校验验证码，允许前后各 1 个时间窗口（±30 秒）的时钟偏差。
func VerifyTOTP(secret, code string) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	now := time.Now()
	for _, t := range []time.Time{now, now.Add(-30 * time.Second), now.Add(30 * time.Second)} {
		want, err := TOTPCode(secret, t)
		if err == nil && hmac.Equal([]byte(want), []byte(code)) {
			return true
		}
	}
	return false
}

// TOTPProvisionURI 生成 otpauth:// 二维码内容，供验证器 App 扫码绑定。
func TOTPProvisionURI(secret, username, issuer string) string {
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		urlQueryEscape(issuer), urlQueryEscape(username), secret, urlQueryEscape(issuer))
}

// GenerateRecoveryCodes 生成 n 个形如 XXXX-XXXX-XXXX 的紧急恢复码（明文），数据库中只存 bcrypt 哈希。
func GenerateRecoveryCodes(n int) ([]string, error) {
	out := make([]string, 0, n)
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 去掉易混淆字符
	for i := 0; i < n; i++ {
		var sb strings.Builder
		for g := 0; g < 3; g++ {
			if g > 0 {
				sb.WriteByte('-')
			}
			for j := 0; j < 4; j++ {
				idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
				if err != nil {
					return nil, err
				}
				sb.WriteByte(alphabet[idx.Int64()])
			}
		}
		out = append(out, sb.String())
	}
	return out, nil
}

func urlQueryEscape(s string) string {
	// otpauth URI 的 issuer/label 只需对少量字符转义，避免引入 net/url 依赖歧义
	r := strings.NewReplacer(" ", "%20", ":", "%3A", "/", "%2F", "?", "%3F", "&", "%26", "#", "%23")
	return r.Replace(s)
}
