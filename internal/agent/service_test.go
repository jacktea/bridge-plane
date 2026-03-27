package agent

import (
	"testing"

	"github.com/jacktea/bridge-plane/internal/store"
)

type testTokenIssuer struct{}

func (testTokenIssuer) IssueAgentToken(agent store.Agent) (string, error) {
	return "token", nil
}

func TestRegisterPersistsAddresses(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, testTokenIssuer{})

	agent, _, err := service.Register(RegisterRequest{
		ID:            "agent-1",
		Name:          "agent",
		Version:       "1.0.0",
		AdvertiseAddr: "10.0.0.8",
		BindAddr:      "192.168.1.10",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if agent.AdvertiseAddr != "10.0.0.8" {
		t.Fatalf("expected advertise addr to persist, got %q", agent.AdvertiseAddr)
	}
	if agent.BindAddr != "192.168.1.10" {
		t.Fatalf("expected bind addr to persist, got %q", agent.BindAddr)
	}
}

func TestRegisterDefaultsBindAddr(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, testTokenIssuer{})

	agent, _, err := service.Register(RegisterRequest{
		ID:      "agent-1",
		Name:    "agent",
		Version: "1.0.0",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if agent.BindAddr != store.DefaultAgentBindAddr {
		t.Fatalf("expected default bind addr %q, got %q", store.DefaultAgentBindAddr, agent.BindAddr)
	}
	if agent.AdvertiseAddr != "" {
		t.Fatalf("expected empty advertise addr by default, got %q", agent.AdvertiseAddr)
	}
}

func TestOfflineMarksAgentOffline(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, testTokenIssuer{})

	agent, _, err := service.Register(RegisterRequest{
		ID:      "agent-1",
		Name:    "agent",
		Version: "1.0.0",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if err := service.Offline(agent.ID); err != nil {
		t.Fatalf("Offline() error = %v", err)
	}

	stored, ok := memStore.GetAgent(agent.ID)
	if !ok {
		t.Fatalf("expected stored agent")
	}
	if stored.Status != "offline" {
		t.Fatalf("expected status offline, got %q", stored.Status)
	}
}

func TestDeleteRejectsOnlineAndReferencedAgents(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, testTokenIssuer{})

	agent, _, err := service.Register(RegisterRequest{
		ID:      "agent-1",
		Name:    "agent",
		Version: "1.0.0",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if err := service.Delete(agent.ID); err == nil {
		t.Fatalf("expected online agent deletion rejection")
	}

	if err := service.Offline(agent.ID); err != nil {
		t.Fatalf("Offline() error = %v", err)
	}
	if err := memStore.CreateConnection(store.Connection{
		ID:      "conn-1",
		Name:    "proxy",
		Mode:    store.ConnectionModeDirect,
		AgentID: agent.ID,
		Target:  store.TargetConfig{Host: "127.0.0.1", Port: 8080},
	}); err != nil {
		t.Fatalf("CreateConnection() error = %v", err)
	}
	if err := service.Delete(agent.ID); err == nil {
		t.Fatalf("expected referenced agent deletion rejection")
	}
}

func TestDeleteRemovesOfflineAgent(t *testing.T) {
	memStore := store.NewMemoryStore()
	service := NewService(memStore, testTokenIssuer{})

	agent, _, err := service.Register(RegisterRequest{
		ID:      "agent-1",
		Name:    "agent",
		Version: "1.0.0",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := service.Offline(agent.ID); err != nil {
		t.Fatalf("Offline() error = %v", err)
	}
	if err := service.Delete(agent.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok := memStore.GetAgent(agent.ID); ok {
		t.Fatalf("expected agent deletion")
	}
}
