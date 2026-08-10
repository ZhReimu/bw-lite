package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	appcrypto "bw-lite/internal/crypto"
	"bw-lite/internal/vault"
	"bw-lite/internal/vaultcache"

	"golang.org/x/crypto/ssh"
)

func TestLoginFallsBackToEncryptedCacheOnServerFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	const email = "user@example.com"
	const password = "offline-password"
	root := t.TempDir()
	application := NewApp("test")
	application.cacheMgr = vaultcache.NewManagerAt(filepath.Join(root, "data"))
	cache := offlineTestCache(t, server.URL, email, password)
	if err := application.cacheMgr.Save(cache); err != nil {
		t.Fatal(err)
	}

	response := application.Login(LoginRequest{ServerURL: server.URL, Email: email, Password: password})
	if !response.Success {
		t.Fatalf("离线登录失败: %s", response.Error)
	}
	state := application.LoadKeys()
	if !state.LoggedIn || !state.Offline || state.KeyCount != 1 || state.CacheSource != vaultcache.SourceRemote {
		t.Fatalf("离线状态不正确: %#v", state)
	}
	state, err := application.SetRemember(true)
	if err != nil || !state.Remember {
		t.Fatalf("保存记住授权失败: %#v, %v", state, err)
	}
	restarted := NewApp("test")
	restarted.cacheMgr = vaultcache.NewManagerAt(filepath.Join(root, "data"))
	saved, err := restarted.GetSavedSession()
	if err != nil || saved == nil || saved.Email != email || !restarted.GetState().Remember {
		t.Fatalf("重启后未恢复账号配置和记住授权: %#v, %#v, %v", saved, restarted.GetState(), err)
	}
	if response := application.Login(LoginRequest{ServerURL: server.URL, Email: email, Password: "wrong"}); response.Success {
		t.Fatal("错误密码不应通过缓存登录")
	}
	application.Logout()
	if got, err := application.cacheMgr.Load(); err != nil || got != nil {
		t.Fatalf("登出未清理缓存: %#v, %v", got, err)
	}
}

func TestLoginFallsBackToEncryptedCacheOnAuthenticationFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "authentication unavailable", http.StatusUnauthorized)
	}))
	defer server.Close()

	const email = "user@example.com"
	const password = "offline-password"
	root := t.TempDir()
	application := NewApp("test")
	application.cacheMgr = vaultcache.NewManagerAt(filepath.Join(root, "data"))
	if err := application.cacheMgr.Save(offlineTestCache(t, server.URL, email, password)); err != nil {
		t.Fatal(err)
	}

	response := application.Login(LoginRequest{ServerURL: server.URL, Email: email, Password: password})
	if !response.Success {
		t.Fatalf("远端认证失败后未使用本地缓存: %s", response.Error)
	}
	state := application.LoadKeys()
	if !state.LoggedIn || !state.Offline || state.KeyCount != 1 {
		t.Fatalf("离线状态不正确: %#v", state)
	}
}

func offlineTestCache(t *testing.T, serverURL, email, password string) *vaultcache.Cache {
	t.Helper()
	masterKey := appcrypto.DeriveMasterKeyPBKDF2(password, email, 1000)
	userKey := []byte("0123456789abcdef0123456789abcdef")
	encryptedUserKey := encryptOfflineTestValue(t, userKey, appcrypto.StretchKey(masterKey))
	vaultKey := appcrypto.StretchKey(userKey)
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privateBlock, err := ssh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		t.Fatal(err)
	}
	sshPublic, err := ssh.NewPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	cipherEntry := vault.Cipher{
		ID:   "key-1",
		Type: 5,
		Name: encryptOfflineTestValue(t, []byte("offline-key"), vaultKey),
		SshKey: &vault.SshKeyData{
			PrivateKey:     encryptOfflineTestValue(t, pem.EncodeToMemory(privateBlock), vaultKey),
			PublicKey:      encryptOfflineTestValue(t, ssh.MarshalAuthorizedKey(sshPublic), vaultKey),
			KeyFingerprint: encryptOfflineTestValue(t, []byte(ssh.FingerprintSHA256(sshPublic)), vaultKey),
		},
	}
	return &vaultcache.Cache{
		Version: vaultcache.CurrentVersion, ServerURL: serverURL, Email: email,
		SyncedAt: time.Now().UTC(), Source: vaultcache.SourceRemote,
		KDF:              vaultcache.KDFConfig{Type: 0, Iterations: 1000},
		EncryptedUserKey: encryptedUserKey,
		Ciphers:          []vault.Cipher{cipherEntry},
	}
}

func encryptOfflineTestValue(t *testing.T, plaintext, key []byte) string {
	t.Helper()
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
	return "2." + base64.StdEncoding.EncodeToString(iv) + "|" + base64.StdEncoding.EncodeToString(ciphertext) + "|" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
