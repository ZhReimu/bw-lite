package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"strings"

	"bw-lite/internal/logger"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/hkdf"
	"golang.org/x/crypto/pbkdf2"
)

// ParseEncString 解析 Bitwarden 加密字符串
// 格式: "<type>.<iv>|<ciphertext>|<mac>"
// Type 0: AesCbc256_B64
// Type 2: AesCbc256_HmacSha256_B64
func ParseEncString(enc string) (encType int, iv, ciphertext, mac []byte, err error) {
	if enc == "" || enc == "null" {
		return 0, nil, nil, nil, errors.New("加密字符串为空")
	}

	// 分割: type.iv|ciphertext|mac
	prefix, rest, found := strings.Cut(enc, "|")
	if !found {
		return 0, nil, nil, nil, fmt.Errorf("无效的加密字符串格式: 缺少 |")
	}

	typeStr, ivB64, found := strings.Cut(prefix, ".")
	if !found {
		return 0, nil, nil, nil, fmt.Errorf("无效的加密字符串格式: 缺少类型前缀")
	}

	switch typeStr {
	case "0":
		encType = 0
	case "2":
		encType = 2
	default:
		return 0, nil, nil, nil, fmt.Errorf("不支持的加密类型: %s", typeStr)
	}

	iv, err = decodeB64(ivB64)
	if err != nil {
		return 0, nil, nil, nil, fmt.Errorf("解码 IV 失败: %w", err)
	}

	parts := strings.SplitN(rest, "|", 2)

	ciphertext, err = decodeB64(parts[0])
	if err != nil {
		return 0, nil, nil, nil, fmt.Errorf("解码密文失败: %w", err)
	}

	if len(parts) == 2 && parts[1] != "" {
		mac, err = decodeB64(parts[1])
		if err != nil {
			return 0, nil, nil, nil, fmt.Errorf("解码 MAC 失败: %w", err)
		}
	}

	logger.Debug("[crypto] ParseEncString: type=%d, ivLen=%d, ctLen=%d, macLen=%d",
		encType, len(iv), len(ciphertext), len(mac))

	return encType, iv, ciphertext, mac, nil
}

// decodeB64 解码 base64 字符串，兼容标准编码、URL 编码和无填充
func decodeB64(s string) ([]byte, error) {
	// 优先尝试标准编码
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	// 尝试 URL 编码
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	// 尝试无填充标准编码
	if b, err := base64.StdEncoding.WithPadding(base64.NoPadding).DecodeString(s); err == nil {
		return b, nil
	}
	// 尝试无填充 URL 编码
	b, err := base64.URLEncoding.WithPadding(base64.NoPadding).DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("base64 解码失败: %w", err)
	}
	return b, nil
}

// DecryptEncString 解密 Bitwarden EncString
// encKey: 对称加密密钥（Type 2 需要 64 字节: 32 AES + 32 HMAC）
func DecryptEncString(enc string, encKey []byte) ([]byte, error) {
	if enc == "" || enc == "null" {
		return nil, nil
	}

	encType, iv, ciphertext, mac, err := ParseEncString(enc)
	if err != nil {
		return nil, err
	}

	logger.Debug("[crypto] DecryptEncString: encType=%d, encKeyLen=%d", encType, len(encKey))

	switch encType {
	case 0:
		if len(encKey) < 32 {
			return nil, errors.New("AES 密钥长度不足")
		}
		return decryptAesCbc(encKey[:32], iv, ciphertext)

	case 2:
		if len(encKey) < 64 {
			return nil, errors.New("密钥长度不足（Type 2 需要 64 字节）")
		}

		aesKey := encKey[:32]
		macKey := encKey[32:]

		logger.Debug("[crypto] Type2: aesKey(hex)=%s, macKey(hex)=%s",
			hex.EncodeToString(aesKey), hex.EncodeToString(macKey))
		logger.Debug("[crypto] Type2: iv(hex)=%s, ctLen=%d, mac(hex)=%s",
			hex.EncodeToString(iv), len(ciphertext), hex.EncodeToString(mac))

		computedMac := computeHmac(macKey, iv, ciphertext)
		logger.Debug("[crypto] Type2: computedMac(hex)=%s", hex.EncodeToString(computedMac))

		if !hmac.Equal(computedMac, mac) {
			logger.Debug("[crypto] HMAC 不匹配！")
			logger.Debug("[crypto]   期望 MAC: %s", hex.EncodeToString(mac))
			logger.Debug("[crypto]   计算 MAC: %s", hex.EncodeToString(computedMac))
			return nil, errors.New("HMAC 验证失败：数据可能被篡改")
		}
		return decryptAesCbc(aesKey, iv, ciphertext)

	default:
		return nil, fmt.Errorf("不支持的加密类型: %d", encType)
	}
}

// decryptAesCbc AES-256-CBC 解密 + PKCS7 去填充
func decryptAesCbc(key, iv, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("创建 AES cipher 失败: %w", err)
	}

	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("密文长度不是块大小的整数倍: %d", len(ciphertext))
	}

	pt := make([]byte, len(ciphertext))
	mode := cipher.NewCBCDecrypter(block, iv)
	mode.CryptBlocks(pt, ciphertext)

	return pkcs7Unpad(pt), nil
}

// computeHmac 计算 HMAC-SHA-256(macKey, iv || ciphertext)
func computeHmac(macKey, iv, ciphertext []byte) []byte {
	h := hmac.New(sha256.New, macKey)
	h.Write(iv)
	h.Write(ciphertext)
	return h.Sum(nil)
}

// pkcs7Unpad PKCS7 去填充
func pkcs7Unpad(data []byte) []byte {
	if len(data) == 0 {
		return data
	}
	padding := int(data[len(data)-1])
	if padding <= 0 || padding > aes.BlockSize {
		return data
	}
	for i := len(data) - padding; i < len(data); i++ {
		if int(data[i]) != padding {
			return data
		}
	}
	return data[:len(data)-padding]
}

// DeriveMasterKeyPBKDF2 使用 PBKDF2-SHA256 派生主密钥
// email 必须先 trim + toLowerCase
func DeriveMasterKeyPBKDF2(password, email string, iterations int) []byte {
	key := pbkdf2.Key([]byte(password), []byte(email), iterations, 32, sha256.New)
	logger.Debug("[crypto] PBKDF2 派生: iterations=%d, keyLen=%d, key(hex)=%s",
		iterations, len(key), hex.EncodeToString(key))
	return key
}

// DeriveMasterKeyArgon2 使用 Argon2id 派生主密钥
// email 必须先 trim + toLowerCase
func DeriveMasterKeyArgon2(password, email string, memory, iterations, parallelism uint32) []byte {
	key := argon2.IDKey([]byte(password), []byte(email), iterations, memory, uint8(parallelism), 32)
	logger.Debug("[crypto] Argon2id 派生: memory=%d, iterations=%d, parallelism=%d, keyLen=%d",
		memory, iterations, parallelism, len(key))
	return key
}

// DeriveMasterPasswordHash 使用 PBKDF2-SHA256 派生主密码哈希（用于 API 认证）
func DeriveMasterPasswordHash(masterKey []byte, password string) string {
	hash := pbkdf2.Key(masterKey, []byte(password), 1, 32, sha256.New)
	result := base64.StdEncoding.EncodeToString(hash)
	logger.Debug("[crypto] MasterPasswordHash: %s...", result[:20])
	return result
}

// StretchKey 使用 HKDF-Expand 扩展主密钥为 64 字节
// Bitwarden 标准方式: HKDF-Expand(SHA-256, key, "enc", 32) || HKDF-Expand(SHA-256, key, "mac", 32)
func StretchKey(key []byte) []byte {
	encKey := hkdfExpand(sha256.New, key, []byte("enc"), 32)
	macKey := hkdfExpand(sha256.New, key, []byte("mac"), 32)

	result := make([]byte, 64)
	copy(result[:32], encKey)
	copy(result[32:], macKey)

	logger.Debug("[crypto] StretchKey: input(hex)=%s", hex.EncodeToString(key))
	logger.Debug("[crypto] StretchKey: encKey(hex)=%s", hex.EncodeToString(encKey))
	logger.Debug("[crypto] StretchKey: macKey(hex)=%s", hex.EncodeToString(macKey))

	return result
}

// StretchKeyHMAC 使用 HMAC 方式扩展密钥（Bitwarden 旧版兼容）
func StretchKeyHMAC(key []byte) []byte {
	encHmac := hmac.New(sha256.New, key)
	encHmac.Write([]byte("enc"))
	left := encHmac.Sum(nil)

	macHmac := hmac.New(sha256.New, key)
	macHmac.Write([]byte("mac"))
	right := macHmac.Sum(nil)

	result := append(left, right...)

	logger.Debug("[crypto] StretchKeyHMAC: input(hex)=%s", hex.EncodeToString(key))
	logger.Debug("[crypto] StretchKeyHMAC: encKey(hex)=%s", hex.EncodeToString(left))
	logger.Debug("[crypto] StretchKeyHMAC: macKey(hex)=%s", hex.EncodeToString(right))

	return result
}

// hkdfExpand 使用标准库 golang.org/x/crypto/hkdf 实现 HKDF-Expand
func hkdfExpand(hashFn func() hash.Hash, prk, info []byte, length int) []byte {
	r := hkdf.Expand(hashFn, prk, info)
	result := make([]byte, length)
	_, err := r.Read(result)
	if err != nil {
		logger.Info("[crypto] hkdfExpand 读取失败: %v", err)
		return nil
	}
	return result
}

// MakeSessionKey 从主密钥派生会话密钥（HMAC-SHA-512）
func MakeSessionKey(masterKey []byte) []byte {
	h := hmac.New(sha512.New, masterKey)
	h.Write([]byte("session"))
	return h.Sum(nil)
}
