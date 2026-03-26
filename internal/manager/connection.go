package manager

import (
	"errors"
	"fmt"
	"strings"
	"time"

	agentservice "github.com/jacktea/db-gateway/internal/agent"
	"github.com/jacktea/db-gateway/internal/audit"
	"github.com/jacktea/db-gateway/internal/store"
)

type ConnectionService struct {
	store       *store.MemoryStore
	audit       *audit.Service
	agent       *agentservice.Service
	waitTimeout time.Duration
}

func NewConnectionService(store *store.MemoryStore, audit *audit.Service, agent *agentservice.Service, waitTimeout time.Duration) *ConnectionService {
	return &ConnectionService{
		store:       store,
		audit:       audit,
		agent:       agent,
		waitTimeout: waitTimeout,
	}
}

func (s *ConnectionService) Create(userID string, conn store.Connection) (store.Connection, error) {
	conn.Mode = store.NormalizeConnectionMode(conn.Mode)
	conn.Transport = store.NormalizeConnectionTransport(conn.Transport)
	if strings.TrimSpace(conn.Name) == "" {
		return store.Connection{}, errors.New("connection name is required")
	}
	if conn.AgentID == "" {
		return store.Connection{}, errors.New("agentId is required")
	}
	if err := validateConnection(conn); err != nil {
		return store.Connection{}, err
	}
	if _, ok := s.agent.Get(conn.AgentID); !ok {
		return store.Connection{}, errors.New("agent not found")
	}
	conn.ID = store.NewID("conn")
	conn.Status = "created"
	if err := s.store.CreateConnection(conn); err != nil {
		return store.Connection{}, err
	}
	s.audit.Record(userID, "connection:create", conn.ID)
	return conn, nil
}

func (s *ConnectionService) List() []store.Connection {
	return s.store.ListConnections()
}

func (s *ConnectionService) Start(userID, connectionID string) (store.Connection, error) {
	conn, ok := s.store.GetConnection(connectionID)
	if !ok {
		return store.Connection{}, errors.New("connection not found")
	}
	conn.Mode = store.NormalizeConnectionMode(conn.Mode)
	conn.Transport = store.NormalizeConnectionTransport(conn.Transport)
	if err := validateConnection(conn); err != nil {
		return store.Connection{}, err
	}
	conn.Status = "starting"
	conn.LastError = ""
	if err := s.store.UpdateConnection(conn); err != nil {
		return store.Connection{}, err
	}
	if _, err := s.agent.EnqueueTask(conn.AgentID, "start_tunnel", conn); err != nil {
		conn.Status = "error"
		conn.LastError = err.Error()
		_ = s.store.UpdateConnection(conn)
		return store.Connection{}, err
	}
	s.audit.Record(userID, "connection:start", conn.ID)
	return s.waitFor(connectionID)
}

func (s *ConnectionService) Stop(userID, connectionID string) (store.Connection, error) {
	conn, ok := s.store.GetConnection(connectionID)
	if !ok {
		return store.Connection{}, errors.New("connection not found")
	}
	conn.Status = "stopping"
	if err := s.store.UpdateConnection(conn); err != nil {
		return store.Connection{}, err
	}
	if _, err := s.agent.EnqueueTask(conn.AgentID, "stop_tunnel", conn); err != nil {
		conn.Status = "error"
		conn.LastError = err.Error()
		_ = s.store.UpdateConnection(conn)
		return store.Connection{}, err
	}
	s.audit.Record(userID, "connection:stop", conn.ID)
	return s.waitFor(connectionID)
}

func (s *ConnectionService) waitFor(connectionID string) (store.Connection, error) {
	deadline := time.Now().Add(s.waitTimeout)
	for {
		conn, ok := s.store.GetConnection(connectionID)
		if !ok {
			return store.Connection{}, fmt.Errorf("connection %s not found", connectionID)
		}
		switch conn.Status {
		case "running", "stopped":
			return conn, nil
		case "error":
			return conn, errors.New(conn.LastError)
		}
		if time.Now().After(deadline) {
			return conn, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func validateConnection(conn store.Connection) error {
	switch store.NormalizeConnectionTransport(conn.Transport) {
	case store.ConnectionTransportTCP:
	default:
		return fmt.Errorf("unsupported transport %q", conn.Transport)
	}

	switch conn.Mode {
	case store.ConnectionModeSSH, store.ConnectionModeDirect:
	default:
		return fmt.Errorf("unsupported connection mode %q", conn.Mode)
	}

	if strings.TrimSpace(conn.Target.Host) == "" {
		return errors.New("target host is required")
	}
	if conn.Target.Port <= 0 {
		return errors.New("target port must be positive")
	}

	if conn.Mode == store.ConnectionModeDirect {
		return nil
	}

	if strings.TrimSpace(conn.Jump.Host) == "" {
		return errors.New("jump host is required for ssh mode")
	}
	if conn.Jump.Port <= 0 {
		return errors.New("jump port must be positive for ssh mode")
	}
	if strings.TrimSpace(conn.Jump.User) == "" {
		return errors.New("jump user is required for ssh mode")
	}

	switch conn.Jump.AuthType {
	case "password":
		if strings.TrimSpace(conn.Jump.Password) == "" {
			return errors.New("jump password is required for ssh password auth")
		}
	case "key":
		if strings.TrimSpace(conn.Jump.KeyPath) == "" {
			return errors.New("jump key path is required for ssh key auth")
		}
	default:
		return fmt.Errorf("unsupported ssh auth type %q", conn.Jump.AuthType)
	}

	return nil
}
