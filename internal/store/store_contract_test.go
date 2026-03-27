package store

import (
	"testing"
	"time"
)

func TestStoreContract(t *testing.T) {
	factories := map[string]func(t *testing.T) Store{
		"memory": func(t *testing.T) Store {
			t.Helper()
			return NewMemoryStore()
		},
		"sqlite": func(t *testing.T) Store {
			t.Helper()
			path := t.TempDir() + "/bridgeplane.db"
			st, err := OpenSQLiteStore(path)
			if err != nil {
				t.Fatalf("OpenSQLiteStore() error = %v", err)
			}
			t.Cleanup(func() {
				_ = st.Close()
			})
			return st
		},
	}

	for name, factory := range factories {
		t.Run(name, func(t *testing.T) {
			st := factory(t)
			runUserStoreContract(t, st)
			runConnectionStoreContract(t, st)
			runSecretStoreContract(t, st)
			runAgentTaskAuditContract(t, st)
		})
	}
}

func runUserStoreContract(t *testing.T, st Store) {
	t.Helper()

	if err := st.CreateUser(User{ID: "usr-2", Username: "zoe", Password: "hash-2", Role: "viewer"}); err != nil {
		t.Fatalf("CreateUser(zoe) error = %v", err)
	}
	if err := st.CreateUser(User{ID: "usr-1", Username: "alice", Password: "hash-1", Role: "admin"}); err != nil {
		t.Fatalf("CreateUser(alice) error = %v", err)
	}
	if err := st.CreateUser(User{ID: "usr-3", Username: "alice", Password: "hash-3", Role: "dev"}); err == nil {
		t.Fatalf("expected duplicate username error")
	}

	user, ok := st.GetUserByUsername("alice")
	if !ok || user.ID != "usr-1" {
		t.Fatalf("GetUserByUsername() got %+v ok=%v", user, ok)
	}
	users := st.ListUsers()
	if len(users) != 2 || users[0].Username != "alice" || users[1].Username != "zoe" {
		t.Fatalf("ListUsers() got %+v", users)
	}
}

func runConnectionStoreContract(t *testing.T, st Store) {
	t.Helper()

	if err := st.CreateConnection(Connection{
		ID:        "conn-1",
		Name:      "api-1",
		Transport: ConnectionTransportTCP,
		Mode:      ConnectionModeDirect,
		Target:    TargetConfig{Host: "127.0.0.1", Port: 8080, Label: "api"},
		AgentID:   "agent-1",
		Status:    "created",
	}); err != nil {
		t.Fatalf("CreateConnection(conn-1) error = %v", err)
	}
	time.Sleep(time.Millisecond)
	if err := st.CreateConnection(Connection{
		ID:        "conn-2",
		Name:      "api-2",
		Transport: ConnectionTransportTCP,
		Mode:      ConnectionModeSSH,
		Jump:      JumpConfig{Host: "bastion.local", Port: 22, User: "bridgeplane", AuthType: "password", Password: "secret"},
		Target:    TargetConfig{Host: "127.0.0.1", Port: 8443, Label: "admin"},
		AgentID:   "agent-1",
		Status:    "created",
	}); err != nil {
		t.Fatalf("CreateConnection(conn-2) error = %v", err)
	}

	conn, ok := st.GetConnection("conn-1")
	if !ok || conn.Target.Port != 8080 {
		t.Fatalf("GetConnection() got %+v ok=%v", conn, ok)
	}
	conn.Status = "running"
	conn.LocalPort = 19090
	conn.ActiveLocalPort = 19090
	if err := st.UpdateConnection(conn); err != nil {
		t.Fatalf("UpdateConnection() error = %v", err)
	}
	updated, ok := st.GetConnection("conn-1")
	if !ok || updated.Status != "running" || updated.LocalPort != 19090 || updated.ActiveLocalPort != 19090 {
		t.Fatalf("updated connection got %+v ok=%v", updated, ok)
	}
	items := st.ListConnections()
	if len(items) != 2 || items[0].ID != "conn-2" || items[1].ID != "conn-1" {
		t.Fatalf("ListConnections() got %+v", items)
	}
	if err := st.DeleteConnection("conn-1"); err != nil {
		t.Fatalf("DeleteConnection() error = %v", err)
	}
	if _, ok := st.GetConnection("conn-1"); ok {
		t.Fatalf("expected deleted connection")
	}
}

func runSecretStoreContract(t *testing.T, st Store) {
	t.Helper()

	if err := st.CreateSecret(Secret{
		ID:         "sec-1",
		Name:       "jump-a",
		Type:       SecretTypeSSHPrivateKey,
		PrivateKey: "pem-1",
		Passphrase: "pp-1",
	}); err != nil {
		t.Fatalf("CreateSecret(sec-1) error = %v", err)
	}
	time.Sleep(time.Millisecond)
	if err := st.CreateSecret(Secret{
		ID:         "sec-2",
		Name:       "jump-b",
		Type:       SecretTypeSSHPrivateKey,
		PrivateKey: "pem-2",
	}); err != nil {
		t.Fatalf("CreateSecret(sec-2) error = %v", err)
	}

	secret, ok := st.GetSecret("sec-1")
	if !ok || secret.Passphrase != "pp-1" {
		t.Fatalf("GetSecret() got %+v ok=%v", secret, ok)
	}
	items := st.ListSecrets()
	if len(items) != 2 || items[0].ID != "sec-2" || items[1].ID != "sec-1" {
		t.Fatalf("ListSecrets() got %+v", items)
	}
	if err := st.DeleteSecret("sec-1"); err != nil {
		t.Fatalf("DeleteSecret() error = %v", err)
	}
	if _, ok := st.GetSecret("sec-1"); ok {
		t.Fatalf("expected secret deletion")
	}
}

func runAgentTaskAuditContract(t *testing.T, st Store) {
	t.Helper()

	agent := st.UpsertAgent(Agent{ID: "agent-1", Name: "edge-1", Version: "1.0.0", Labels: map[string]string{"zone": "hz"}})
	if agent.Status != "online" {
		t.Fatalf("UpsertAgent() status = %q", agent.Status)
	}
	if _, err := st.HeartbeatAgent(agent.ID); err != nil {
		t.Fatalf("HeartbeatAgent() error = %v", err)
	}
	if _, err := st.SetAgentStatus(agent.ID, "offline"); err != nil {
		t.Fatalf("SetAgentStatus() error = %v", err)
	}
	if _, err := st.SetAgentStatus(agent.ID, "online"); err != nil {
		t.Fatalf("SetAgentStatus(online) error = %v", err)
	}

	conn := Connection{
		ID:        "conn-task",
		Name:      "echo",
		Transport: ConnectionTransportTCP,
		Mode:      ConnectionModeDirect,
		Target:    TargetConfig{Host: "127.0.0.1", Port: 7000},
		AgentID:   agent.ID,
		Status:    "created",
	}
	if err := st.CreateConnection(conn); err != nil {
		t.Fatalf("CreateConnection(conn-task) error = %v", err)
	}
	if err := st.CreateTask(AgentTask{ID: "task-1", AgentID: agent.ID, Type: "start_tunnel", ConnectionID: conn.ID, Connection: conn}); err != nil {
		t.Fatalf("CreateTask(task-1) error = %v", err)
	}
	time.Sleep(time.Millisecond)
	if err := st.CreateTask(AgentTask{ID: "task-2", AgentID: agent.ID, Type: "stop_tunnel", ConnectionID: conn.ID, Connection: conn}); err != nil {
		t.Fatalf("CreateTask(task-2) error = %v", err)
	}

	task, ok := st.PollPendingTask(agent.ID)
	if !ok || task.ID != "task-1" || task.Status != "dispatched" {
		t.Fatalf("PollPendingTask() got %+v ok=%v", task, ok)
	}
	if _, err := st.UpdateTaskResult(task.ID, "running", 20001, ""); err != nil {
		t.Fatalf("UpdateTaskResult(running) error = %v", err)
	}
	updatedConn, ok := st.GetConnection(conn.ID)
	if !ok || updatedConn.Status != "running" || updatedConn.LocalPort != 0 || updatedConn.ActiveLocalPort != 20001 {
		t.Fatalf("connection after running got %+v ok=%v", updatedConn, ok)
	}
	if _, err := st.UpdateTaskResult(task.ID, "error", 0, "boom"); err != nil {
		t.Fatalf("UpdateTaskResult(error) error = %v", err)
	}
	updatedConn, ok = st.GetConnection(conn.ID)
	if !ok || updatedConn.Status != "error" || updatedConn.ActiveLocalPort != 0 || updatedConn.LastError != "boom" {
		t.Fatalf("connection after error got %+v ok=%v", updatedConn, ok)
	}

	st.AppendAudit(AuditLog{UserID: "u-1", Action: "second", Target: "b", Time: time.Unix(20, 0).UTC()})
	st.AppendAudit(AuditLog{UserID: "u-2", Action: "first", Target: "a", Time: time.Unix(10, 0).UTC()})
	auditLogs := st.ListAudit()
	if len(auditLogs) != 2 || auditLogs[0].Action != "second" || auditLogs[1].Action != "first" {
		t.Fatalf("ListAudit() got %+v", auditLogs)
	}

	staleAgent := st.UpsertAgent(Agent{ID: "agent-2", Name: "edge-2", Version: "1.0.0"})
	staleAgent.LastSeen = time.Unix(0, 0).UTC()
	staleAgent.Status = "online"
	if _, err := st.SetAgentStatus(staleAgent.ID, "online"); err != nil {
		t.Fatalf("SetAgentStatus(stale) error = %v", err)
	}
	if sqliteStore, ok := st.(*SQLiteStore); ok {
		if _, err := sqliteStore.db.Exec(`UPDATE agents SET last_seen = ? WHERE id = ?`, formatTime(time.Unix(0, 0).UTC()), staleAgent.ID); err != nil {
			t.Fatalf("update stale agent timestamp: %v", err)
		}
	} else if memStore, ok := st.(*MemoryStore); ok {
		memStore.mu.Lock()
		agent := memStore.agents[staleAgent.ID]
		agent.LastSeen = time.Unix(0, 0).UTC()
		memStore.agents[staleAgent.ID] = agent
		memStore.mu.Unlock()
	}
	offline := st.MarkAgentsOffline(time.Unix(1, 0).UTC())
	if len(offline) == 0 || offline[0].Status != "offline" {
		t.Fatalf("MarkAgentsOffline() got %+v", offline)
	}

	if err := st.DeleteAgent("agent-1"); err != nil {
		t.Fatalf("DeleteAgent() error = %v", err)
	}
	if _, ok := st.GetAgent("agent-1"); ok {
		t.Fatalf("expected deleted agent")
	}
}
