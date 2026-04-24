package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jacktea/bridge-plane/internal/store"
)

var ErrUnauthorized = errors.New("request failed: unauthorized")

type APIClient struct {
	baseURL string
	client  *http.Client
	mu      sync.RWMutex
	token   string
}

func NewAPIClient(baseURL string) *APIClient {
	return &APIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *APIClient) GetToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

func (c *APIClient) SetToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = token
}

func (c *APIClient) Register(ctx context.Context, req RegisterRequest, bootstrapToken string) (store.Agent, string, error) {
	body, err := json.Marshal(map[string]any{
		"id":             req.ID,
		"name":           req.Name,
		"version":        req.Version,
		"advertiseAddr":  req.AdvertiseAddr,
		"bindAddr":       req.BindAddr,
		"labels":         req.Labels,
		"bootstrapToken": bootstrapToken,
	})
	if err != nil {
		return store.Agent{}, "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/agents/register", bytes.NewReader(body))
	if err != nil {
		return store.Agent{}, "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	var resp struct {
		Agent store.Agent `json:"agent"`
		Token string      `json:"token"`
		Error string      `json:"error"`
	}
	if err := c.doJSON(httpReq, &resp); err != nil {
		return store.Agent{}, "", err
	}
	c.SetToken(resp.Token)
	return resp.Agent, resp.Token, nil
}

func (c *APIClient) Heartbeat(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/agents/heartbeat", bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.GetToken())
	return c.doJSON(req, nil)
}

func (c *APIClient) Offline(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/agents/offline", bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.GetToken())
	return c.doJSON(req, nil)
}

func (c *APIClient) Poll(ctx context.Context) (*store.AgentTask, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/agents/poll", bytes.NewReader([]byte("{}")))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.GetToken())
	var resp struct {
		Task  *store.AgentTask `json:"task"`
		Error string           `json:"error"`
	}
	if err := c.doJSON(req, &resp); err != nil {
		return nil, err
	}
	return resp.Task, nil
}

func (c *APIClient) Report(ctx context.Context, taskID string, report TaskReport) error {
	body, err := json.Marshal(report)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/api/agents/tasks/%s/report", c.baseURL, taskID), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.GetToken())
	return c.doJSON(req, nil)
}

func (c *APIClient) doJSON(req *http.Request, out any) error {
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}

	if resp.StatusCode >= 400 {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&failure)
		if failure.Error == "" {
			failure.Error = resp.Status
		}
		return fmt.Errorf("request failed: %s", failure.Error)
	}

	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

