package sshagent

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"sync"
	"sync/atomic"
	"testing"

	"bw-lite/internal/vault"

	"golang.org/x/crypto/ssh"
)

func TestSignWithFlagsRememberAllowSkipsLaterConfirm(t *testing.T) {
	a, pub := newTestAgent(t)
	a.SetRememberAllow(true)

	var confirmCalls int32
	a.SetConfirmFunc(func(req SignRequest) bool {
		atomic.AddInt32(&confirmCalls, 1)
		return true
	})

	if _, err := a.Sign(pub, []byte("first")); err != nil {
		t.Fatalf("first sign failed: %v", err)
	}
	if _, err := a.Sign(pub, []byte("second")); err != nil {
		t.Fatalf("second sign failed: %v", err)
	}

	if got := atomic.LoadInt32(&confirmCalls); got != 1 {
		t.Fatalf("confirm calls = %d, want 1", got)
	}
}

func TestSetRememberAllowFalseClearsAutoApproved(t *testing.T) {
	a, pub := newTestAgent(t)
	a.SetRememberAllow(true)

	var confirmCalls int32
	a.SetConfirmFunc(func(req SignRequest) bool {
		atomic.AddInt32(&confirmCalls, 1)
		return true
	})

	if _, err := a.Sign(pub, []byte("first")); err != nil {
		t.Fatalf("first sign failed: %v", err)
	}

	a.SetRememberAllow(false)

	if _, err := a.Sign(pub, []byte("second")); err != nil {
		t.Fatalf("second sign failed: %v", err)
	}

	if got := atomic.LoadInt32(&confirmCalls); got != 2 {
		t.Fatalf("confirm calls = %d, want 2", got)
	}
}

func TestSignWithFlagsRemembersWhenEnabledDuringConfirm(t *testing.T) {
	a, pub := newTestAgent(t)

	confirmEntered := make(chan struct{})
	allowConfirm := make(chan struct{})
	var confirmCalls int32
	a.SetConfirmFunc(func(req SignRequest) bool {
		atomic.AddInt32(&confirmCalls, 1)
		close(confirmEntered)
		<-allowConfirm
		return true
	})

	signErr := make(chan error, 1)
	go func() {
		_, err := a.Sign(pub, []byte("first"))
		signErr <- err
	}()

	<-confirmEntered
	a.SetRememberAllow(true)
	close(allowConfirm)

	if err := <-signErr; err != nil {
		t.Fatalf("first sign failed: %v", err)
	}
	if _, err := a.Sign(pub, []byte("second")); err != nil {
		t.Fatalf("second sign failed: %v", err)
	}

	if got := atomic.LoadInt32(&confirmCalls); got != 1 {
		t.Fatalf("confirm calls = %d, want 1", got)
	}
}

func TestSignWithFlagsDoesNotRememberWhenDisabledDuringConfirm(t *testing.T) {
	a, pub := newTestAgent(t)
	a.SetRememberAllow(true)

	confirmEntered := make(chan struct{})
	allowConfirm := make(chan struct{})
	var closeOnce sync.Once
	var confirmCalls int32
	a.SetConfirmFunc(func(req SignRequest) bool {
		atomic.AddInt32(&confirmCalls, 1)
		closeOnce.Do(func() {
			close(confirmEntered)
			<-allowConfirm
		})
		return true
	})

	signErr := make(chan error, 1)
	go func() {
		_, err := a.Sign(pub, []byte("first"))
		signErr <- err
	}()

	<-confirmEntered
	a.SetRememberAllow(false)
	close(allowConfirm)

	if err := <-signErr; err != nil {
		t.Fatalf("first sign failed: %v", err)
	}
	if _, err := a.Sign(pub, []byte("second")); err != nil {
		t.Fatalf("second sign failed: %v", err)
	}

	if got := atomic.LoadInt32(&confirmCalls); got != 2 {
		t.Fatalf("confirm calls = %d, want 2", got)
	}
}

func TestReplaceKeysUsesStableFavoriteNameFingerprintOrder(t *testing.T) {
	input := []struct {
		name     string
		favorite bool
	}{
		{name: "zeta"},
		{name: "beta", favorite: true},
		{name: "alpha"},
		{name: "Alpha", favorite: true},
	}
	keys := make([]vault.DecryptedSSHKey, 0, len(input))
	for _, item := range input {
		keys = append(keys, newDecryptedTestKey(t, item.name, item.favorite))
	}

	a := NewBwAgent(nil)
	if err := a.ReplaceKeys(keys); err != nil {
		t.Fatal(err)
	}
	want := []string{"Alpha", "beta", "alpha", "zeta"}
	assertKeyOrder(t, a, want)
	a.SetRememberAllow(true)
	assertKeyOrder(t, a, want)
	a.SetRememberAllow(false)
	assertKeyOrder(t, a, want)
}

func assertKeyOrder(t *testing.T, a *BwAgent, want []string) {
	t.Helper()
	uiKeys := a.KeyList()
	agentKeys, err := a.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(uiKeys) != len(want) || len(agentKeys) != len(want) {
		t.Fatalf("密钥数量不正确: ui=%d agent=%d", len(uiKeys), len(agentKeys))
	}
	for i, name := range want {
		if uiKeys[i].Name != name || agentKeys[i].Comment != name {
			t.Fatalf("位置 %d 顺序不正确: ui=%q agent=%q want=%q", i, uiKeys[i].Name, agentKeys[i].Comment, name)
		}
	}
}

func newDecryptedTestKey(t *testing.T, name string, favorite bool) vault.DecryptedSSHKey {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		t.Fatal(err)
	}
	sshPublic, err := ssh.NewPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	return vault.DecryptedSSHKey{
		Name:       name,
		Favorite:   favorite,
		PrivateKey: string(pem.EncodeToMemory(block)),
		PublicKey:  string(ssh.MarshalAuthorizedKey(sshPublic)),
	}
}

func newTestAgent(t *testing.T) (*BwAgent, ssh.PublicKey) {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	pub := signer.PublicKey()
	fingerprint := ssh.FingerprintSHA256(pub)
	a := NewBwAgent(nil)
	a.keys[fingerprint] = &KeyEntry{
		Name:        "test-key",
		PrivateKey:  signer,
		PublicKey:   pub,
		Fingerprint: fingerprint,
		Comment:     "test-key",
	}

	return a, pub
}
