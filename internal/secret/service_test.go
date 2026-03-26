package secret

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/jacktea/bridge-plane/internal/audit"
	"github.com/jacktea/bridge-plane/internal/store"
)

func TestCreateRedactsPrivateMaterial(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, audit.NewService(memStore))

	created, err := service.Create("user-1", store.Secret{
		Name:       "bastion-key",
		Type:       store.SecretTypeSSHPrivateKey,
		PrivateKey: testPrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.PrivateKey != "" {
		t.Fatalf("expected created secret to be redacted")
	}

	stored, ok := service.Get(created.ID)
	if !ok {
		t.Fatalf("expected stored secret")
	}
	if stored.PrivateKey == "" {
		t.Fatalf("expected stored private key")
	}
}

func TestCreateRejectsInvalidPrivateKey(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, audit.NewService(memStore))

	_, err := service.Create("user-1", store.Secret{
		Name:       "broken-key",
		Type:       store.SecretTypeSSHPrivateKey,
		PrivateKey: "not-a-private-key",
	})
	if err == nil {
		t.Fatalf("expected invalid private key error")
	}
}

func TestDeleteRejectsSecretInUse(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, audit.NewService(memStore))

	created, err := service.Create("user-1", store.Secret{
		Name:       "jump-key",
		Type:       store.SecretTypeSSHPrivateKey,
		PrivateKey: testPrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := memStore.CreateConnection(store.Connection{
		ID:      "conn-1",
		Name:    "internal-api",
		AgentID: "agent-1",
		Mode:    store.ConnectionModeSSH,
		Jump: store.JumpConfig{
			Host:     "bastion.local",
			Port:     22,
			User:     "bridgeplane",
			AuthType: "key",
			SecretID: created.ID,
		},
		Target: store.TargetConfig{Host: "127.0.0.1", Port: 443},
	}); err != nil {
		t.Fatalf("CreateConnection() error = %v", err)
	}

	if err := service.Delete("user-1", created.ID); err == nil {
		t.Fatalf("expected in-use error")
	}
}

func testPrivateKeyPEM(t *testing.T) string {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey() error = %v", err)
	}
	block := &pem.Block{Type: "PRIVATE KEY", Bytes: encoded}
	return string(pem.EncodeToMemory(block))
}
