package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"testing"

	appcrypto "bw-lite/internal/crypto"
)

func TestUnlockWithMaterialAndDecryptSSHKeys(t *testing.T) {
	const email = "user@example.com"
	const password = "correct horse battery staple"
	const salt = "custom-master-password-salt"
	masterKey := appcrypto.DeriveMasterKeyPBKDF2(password, salt, 1000)
	userKey := []byte("0123456789abcdef0123456789abcdef")
	encryptedUserKey := encryptType2(t, userKey, appcrypto.StretchKey(masterKey))
	client := NewClient("https://vault.example")
	material := LoginMaterial{
		KDF:              KDFConfig{Type: 0, Iterations: 1000},
		Salt:             salt,
		EncryptedUserKey: encryptedUserKey,
	}
	if err := client.UnlockWithMaterial(email, password, material); err != nil {
		t.Fatal(err)
	}
	vaultKey := appcrypto.StretchKey(userKey)
	ciphers := []Cipher{{
		ID: "key-1", Type: 5,
		Name: encryptType2(t, []byte("work-key"), vaultKey),
		SshKey: &SshKeyData{
			PrivateKey:     encryptType2(t, []byte("private"), vaultKey),
			PublicKey:      encryptType2(t, []byte("public"), vaultKey),
			KeyFingerprint: encryptType2(t, []byte("fingerprint"), vaultKey),
		},
	}}
	keys, err := client.DecryptSSHKeys(ciphers)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].Name != "work-key" || keys[0].PrivateKey != "private" {
		t.Fatalf("离线解密结果错误: %#v", keys)
	}

	wrongClient := NewClient("https://vault.example")
	if err := wrongClient.UnlockWithMaterial(email, "wrong password", material); err == nil {
		t.Fatal("错误主密码不应解锁成功")
	}
}

func TestIsOfflineEligible(t *testing.T) {
	if !IsOfflineEligible(&HTTPError{StatusCode: 503, Message: "unavailable"}) {
		t.Fatal("HTTP 503 应允许缓存兜底")
	}
	if IsOfflineEligible(&HTTPError{StatusCode: 401, Message: "unauthorized"}) {
		t.Fatal("HTTP 401 不应允许缓存兜底")
	}
	if !IsOfflineEligible(&url.Error{Op: "Get", URL: "https://vault.example", Err: fmt.Errorf("offline")}) {
		t.Fatal("网络错误应允许缓存兜底")
	}
}

func encryptType2(t *testing.T, plaintext, key []byte) string {
	t.Helper()
	if len(key) != 64 {
		t.Fatalf("测试加密密钥长度错误: %d", len(key))
	}
	iv := []byte("0123456789abcdef")
	padding := aes.BlockSize - len(plaintext)%aes.BlockSize
	padded := append(append([]byte(nil), plaintext...), make([]byte, padding)...)
	for i := len(padded) - padding; i < len(padded); i++ {
		padded[i] = byte(padding)
	}
	block, err := aes.NewCipher(key[:32])
	if err != nil {
		t.Fatal(err)
	}
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)
	mac := hmac.New(sha256.New, key[32:])
	mac.Write(iv)
	mac.Write(ciphertext)
	return "2." + base64.StdEncoding.EncodeToString(iv) + "|" +
		base64.StdEncoding.EncodeToString(ciphertext) + "|" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
