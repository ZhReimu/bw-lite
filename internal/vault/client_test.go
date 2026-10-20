package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	appcrypto "bw-lite/internal/crypto"
)

func TestPreparePasswordLoginPreloginEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		legacyStatus int
		wantStatus   int
	}{
		{name: "Vaultwarden 1.37.4", status: http.StatusOK},
		{name: "旧版服务端", status: http.StatusNotFound, legacyStatus: http.StatusOK},
		{name: "认证失败不回退", status: http.StatusUnauthorized, wantStatus: http.StatusUnauthorized},
		{name: "限流不回退", status: http.StatusTooManyRequests, wantStatus: http.StatusTooManyRequests},
		{name: "服务故障不回退", status: http.StatusServiceUnavailable, wantStatus: http.StatusServiceUnavailable},
		{name: "旧接口失败", status: http.StatusNotFound, legacyStatus: http.StatusBadRequest, wantStatus: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.URL.Path)
				if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("prelogin 请求格式错误: %s, %s", r.Method, r.Header.Get("Content-Type"))
				}
				var req preloginRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email != "user@example.com" {
					t.Errorf("prelogin 邮箱错误: %#v, %v", req, err)
				}
				status := tc.status
				switch r.URL.Path {
				case "/vault/identity/accounts/prelogin":
				case "/vault/api/accounts/prelogin":
					status = tc.legacyStatus
				default:
					t.Errorf("意外请求地址: %s", r.URL.Path)
					status = http.StatusNotFound
				}
				w.WriteHeader(status)
				if status == http.StatusOK {
					fmt.Fprint(w, `{"kdf":0,"kdfIterations":1000,"kdfMemory":null,"kdfParallelism":null}`)
				}
			}))
			defer server.Close()

			client := NewClient(server.URL + "/vault/")
			email, key, hash, err := client.preparePasswordLogin(" User@Example.com ", "password")
			wantPaths := []string{"/vault/identity/accounts/prelogin"}
			if tc.status == http.StatusNotFound {
				wantPaths = append(wantPaths, "/vault/api/accounts/prelogin")
			}
			if !slices.Equal(paths, wantPaths) {
				t.Fatalf("请求路径错误: %v, 期望 %v", paths, wantPaths)
			}
			if tc.wantStatus != 0 {
				if httpErr, ok := errors.AsType[*HTTPError](err); !ok || httpErr.StatusCode != tc.wantStatus {
					t.Fatalf("未保留 prelogin 错误状态: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantKey := appcrypto.DeriveMasterKeyPBKDF2("password", "user@example.com", 1000)
			if email != "user@example.com" || !slices.Equal(key, wantKey) || hash != appcrypto.DeriveMasterPasswordHash(wantKey, "password") {
				t.Fatal("未使用服务端 KDF 参数和规范化邮箱派生登录凭据")
			}
		})
	}
}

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
