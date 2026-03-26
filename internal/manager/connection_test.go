package manager

import (
	"testing"
	"time"

	agentservice "github.com/jacktea/db-gateway/internal/agent"
	"github.com/jacktea/db-gateway/internal/audit"
	"github.com/jacktea/db-gateway/internal/store"
)

type stubTokenIssuer struct{}

func (stubTokenIssuer) IssueAgentToken(agent store.Agent) (string, error) {
	return "token", nil
}

func TestCreateConnectionDefaultsToSSHModeAndTCPTransport(t *testing.T) {
	memStore := store.NewMemoryStore()
	auditSvc := audit.NewService(memStore)
	agentSvc := agentservice.NewService(memStore, stubTokenIssuer{})
	memStore.UpsertAgent(store.Agent{ID: "agent-1", Name: "agent-1"})
	service := NewConnectionService(memStore, auditSvc, agentSvc, time.Second)

	connection, err := service.Create("user-1", store.Connection{
		Name:    "internal-api",
		AgentID: "agent-1",
		Jump: store.JumpConfig{
			Host:     "bastion.local",
			Port:     22,
			User:     "dbgw",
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
	memStore.UpsertAgent(store.Agent{ID: "agent-1", Name: "agent-1"})
	service := NewConnectionService(memStore, auditSvc, agentSvc, time.Second)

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
