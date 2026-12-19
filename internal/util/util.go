package util

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func Now() string { return time.Now().Format("2006-01-02 15:04:05") }

func ID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func Token() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------- 极简 JWT (HS256) ----------

type Claims struct {
	UserID   int64  `json:"uid"`
	Username string `json:"uname"`
	Role     string `json:"role"`
	Exp      int64  `json:"exp"`
	// Pending2FA 为 true 表示这是两步验证中间令牌，仅可用于完成 2FA 校验，不能访问业务接口
	Pending2FA bool `json:"p2fa,omitempty"`
}

func SignToken(c Claims, secret string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, _ := json.Marshal(c)
	p := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(header + "." + p))
	return header + "." + p + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func ParseToken(token, secret string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid token")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, errors.New("invalid signature")
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid payload")
	}
	var c Claims
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	if c.Exp < time.Now().Unix() {
		return nil, errors.New("token expired")
	}
	return &c, nil
}

// ---------- HTTP 帮助函数 ----------

func JSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type Resp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func OK(w http.ResponseWriter, data any) { JSON(w, 200, Resp{Code: 0, Message: "ok", Data: data}) }
func Fail(w http.ResponseWriter, code int, msg string) {
	JSON(w, code, Resp{Code: code, Message: msg})
}

func Body(r *http.Request, v any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func Int64(s string) int64 {
	var v int64
	_, _ = fmt.Sscanf(s, "%d", &v)
	return v
}

// ---------- 文件与命令路径 ----------

func EnsureDir(p string) error { return os.MkdirAll(p, 0o755) }

func Abs(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	wd, _ := os.Getwd()
	return filepath.Join(wd, p)
}

// WriteTempKey 把私钥写成 0600 的临时文件，供 ssh/git 使用
func WriteTempKey(dir, content string) (string, error) {
	if err := EnsureDir(dir); err != nil {
		return "", err
	}
	p := filepath.Join(dir, "key_"+ID())
	if err := os.WriteFile(p, []byte(strings.TrimRight(content, "\n")+"\n"), 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// SafeName 把名称收敛成可用于目录/容器名的字符串
func SafeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' || r == '/' {
			b.WriteRune('-')
		}
	}
	v := strings.Trim(b.String(), "-_")
	if v == "" {
		v = "app"
	}
	return v
}
