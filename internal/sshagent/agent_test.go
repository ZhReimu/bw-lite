package sshagent

import (
	"crypto/ed25519"
	"crypto/rand"
	"sync"
	"sync/atomic"
	"testing"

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
