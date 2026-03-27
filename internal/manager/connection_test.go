package manager

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	agentservice "github.com/jacktea/bridge-plane/internal/agent"
	"github.com/jacktea/bridge-plane/internal/audit"
	secretservice "github.com/jacktea/bridge-plane/internal/secret"
	"github.com/jacktea/bridge-plane/internal/store"
)

type stubTokenIssuer struct{}

func (stubTokenIssuer) IssueAgentToken(agent store.Agent) (string, error) {
	return "token", nil
}

func TestCreateConnectionDefaultsToSSHModeAndTCPTransport(t *testing.T) {
	memStore := store.NewMemoryStore()
	auditSvc := audit.NewService(memStore)
	agentSvc := agentservice.NewService(memStore, stubTokenIssuer{})
	secretSvc := secretservice.NewService(memStore, auditSvc)
	memStore.UpsertAgent(store.Agent{ID: "agent-1", Name: "agent-1"})
	service := NewConnectionService(memStore, auditSvc, agentSvc, secretSvc, time.Second)

	connection, err := service.Create("user-1", store.Connection{
		Name:    "internal-api",
		AgentID: "agent-1",
		Jump: store.JumpConfig{
			Host:     "bastion.local",
			Port:     22,
			User:     "bridgeplane",
			AuthType: "password",
			Password: "secret",
		},
		Target: store.TargetConfig{
			Host: "127.0.0.1",
			Port: 8443,
		},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if connection.Mode != store.ConnectionModeSSH {
		t.Fatalf("expected default mode %q, got %q", store.ConnectionModeSSH, connection.Mode)
	}
	if connection.Transport != store.ConnectionTransportTCP {
		t.Fatalf("expected default transport %q, got %q", store.ConnectionTransportTCP, connection.Transport)
	}
}

func TestCreateConnectionValidation(t *testing.T) {
	memStore := store.NewMemoryStore()
	auditSvc := audit.NewService(memStore)
	agentSvc := agentservice.NewService(memStore, stubTokenIssuer{})
	secretSvc := secretservice.NewService(memStore, auditSvc)
	memStore.UpsertAgent(store.Agent{ID: "agent-1", Name: "agent-1"})
	keySecret, err := secretSvc.Create("user-1", store.Secret{
		Name:       "jump-key",
		Type:       store.SecretTypeSSHPrivateKey,
		PrivateKey: testPrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("Create() secret error = %v", err)
	}
	service := NewConnectionService(memStore, auditSvc, agentSvc, secretSvc, time.Second)

	testCases := []struct {
		name    string
		conn    store.Connection
		wantErr bool
	}{
		{
			name: "invalid mode",
			conn: store.Connection{
				Name:    "cache",
				Mode:    "weird",
				AgentID: "agent-1",
				Target:  store.TargetConfig{Host: "127.0.0.1", Port: 6379},
			},
			wantErr: true,
		},
		{
			name: "unsupported transport",
			conn: store.Connection{
				Name:      "dns-proxy",
				Transport: "udp",
				Mode:      store.ConnectionModeDirect,
				AgentID:   "agent-1",
				Target:    store.TargetConfig{Host: "127.0.0.1", Port: 53},
			},
			wantErr: true,
		},
		{
			name: "ssh missing jump",
			conn: store.Connection{
				Name:    "metrics",
				Mode:    store.ConnectionModeSSH,
				AgentID: "agent-1",
				Target:  store.TargetConfig{Host: "127.0.0.1", Port: 9090},
			},
			wantErr: true,
		},
		{
			name: "ssh key with missing secret",
			conn: store.Connection{
				Name:    "bastion-proxy",
				Mode:    store.ConnectionModeSSH,
				AgentID: "agent-1",
				Jump: store.JumpConfig{
					Host:     "bastion.local",
					Port:     22,
					User:     "bridgeplane",
					AuthType: "key",
					SecretID: "sec_missing",
				},
				Target: store.TargetConfig{Host: "127.0.0.1", Port: 443},
			},
			wantErr: true,
		},
		{
			name: "ssh key with secret",
			conn: store.Connection{
				Name:    "bastion-proxy",
				Mode:    store.ConnectionModeSSH,
				AgentID: "agent-1",
				Jump: store.JumpConfig{
					Host:     "bastion.local",
					Port:     22,
					User:     "bridgeplane",
					AuthType: "key",
					SecretID: keySecret.ID,
				},
				Target: store.TargetConfig{Host: "127.0.0.1", Port: 443},
			},
			wantErr: false,
		},
		{
			name: "direct tcp without jump",
			conn: store.Connection{
				Name:      "redis",
				Transport: store.ConnectionTransportTCP,
				Mode:      store.ConnectionModeDirect,
				AgentID:   "agent-1",
				Target:    store.TargetConfig{Host: "127.0.0.1", Port: 6379, Label: "cache"},
			},
			wantErr: false,
		},
		{
			name: "direct missing target",
			conn: store.Connection{
				Name:    "proxy",
				Mode:    store.ConnectionModeDirect,
				AgentID: "agent-1",
			},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := service.Create("user-1", tc.conn)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
		})
	}
}

func TestUpdateConnectionRejectsActiveAndPersistsEditableFields(t *testing.T) {
	memStore := store.NewMemoryStore()
	auditSvc := audit.NewService(memStore)
	agentSvc := agentservice.NewService(memStore, stubTokenIssuer{})
	secretSvc := secretservice.NewService(memStore, auditSvc)
	memStore.UpsertAgent(store.Agent{ID: "agent-1", Name: "agent-1"})
	memStore.UpsertAgent(store.Agent{ID: "agent-2", Name: "agent-2"})
	service := NewConnectionService(memStore, auditSvc, agentSvc, secretSvc, time.Second)

	created, err := service.Create("user-1", store.Connection{
		Name:      "internal-api",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		AgentID:   "agent-1",
		Target:    store.TargetConfig{Host: "127.0.0.1", Port: 8080, Label: "http"},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	created.Status = "running"
	if err := memStore.UpdateConnection(created); err != nil {
		t.Fatalf("UpdateConnection(running) error = %v", err)
	}
	if _, err := service.Update("user-1", created.ID, store.Connection{
		Name:      "internal-api-v2",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		AgentID:   "agent-2",
		Target:    store.TargetConfig{Host: "127.0.0.2", Port: 9090, Label: "custom"},
	}); err == nil {
		t.Fatalf("expected active connection update rejection")
	}

	created.Status = "error"
	created.LastError = "boom"
	if err := memStore.UpdateConnection(created); err != nil {
		t.Fatalf("UpdateConnection(error) error = %v", err)
	}
	updated, err := service.Update("user-1", created.ID, store.Connection{
		Name:      "internal-api-v2",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		AgentID:   "agent-2",
		LocalPort: 18080,
		Target:    store.TargetConfig{Host: "127.0.0.2", Port: 9090, Label: "custom"},
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Name != "internal-api-v2" || updated.AgentID != "agent-2" {
		t.Fatalf("unexpected updated connection %+v", updated)
	}
	if updated.Status != "stopped" || updated.LastError != "" {
		t.Fatalf("expected update to reset status, got %+v", updated)
	}
	if updated.ActiveLocalPort != 0 {
		t.Fatalf("expected update to clear active local port, got %+v", updated)
	}
}

func TestDeleteConnectionRejectsActiveAndRemovesStoppedConnection(t *testing.T) {
	memStore := store.NewMemoryStore()
	auditSvc := audit.NewService(memStore)
	agentSvc := agentservice.NewService(memStore, stubTokenIssuer{})
	secretSvc := secretservice.NewService(memStore, auditSvc)
	memStore.UpsertAgent(store.Agent{ID: "agent-1", Name: "agent-1"})
	service := NewConnectionService(memStore, auditSvc, agentSvc, secretSvc, time.Second)

	created, err := service.Create("user-1", store.Connection{
		Name:      "internal-api",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		AgentID:   "agent-1",
		Target:    store.TargetConfig{Host: "127.0.0.1", Port: 8080},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	created.Status = "running"
	if err := memStore.UpdateConnection(created); err != nil {
		t.Fatalf("UpdateConnection(running) error = %v", err)
	}
	if err := service.Delete("user-1", created.ID); err == nil {
		t.Fatalf("expected active connection delete rejection")
	}

	created.Status = "stopped"
	if err := memStore.UpdateConnection(created); err != nil {
		t.Fatalf("UpdateConnection(stopped) error = %v", err)
	}
	if err := service.Delete("user-1", created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok := memStore.GetConnection(created.ID); ok {
		t.Fatalf("expected connection deletion")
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
