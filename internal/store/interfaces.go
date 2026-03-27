package store

import "time"

const (
	StoreBackendMemory = "memory"
	StoreBackendSQLite = "sqlite"
)

type UserStore interface {
	CreateUser(user User) error
	GetUserByUsername(username string) (User, bool)
	GetUserByID(id string) (User, bool)
	ListUsers() []User
}

type ConnectionStore interface {
	CreateConnection(conn Connection) error
	GetConnection(id string) (Connection, bool)
	UpdateConnection(conn Connection) error
	DeleteConnection(id string) error
	ListConnections() []Connection
}

type SecretStore interface {
	CreateSecret(secret Secret) error
	GetSecret(id string) (Secret, bool)
	ListSecrets() []Secret
	DeleteSecret(id string) error
}

type AuditStore interface {
	AppendAudit(entry AuditLog)
	ListAudit() []AuditLog
}

type AgentStore interface {
	UpsertAgent(agent Agent) Agent
	HeartbeatAgent(agentID string) (Agent, error)
	SetAgentStatus(agentID, status string) (Agent, error)
	GetAgent(id string) (Agent, bool)
	ListAgents() []Agent
	DeleteAgent(id string) error
	MarkAgentsOffline(before time.Time) []Agent
}

type TaskStore interface {
	CreateTask(task AgentTask) error
	PollPendingTask(agentID string) (AgentTask, bool)
	UpdateTaskResult(taskID, status string, localPort int, errMsg string) (AgentTask, error)
	GetTask(taskID string) (AgentTask, bool)
}

type AgentTaskStore interface {
	AgentStore
	TaskStore
}

type SecretConnectionStore interface {
	SecretStore
	ConnectionStore
}

type Store interface {
	UserStore
	ConnectionStore
	SecretStore
	AuditStore
	AgentStore
	TaskStore
	Close() error
}
