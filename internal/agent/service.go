package agent

import (
	"errors"
	"time"

	"github.com/jacktea/bridge-plane/internal/store"
)

type TokenIssuer interface {
	IssueAgentToken(agent store.Agent) (string, error)
}

type agentStore interface {
	store.AgentTaskStore
	store.ConnectionStore
}

type Service struct {
	store       agentStore
	tokenIssuer TokenIssuer
}

type RegisterRequest struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	AdvertiseAddr string            `json:"advertiseAddr"`
	BindAddr      string            `json:"bindAddr"`
	Labels        map[string]string `json:"labels"`
}

type TaskReport struct {
	Status    string `json:"status"`
	LocalPort int    `json:"localPort"`
	Error     string `json:"error"`
}

func NewService(store agentStore, tokenIssuer TokenIssuer) *Service {
	return &Service{store: store, tokenIssuer: tokenIssuer}
}

func (s *Service) Register(req RegisterRequest) (store.Agent, string, error) {
	agent := s.store.UpsertAgent(store.Agent{
		ID:            req.ID,
		Name:          req.Name,
		Version:       req.Version,
		AdvertiseAddr: store.NormalizeAdvertiseAddr(req.AdvertiseAddr),
		BindAddr:      store.NormalizeAgentBindAddr(req.BindAddr),
		Labels:        req.Labels,
	})
	token, err := s.tokenIssuer.IssueAgentToken(agent)
	if err != nil {
		return store.Agent{}, "", err
	}
	return agent, token, nil
}

func (s *Service) Heartbeat(agentID string) error {
	_, err := s.store.HeartbeatAgent(agentID)
	return err
}

func (s *Service) Offline(agentID string) error {
	_, err := s.store.SetAgentStatus(agentID, "offline")
	return err
}

func (s *Service) List() []store.Agent {
	return s.store.ListAgents()
}

func (s *Service) Get(agentID string) (store.Agent, bool) {
	return s.store.GetAgent(agentID)
}

func (s *Service) Delete(agentID string) error {
	agent, ok := s.store.GetAgent(agentID)
	if !ok {
		return errors.New("agent not found")
	}
	if agent.Status != "offline" {
		return errors.New("only offline agents can be deleted")
	}
	for _, conn := range s.store.ListConnections() {
		if conn.AgentID == agentID {
			return errors.New("agent is still referenced by existing connections")
		}
	}
	return s.store.DeleteAgent(agentID)
}

func (s *Service) EnqueueTask(agentID, taskType string, conn store.Connection) (store.AgentTask, error) {
	agent, ok := s.store.GetAgent(agentID)
	if !ok {
		return store.AgentTask{}, errors.New("agent not found")
	}
	if agent.Status != "online" {
		return store.AgentTask{}, errors.New("agent is offline")
	}

	task := store.AgentTask{
		ID:           store.NewID("task"),
		AgentID:      agentID,
		Type:         taskType,
		ConnectionID: conn.ID,
		Connection:   conn,
		Status:       "pending",
	}
	if err := s.store.CreateTask(task); err != nil {
		return store.AgentTask{}, err
	}
	return task, nil
}

func (s *Service) Poll(agentID string) (store.AgentTask, bool, error) {
	if err := s.Heartbeat(agentID); err != nil {
		return store.AgentTask{}, false, err
	}
	task, ok := s.store.PollPendingTask(agentID)
	return task, ok, nil
}

func (s *Service) Report(agentID, taskID string, report TaskReport) error {
	task, ok := s.store.GetTask(taskID)
	if !ok {
		return errors.New("task not found")
	}
	if task.AgentID != agentID {
		return errors.New("task does not belong to agent")
	}
	_, err := s.store.UpdateTaskResult(taskID, report.Status, report.LocalPort, report.Error)
	return err
}

func (s *Service) MarkOffline(timeout time.Duration) []store.Agent {
	return s.store.MarkAgentsOffline(time.Now().UTC().Add(-timeout))
}
