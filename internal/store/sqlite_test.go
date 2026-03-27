package store_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"path/filepath"
	"testing"
	"time"

	agentservice "github.com/jacktea/bridge-plane/internal/agent"
	"github.com/jacktea/bridge-plane/internal/audit"
	"github.com/jacktea/bridge-plane/internal/auth"
	"github.com/jacktea/bridge-plane/internal/manager"
	secretservice "github.com/jacktea/bridge-plane/internal/secret"
	"github.com/jacktea/bridge-plane/internal/store"
	"github.com/jacktea/bridge-plane/pkg/config"
	jwtpkg "github.com/jacktea/bridge-plane/pkg/jwt"
)

func TestOpenServerStoreDefaultsToMemoryBackend(t *testing.T) {
	st, err := store.OpenServerStore(config.ServerConfig{})
	if err != nil {
		t.Fatalf("OpenServerStore() error = %v", err)
	}
	defer st.Close()
	if _, ok := st.(*store.MemoryStore); !ok {
		t.Fatalf("expected memory store, got %T", st)
	}
}

func TestSQLiteStorePersistsDataAcrossReopenAndRecoversRuntimeState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bridgeplane.db")

	st, err := store.OpenSQLiteStore(path)
	if err != nil {
		t.Fatalf("OpenSQLiteStore() error = %v", err)
	}
	if err := st.CreateConnection(store.Connection{
		ID:              "conn-1",
		Name:            "api",
		Transport:       store.ConnectionTransportTCP,
		Mode:            store.ConnectionModeDirect,
		Target:          store.TargetConfig{Host: "127.0.0.1", Port: 8080},
		AgentID:         "agent-1",
		Status:          "running",
		LocalPort:       19090,
		ActiveLocalPort: 19090,
	}); err != nil {
		t.Fatalf("CreateConnection() error = %v", err)
	}
	st.UpsertAgent(store.Agent{ID: "agent-1", Name: "edge", Version: "1.0.0"})
	if err := st.CreateTask(store.AgentTask{
		ID:           "task-1",
		AgentID:      "agent-1",
		Type:         "start_tunnel",
		ConnectionID: "conn-1",
		Connection:   store.Connection{ID: "conn-1", Name: "api"},
		Status:       "running",
		LocalPort:    19090,
	}); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	if err := st.CreateUser(store.User{ID: "usr-1", Username: "admin", Password: "hash", Role: "admin"}); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reopened, err := store.OpenSQLiteStore(path)
	if err != nil {
		t.Fatalf("OpenSQLiteStore(reopen) error = %v", err)
	}
	defer reopened.Close()

	user, ok := reopened.GetUserByUsername("admin")
	if !ok || user.ID != "usr-1" {
		t.Fatalf("persisted user got %+v ok=%v", user, ok)
	}
	agent, ok := reopened.GetAgent("agent-1")
	if !ok || agent.Status != "offline" {
		t.Fatalf("recovered agent got %+v ok=%v", agent, ok)
	}
	conn, ok := reopened.GetConnection("conn-1")
	if !ok || conn.Status != "error" || conn.LocalPort != 19090 || conn.ActiveLocalPort != 0 || conn.LastError != "control plane restarted; runtime state unknown" {
		t.Fatalf("recovered connection got %+v ok=%v", conn, ok)
	}
	task, ok := reopened.GetTask("task-1")
	if !ok || task.Status != "error" || task.Error != "control plane restarted; runtime state unknown" {
		t.Fatalf("recovered task got %+v ok=%v", task, ok)
	}
}

func TestSQLiteServiceIntegration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "integration.db")
	st, err := store.OpenSQLiteStore(path)
	if err != nil {
		t.Fatalf("OpenSQLiteStore() error = %v", err)
	}
	defer st.Close()

	auditSvc := audit.NewService(st)
	jwtManager := jwtpkg.NewManager("secret")
	authSvc := auth.NewService(st, auditSvc, jwtManager, time.Hour, time.Hour)
	agentSvc := agentservice.NewService(st, authSvc)
	secretSvc := secretservice.NewService(st, auditSvc)
	connSvc := manager.NewConnectionService(st, auditSvc, agentSvc, secretSvc, 20*time.Millisecond)

	adminHash, err := auth.HashPassword("admin123")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if err := st.CreateUser(store.User{
		ID:       "usr-admin",
		Username: "admin",
		Password: adminHash,
		Role:     "admin",
	}); err != nil {
		t.Fatalf("CreateUser(admin) error = %v", err)
	}

	token, user, err := authSvc.Login("admin", "admin123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if token == "" || user.Username != "admin" {
		t.Fatalf("unexpected login result token=%q user=%+v", token, user)
	}

	agent, _, err := agentSvc.Register(agentservice.RegisterRequest{
		ID:            "agent-1",
		Name:          "edge-agent",
		Version:       "1.0.0",
		AdvertiseAddr: "10.0.0.8",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	createdSecret, err := secretSvc.Create("usr-admin", store.Secret{
		Name:       "jump-key",
		Type:       store.SecretTypeSSHPrivateKey,
		PrivateKey: testSQLitePrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("Create(secret) error = %v", err)
	}
	if createdSecret.PrivateKey != "" {
		t.Fatalf("expected redacted secret response")
	}

	connection, err := connSvc.Create("usr-admin", store.Connection{
		Name:      "internal-api",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeSSH,
		AgentID:   agent.ID,
		Jump: store.JumpConfig{
			Host:     "bastion.local",
			Port:     22,
			User:     "bridgeplane",
			AuthType: "key",
			SecretID: createdSecret.ID,
		},
		Target: store.TargetConfig{Host: "127.0.0.1", Port: 8443},
	})
	if err != nil {
		t.Fatalf("Create(connection) error = %v", err)
	}

	if _, err := agentSvc.EnqueueTask(agent.ID, "start_tunnel", connection); err != nil {
		t.Fatalf("EnqueueTask() error = %v", err)
	}
	task, ok, err := agentSvc.Poll(agent.ID)
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if !ok || task.ConnectionID != connection.ID {
		t.Fatalf("Poll() got %+v ok=%v", task, ok)
	}
	if err := agentSvc.Report(agent.ID, task.ID, agentservice.TaskReport{Status: "running", LocalPort: 20080}); err != nil {
		t.Fatalf("Report() error = %v", err)
	}

	updatedConn, ok := st.GetConnection(connection.ID)
	if !ok || updatedConn.Status != "running" || updatedConn.LocalPort != 0 || updatedConn.ActiveLocalPort != 20080 {
		t.Fatalf("updated connection got %+v ok=%v", updatedConn, ok)
	}
}

func testSQLitePrivateKeyPEM(t *testing.T) string {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey() error = %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))
}
