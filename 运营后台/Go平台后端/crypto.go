package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
)

// encPrefix 用于标识数据库中已加密的字段值。
// 以此前缀开头的值会被解密；否则视为历史明文直接返回（向后兼容）。
const encPrefix = "enc:"

var (
	encKeyOnce sync.Once
	encKey     []byte
)

// getEncryptionKey 获取 AES-256 加密密钥（32 字节）。
// 优先从环境变量 DATANEXUS_ENC_KEY 读取（支持 hex 或 base64 编码的 32 字节密钥），
// 若未设置则使用内置默认密钥（仅供开发环境，生产必须设置环境变量）。
func getEncryptionKey() []byte {
	encKeyOnce.Do(func() {
		raw := strings.TrimSpace(os.Getenv("DATANEXUS_ENC_KEY"))
		if raw != "" {
			// 尝试 hex 解码
			if len(raw) == 64 {
				decoded, err := hexDecode(raw)
				if err == nil && len(decoded) == 32 {
					encKey = decoded
					return
				}
			}
			// 尝试 base64 解码
			decoded, err := base64.StdEncoding.DecodeString(raw)
			if err == nil && len(decoded) == 32 {
				encKey = decoded
				return
			}
			// 如果不是编码格式，对原始字符串做 SHA-256 派生密钥
			hash := sha256.Sum256([]byte(raw))
			encKey = hash[:]
			return
		}
		// 开发环境默认密钥 — 生产环境必须设置 DATANEXUS_ENC_KEY
		hash := sha256.Sum256([]byte("datanexus-dev-encryption-key-do-not-use-in-production"))
		encKey = hash[:]
	})
	return encKey
}

// hexDecode 解码 hex 字符串
func hexDecode(s string) ([]byte, error) {
	if len(s)%2 != 0 {
		return nil, errors.New("invalid hex length")
	}
	result := make([]byte, len(s)/2)
	for i := 0; i < len(s); i += 2 {
		high, ok1 := hexNibble(s[i])
		low, ok2 := hexNibble(s[i+1])
		if !ok1 || !ok2 {
			return nil, errors.New("invalid hex character")
		}
		result[i/2] = high<<4 | low
	}
	return result, nil
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// encryptField 加密字符串字段。
// 返回 "enc:" + base64(nonce + ciphertext + tag) 格式的字符串。
// 空字符串输入返回空字符串（不加密空值）。
func encryptField(plaintext string) string {
	if plaintext == "" {
		return ""
	}

	key := getEncryptionKey()
	block, err := aes.NewCipher(key)
	if err != nil {
		return plaintext // 加密失败时返回明文（不应发生）
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return plaintext
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return plaintext
	}

	// Seal appends ciphertext+tag to nonce
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encPrefix + base64.StdEncoding.EncodeToString(sealed)
}

// decryptField 解密字符串字段。
// 如果值以 "enc:" 开头，则解密；否则视为历史明文直接返回（向后兼容）。
// 空字符串输入返回空字符串。
// 解密失败时返回空字符串（防止泄露部分数据）。
func decryptField(stored string) string {
	if stored == "" {
		return ""
	}

	if !strings.HasPrefix(stored, encPrefix) {
		// 历史明文数据，直接返回
		return stored
	}

	encoded := strings.TrimPrefix(stored, encPrefix)
	sealed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}

	key := getEncryptionKey()
	block, err := aes.NewCipher(key)
	if err != nil {
		return ""
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}

	nonceSize := gcm.NonceSize()
	if len(sealed) < nonceSize {
		return ""
	}

	nonce, ciphertext := sealed[:nonceSize], sealed[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return ""
	}

	return string(plaintext)
}

// encryptFields 批量加密字段（用于结构体更新时统一处理）。
func encryptFields(fields ...string) []string {
	result := make([]string, len(fields))
	for i, f := range fields {
		result[i] = encryptField(f)
	}
	return result
}
