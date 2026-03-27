package store

import (
	"strings"
	"time"
)

const (
	ConnectionModeSSH       = "ssh"
	ConnectionModeDirect    = "direct"
	ConnectionTransportTCP  = "tcp"
	SecretTypeSSHPrivateKey = "ssh_private_key"
	DefaultAgentBindAddr    = "0.0.0.0"
)

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Password string `json:"-"`
	Role     string `json:"role"`
}

type JumpConfig struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	AuthType   string `json:"authType"`
	Password   string `json:"password,omitempty"`
	KeyPath    string `json:"keyPath,omitempty"`
	SecretID   string `json:"secretId,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

type TargetConfig struct {
	Host  string `json:"host"`
	Port  int    `json:"port"`
	Label string `json:"label,omitempty"`
}

type Connection struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Transport       string       `json:"transport"`
	Mode            string       `json:"mode"`
	Jump            JumpConfig   `json:"jump"`
	Target          TargetConfig `json:"target"`
	AgentID         string       `json:"agentId"`
	LocalPort       int          `json:"localPort"`
	ActiveLocalPort int          `json:"activeLocalPort"`
	Status          string       `json:"status"`
	LastError       string       `json:"lastError,omitempty"`
	CreatedAt       time.Time    `json:"createdAt"`
	UpdatedAt       time.Time    `json:"updatedAt"`
}

func NormalizeConnectionMode(mode string) string {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	if normalized == "" {
		return ConnectionModeSSH
	}
	return normalized
}

func NormalizeConnectionTransport(transport string) string {
	normalized := strings.ToLower(strings.TrimSpace(transport))
	if normalized == "" {
		return ConnectionTransportTCP
	}
	return normalized
}

type AuditLog struct {
	UserID string    `json:"userId"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Time   time.Time `json:"time"`
}

type Secret struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	PrivateKey string    `json:"privateKey,omitempty"`
	Passphrase string    `json:"passphrase,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (s Secret) Redacted() Secret {
	s.PrivateKey = ""
	s.Passphrase = ""
	return s
}

type Agent struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	AdvertiseAddr string            `json:"advertiseAddr,omitempty"`
	BindAddr      string            `json:"bindAddr,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
	Status        string            `json:"status"`
	LastSeen      time.Time         `json:"lastSeen"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
}

func NormalizeAgentBindAddr(bindAddr string) string {
	normalized := strings.TrimSpace(bindAddr)
	if normalized == "" {
		return DefaultAgentBindAddr
	}
	return normalized
}

func NormalizeAdvertiseAddr(advertiseAddr string) string {
	return strings.TrimSpace(advertiseAddr)
}

type AgentTask struct {
	ID           string     `json:"id"`
	AgentID      string     `json:"agentId"`
	Type         string     `json:"type"`
	ConnectionID string     `json:"connectionId"`
	Connection   Connection `json:"connection"`
	Status       string     `json:"status"`
	LocalPort    int        `json:"localPort"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}
