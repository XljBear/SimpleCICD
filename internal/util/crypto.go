package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
)

// 应用内敏感字段（如 Registry 密码）的可逆加密。
// 密钥由固定应用盐派生，用于避免明文落库；不是针对数据库泄露的强防护。
var secretKey = sha256.Sum256([]byte("cicd-registry-secret-v1"))

// EncryptSecret 加密字符串，返回 base64 文本；空串原样返回。
func EncryptSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	block, err := aes.NewCipher(secretKey[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptSecret 解密 EncryptSecret 生成的文本；兼容历史明文数据。
func DecryptSecret(encoded string) string {
	if encoded == "" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return encoded // 历史明文
	}
	block, err := aes.NewCipher(secretKey[:])
	if err != nil {
		return encoded
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(raw) < gcm.NonceSize() {
		return encoded
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return encoded // 不是本加密格式，按明文处理
	}
	return string(plain)
}
