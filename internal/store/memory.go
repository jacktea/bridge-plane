package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"
)

type MemoryStore struct {
	mu          sync.RWMutex
	users       map[string]User
	usersByName map[string]string
	connections map[string]Connection
	secrets     map[string]Secret
	agents      map[string]Agent
	tasks       map[string]AgentTask
	auditLogs   []AuditLog
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:       make(map[string]User),
		usersByName: make(map[string]string),
		connections: make(map[string]Connection),
		secrets:     make(map[string]Secret),
		agents:      make(map[string]Agent),
		tasks:       make(map[string]AgentTask),
		auditLogs:   make([]AuditLog, 0, 64),
	}
}

func (s *MemoryStore) Close() error {
	return nil
}

func NewID(prefix string) string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return prefix + "_" + hex.EncodeToString(buf)
}

func (s *MemoryStore) CreateUser(user User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.usersByName[user.Username]; exists {
		return errors.New("username already exists")
	}
	if user.ID == "" {
		user.ID = NewID("usr")
	}
	s.users[user.ID] = user
	s.usersByName[user.Username] = user.ID
	return nil
}

func (s *MemoryStore) GetUserByUsername(username string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	id, exists := s.usersByName[username]
	if !exists {
		return User{}, false
	}
	user, ok := s.users[id]
	return user, ok
}

func (s *MemoryStore) GetUserByID(id string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, ok := s.users[id]
	return user, ok
}

func (s *MemoryStore) ListUsers() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()

	users := make([]User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].Username < users[j].Username })
	return users
}

func (s *MemoryStore) CreateConnection(conn Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if conn.ID == "" {
		conn.ID = NewID("conn")
	}
	now := time.Now().UTC()
	conn.CreatedAt = now
	conn.UpdatedAt = now
	s.connections[conn.ID] = conn
	return nil
}

func (s *MemoryStore) GetConnection(id string) (Connection, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	conn, ok := s.connections[id]
	return conn, ok
}

func (s *MemoryStore) UpdateConnection(conn Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.connections[conn.ID]; !exists {
		return errors.New("connection not found")
	}
	conn.UpdatedAt = time.Now().UTC()
	s.connections[conn.ID] = conn
	return nil
}

func (s *MemoryStore) ListConnections() []Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()

	connections := make([]Connection, 0, len(s.connections))
	for _, conn := range s.connections {
		connections = append(connections, conn)
	}
	sort.Slice(connections, func(i, j int) bool { return connections[i].CreatedAt.After(connections[j].CreatedAt) })
	return connections
}

func (s *MemoryStore) DeleteConnection(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.connections[id]; !exists {
		return errors.New("connection not found")
	}
	delete(s.connections, id)
	for taskID, task := range s.tasks {
		if task.ConnectionID == id {
			delete(s.tasks, taskID)
		}
	}
	return nil
}

func (s *MemoryStore) CreateSecret(secret Secret) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if secret.ID == "" {
		secret.ID = NewID("sec")
	}
	now := time.Now().UTC()
	secret.CreatedAt = now
	secret.UpdatedAt = now
	s.secrets[secret.ID] = secret
	return nil
}

func (s *MemoryStore) GetSecret(id string) (Secret, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	secret, ok := s.secrets[id]
	return secret, ok
}

func (s *MemoryStore) ListSecrets() []Secret {
	s.mu.RLock()
	defer s.mu.RUnlock()

	secrets := make([]Secret, 0, len(s.secrets))
	for _, secret := range s.secrets {
		secrets = append(secrets, secret)
	}
	sort.Slice(secrets, func(i, j int) bool { return secrets[i].CreatedAt.After(secrets[j].CreatedAt) })
	return secrets
}

func (s *MemoryStore) DeleteSecret(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.secrets[id]; !exists {
		return errors.New("secret not found")
	}
	delete(s.secrets, id)
	return nil
}

func (s *MemoryStore) AppendAudit(entry AuditLog) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.auditLogs = append(s.auditLogs, entry)
}

func (s *MemoryStore) ListAudit() []AuditLog {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries := make([]AuditLog, len(s.auditLogs))
	copy(entries, s.auditLogs)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Time.After(entries[j].Time) })
	return entries
}

func (s *MemoryStore) UpsertAgent(agent Agent) Agent {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	if agent.ID == "" {
		agent.ID = NewID("agt")
	}
	current, exists := s.agents[agent.ID]
	if exists {
		agent.CreatedAt = current.CreatedAt
	} else {
		agent.CreatedAt = now
	}
	agent.BindAddr = NormalizeAgentBindAddr(agent.BindAddr)
	agent.AdvertiseAddr = NormalizeAdvertiseAddr(agent.AdvertiseAddr)
	agent.Status = "online"
	agent.LastSeen = now
	agent.UpdatedAt = now
	s.agents[agent.ID] = agent
	return agent
}

func (s *MemoryStore) HeartbeatAgent(agentID string) (Agent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	agent, exists := s.agents[agentID]
	if !exists {
		return Agent{}, errors.New("agent not found")
	}
	now := time.Now().UTC()
	agent.LastSeen = now
	agent.UpdatedAt = now
	agent.Status = "online"
	s.agents[agentID] = agent
	return agent, nil
}

func (s *MemoryStore) SetAgentStatus(agentID, status string) (Agent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	agent, exists := s.agents[agentID]
	if !exists {
		return Agent{}, errors.New("agent not found")
	}
	agent.Status = status
	agent.UpdatedAt = time.Now().UTC()
	s.agents[agentID] = agent
	return agent, nil
}

func (s *MemoryStore) GetAgent(id string) (Agent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	agent, ok := s.agents[id]
	return agent, ok
}

func (s *MemoryStore) ListAgents() []Agent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	agents := make([]Agent, 0, len(s.agents))
	for _, agent := range s.agents {
		agents = append(agents, agent)
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].CreatedAt.Before(agents[j].CreatedAt) })
	return agents
}

func (s *MemoryStore) DeleteAgent(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.agents[id]; !exists {
		return errors.New("agent not found")
	}
	delete(s.agents, id)
	for taskID, task := range s.tasks {
		if task.AgentID == id {
			delete(s.tasks, taskID)
		}
	}
	return nil
}

func (s *MemoryStore) MarkAgentsOffline(before time.Time) []Agent {
	s.mu.Lock()
	defer s.mu.Unlock()

	offline := make([]Agent, 0)
	for id, agent := range s.agents {
		if agent.LastSeen.Before(before) && agent.Status != "offline" {
			agent.Status = "offline"
			agent.UpdatedAt = time.Now().UTC()
			s.agents[id] = agent
			offline = append(offline, agent)
		}
	}
	return offline
}

func (s *MemoryStore) CreateTask(task AgentTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if task.ID == "" {
		task.ID = NewID("task")
	}
	now := time.Now().UTC()
	task.CreatedAt = now
	task.UpdatedAt = now
	if task.Status == "" {
		task.Status = "pending"
	}
	s.tasks[task.ID] = task
	return nil
}

func (s *MemoryStore) PollPendingTask(agentID string) (AgentTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var selected AgentTask
	found := false
	for _, task := range s.tasks {
		if task.AgentID == agentID && task.Status == "pending" {
			if !found || task.CreatedAt.Before(selected.CreatedAt) {
				selected = task
				found = true
			}
		}
	}
	if !found {
		return AgentTask{}, false
	}
	selected.Status = "dispatched"
	selected.UpdatedAt = time.Now().UTC()
	s.tasks[selected.ID] = selected
	return selected, true
}

func (s *MemoryStore) UpdateTaskResult(taskID, status string, localPort int, errMsg string) (AgentTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, exists := s.tasks[taskID]
	if !exists {
		return AgentTask{}, errors.New("task not found")
	}
	task.Status = status
	task.LocalPort = localPort
	task.Error = errMsg
	task.UpdatedAt = time.Now().UTC()
	s.tasks[taskID] = task

	conn, exists := s.connections[task.ConnectionID]
	if exists {
		switch status {
		case "running":
			conn.Status = "running"
			conn.ActiveLocalPort = localPort
			conn.LastError = ""
		case "stopped":
			conn.Status = "stopped"
			conn.ActiveLocalPort = 0
			conn.LastError = ""
		case "error":
			conn.Status = "error"
			conn.ActiveLocalPort = 0
			conn.LastError = errMsg
		}
		conn.UpdatedAt = time.Now().UTC()
		s.connections[conn.ID] = conn
	}

	return task, nil
}

func (s *MemoryStore) GetTask(taskID string) (AgentTask, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	task, ok := s.tasks[taskID]
	return task, ok
}
