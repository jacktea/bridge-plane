package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	"github.com/jacktea/bridge-plane/pkg/logger"
)

func TestHandlerServesRootDeploymentWithoutContentPath(t *testing.T) {
	handler := newTestServerHandler(t, "")

	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"admin","password":"admin123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginResp := httptest.NewRecorder()
	handler.ServeHTTP(loginResp, loginReq)
	if loginResp.Code != http.StatusOK {
		t.Fatalf("expected root login to work, got %d with %s", loginResp.Code, loginResp.Body.String())
	}

	indexResp := httptest.NewRecorder()
	handler.ServeHTTP(indexResp, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexResp.Code != http.StatusOK {
		t.Fatalf("expected root index to work, got %d", indexResp.Code)
	}
	if !strings.Contains(indexResp.Body.String(), "BridgePlane") {
		t.Fatalf("expected index.html body, got %q", indexResp.Body.String())
	}
}

func TestHandlerAppliesContentPathToAPIAndStaticFiles(t *testing.T) {
	handler := newTestServerHandler(t, "/bridge-plane")

	redirectResp := httptest.NewRecorder()
	handler.ServeHTTP(redirectResp, httptest.NewRequest(http.MethodGet, "/bridge-plane", nil))
	if redirectResp.Code != http.StatusPermanentRedirect {
		t.Fatalf("expected content path redirect, got %d", redirectResp.Code)
	}
	if location := redirectResp.Header().Get("Location"); location != "/bridge-plane/" {
		t.Fatalf("expected redirect to /bridge-plane/, got %q", location)
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/bridge-plane/api/login", bytes.NewBufferString(`{"username":"admin","password":"admin123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginResp := httptest.NewRecorder()
	handler.ServeHTTP(loginResp, loginReq)
	if loginResp.Code != http.StatusOK {
		t.Fatalf("expected prefixed login to work, got %d with %s", loginResp.Code, loginResp.Body.String())
	}

	rootLoginResp := httptest.NewRecorder()
	rootLoginReq := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"admin","password":"admin123"}`))
	rootLoginReq.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rootLoginResp, rootLoginReq)
	if rootLoginResp.Code != http.StatusNotFound {
		t.Fatalf("expected root login to be hidden, got %d", rootLoginResp.Code)
	}

	indexResp := httptest.NewRecorder()
	handler.ServeHTTP(indexResp, httptest.NewRequest(http.MethodGet, "/bridge-plane/", nil))
	if indexResp.Code != http.StatusOK {
		t.Fatalf("expected prefixed index to work, got %d", indexResp.Code)
	}
	if !strings.Contains(indexResp.Body.String(), "BridgePlane") {
		t.Fatalf("expected index.html body, got %q", indexResp.Body.String())
	}

	assetResp := httptest.NewRecorder()
	handler.ServeHTTP(assetResp, httptest.NewRequest(http.MethodGet, "/bridge-plane/assets/app.js", nil))
	if assetResp.Code != http.StatusOK {
		t.Fatalf("expected prefixed asset to work, got %d", assetResp.Code)
	}
	if !strings.Contains(assetResp.Body.String(), "bridge-plane") {
		t.Fatalf("expected asset body, got %q", assetResp.Body.String())
	}

	fallbackResp := httptest.NewRecorder()
	handler.ServeHTTP(fallbackResp, httptest.NewRequest(http.MethodGet, "/bridge-plane/anything", nil))
	if fallbackResp.Code != http.StatusOK {
		t.Fatalf("expected SPA fallback to work, got %d", fallbackResp.Code)
	}
	if !strings.Contains(fallbackResp.Body.String(), "BridgePlane") {
		t.Fatalf("expected index fallback body, got %q", fallbackResp.Body.String())
	}
}

func TestDeleteOfflineAgentAPI(t *testing.T) {
	handler := newTestServerHandler(t, "")
	userToken := loginTestUser(t, handler)
	onlineToken := registerAgent(t, handler, "agent-online")
	offlineToken := registerAgent(t, handler, "agent-offline")

	onlineDeleteReq := httptest.NewRequest(http.MethodDelete, "/api/agents/agent-online", nil)
	onlineDeleteReq.Header.Set("Authorization", "Bearer "+userToken)
	onlineDeleteResp := httptest.NewRecorder()
	handler.ServeHTTP(onlineDeleteResp, onlineDeleteReq)
	if onlineDeleteResp.Code != http.StatusBadRequest || !strings.Contains(onlineDeleteResp.Body.String(), "only offline agents can be deleted") {
		t.Fatalf("expected online agent delete rejection, got %d %s", onlineDeleteResp.Code, onlineDeleteResp.Body.String())
	}

	offlineReq := httptest.NewRequest(http.MethodPost, "/api/agents/offline", bytes.NewBufferString(`{}`))
	offlineReq.Header.Set("Authorization", "Bearer "+offlineToken)
	offlineResp := httptest.NewRecorder()
	handler.ServeHTTP(offlineResp, offlineReq)
	if offlineResp.Code != http.StatusOK {
		t.Fatalf("expected offline request success, got %d %s", offlineResp.Code, offlineResp.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/agents/agent-offline", nil)
	deleteReq.Header.Set("Authorization", "Bearer "+userToken)
	deleteResp := httptest.NewRecorder()
	handler.ServeHTTP(deleteResp, deleteReq)
	if deleteResp.Code != http.StatusOK {
		t.Fatalf("expected offline agent deletion, got %d %s", deleteResp.Code, deleteResp.Body.String())
	}

	heartbeatReq := httptest.NewRequest(http.MethodPost, "/api/agents/heartbeat", bytes.NewBufferString(`{}`))
	heartbeatReq.Header.Set("Authorization", "Bearer "+onlineToken)
	heartbeatResp := httptest.NewRecorder()
	handler.ServeHTTP(heartbeatResp, heartbeatReq)
	if heartbeatResp.Code != http.StatusOK {
		t.Fatalf("expected untouched online agent heartbeat success, got %d %s", heartbeatResp.Code, heartbeatResp.Body.String())
	}
}

func newTestServerHandler(t *testing.T, contentPath string) http.Handler {
	t.Helper()

	webDir := t.TempDir()
	assetsDir := filepath.Join(webDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("create assets dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<!doctype html><title>BridgePlane</title><div id=\"root\"></div>"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "app.js"), []byte("console.log('bridge-plane');"), 0o600); err != nil {
		t.Fatalf("write asset: %v", err)
	}

	memStore := store.NewMemoryStore()
	auditSvc := audit.NewService(memStore)
	jwtManager := jwtpkg.NewManager("test-secret")
	authSvc := auth.NewService(memStore, auditSvc, jwtManager, time.Hour, time.Hour)
	agentSvc := agentservice.NewService(memStore, authSvc)
	secretSvc := secretservice.NewService(memStore, auditSvc)
	connSvc := manager.NewConnectionService(memStore, auditSvc, agentSvc, secretSvc, time.Second)

	passwordHash, err := auth.HashPassword("admin123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := memStore.CreateUser(store.User{
		ID:       "usr_admin",
		Username: "admin",
		Password: passwordHash,
		Role:     "admin",
	}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	server := NewServer(config.ServerConfig{
		JWTSecret:           "test-secret",
		AgentBootstrapToken: "agent-bootstrap-token",
		UserTokenTTL:        time.Hour,
		AgentTokenTTL:       time.Hour,
		WebDir:              webDir,
		ContentPath:         contentPath,
	}, memStore, authSvc, auditSvc, agentSvc, secretSvc, connSvc, logger.New("test"))

	return server.Handler()
}

func loginTestUser(t *testing.T, handler http.Handler) string {
	t.Helper()

	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"admin","password":"admin123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginResp := httptest.NewRecorder()
	handler.ServeHTTP(loginResp, loginReq)
	if loginResp.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginResp.Code, loginResp.Body.String())
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	return payload.Token
}

func registerAgent(t *testing.T, handler http.Handler, agentID string) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/api/agents/register", bytes.NewBufferString(`{"id":"`+agentID+`","name":"edge","version":"1.0.0","bootstrapToken":"agent-bootstrap-token"}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("register agent %s failed: %d %s", agentID, resp.Code, resp.Body.String())
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	return payload.Token
}
