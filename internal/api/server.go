package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	agentservice "github.com/jacktea/bridge-plane/internal/agent"
	"github.com/jacktea/bridge-plane/internal/audit"
	"github.com/jacktea/bridge-plane/internal/auth"
	"github.com/jacktea/bridge-plane/internal/manager"
	"github.com/jacktea/bridge-plane/internal/rbac"
	secretservice "github.com/jacktea/bridge-plane/internal/secret"
	"github.com/jacktea/bridge-plane/internal/store"
	"github.com/jacktea/bridge-plane/pkg/config"
	"github.com/jacktea/bridge-plane/pkg/logger"
)

type Server struct {
	config     config.ServerConfig
	users      store.UserStore
	auth       *auth.Service
	audit      *audit.Service
	agent      *agentservice.Service
	secret     *secretservice.Service
	connection *manager.ConnectionService
	logger     *logger.Logger
}

func NewServer(cfg config.ServerConfig, users store.UserStore, authService *auth.Service, auditService *audit.Service, agentService *agentservice.Service, secretService *secretservice.Service, connectionService *manager.ConnectionService, log *logger.Logger) *Server {
	return &Server{
		config:     cfg,
		users:      users,
		auth:       authService,
		audit:      auditService,
		agent:      agentService,
		secret:     secretService,
		connection: connectionService,
		logger:     log,
	}
}

func (s *Server) Handler() http.Handler {
	root := s.rootHandler()
	if s.config.ContentPath != "" {
		root = s.withContentPath(root)
	}
	return s.withCORS(root)
}

func (s *Server) rootHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/login", s.handleLogin)
	mux.Handle("/api/me", s.auth.Middleware(http.HandlerFunc(s.handleMe)))
	mux.Handle("/api/users", s.auth.Middleware(http.HandlerFunc(s.handleUsers)))
	mux.Handle("/api/connections", s.auth.Middleware(http.HandlerFunc(s.handleConnections)))
	mux.Handle("/api/connections/", s.auth.Middleware(http.HandlerFunc(s.handleConnectionActions)))
	mux.Handle("/api/secrets", s.auth.Middleware(http.HandlerFunc(s.handleSecrets)))
	mux.Handle("/api/secrets/", s.auth.Middleware(http.HandlerFunc(s.handleSecretActions)))
	mux.HandleFunc("/api/agents/register", s.handleAgentRegister)
	mux.Handle("/api/agents", s.auth.Middleware(http.HandlerFunc(s.handleAgents)))
	mux.Handle("/api/agents/", s.auth.Middleware(http.HandlerFunc(s.handleAgentActions)))
	mux.Handle("/api/agents/heartbeat", s.auth.Middleware(http.HandlerFunc(s.handleAgentHeartbeat)))
	mux.Handle("/api/agents/offline", s.auth.Middleware(http.HandlerFunc(s.handleAgentOffline)))
	mux.Handle("/api/agents/poll", s.auth.Middleware(http.HandlerFunc(s.handleAgentPoll)))
	mux.Handle("/api/agents/tasks/", s.auth.Middleware(http.HandlerFunc(s.handleAgentTaskReport)))
	mux.Handle("/api/audit", s.auth.Middleware(http.HandlerFunc(s.handleAudit)))

	if info, err := os.Stat(s.config.WebDir); err == nil && info.IsDir() {
		mux.HandleFunc("/", s.handleStatic)
	}

	return mux
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	clean := filepath.Clean(r.URL.Path)
	if clean == "." || clean == "/" {
		http.ServeFile(w, r, filepath.Join(s.config.WebDir, "index.html"))
		return
	}
	target := filepath.Join(s.config.WebDir, strings.TrimPrefix(clean, "/"))
	if _, err := os.Stat(target); err != nil {
		http.ServeFile(w, r, filepath.Join(s.config.WebDir, "index.html"))
		return
	}
	http.ServeFile(w, r, target)
}

func (s *Server) withContentPath(next http.Handler) http.Handler {
	contentPath := s.config.ContentPath
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == contentPath:
			redirectTarget := contentPath + "/"
			if rawQuery := r.URL.RawQuery; rawQuery != "" {
				redirectTarget = contentPath + "/?" + rawQuery
			}
			http.Redirect(w, r, redirectTarget, http.StatusPermanentRedirect)
			return
		case !strings.HasPrefix(r.URL.Path, contentPath+"/"):
			http.NotFound(w, r)
			return
		}

		trimmedPath := strings.TrimPrefix(r.URL.Path, contentPath)
		if trimmedPath == "" {
			trimmedPath = "/"
		}

		cloned := r.Clone(r.Context())
		cloned.URL = cloneURL(r.URL)
		cloned.URL.Path = trimmedPath
		if cloned.URL.RawPath != "" && strings.HasPrefix(cloned.URL.RawPath, contentPath) {
			cloned.URL.RawPath = strings.TrimPrefix(cloned.URL.RawPath, contentPath)
			if cloned.URL.RawPath == "" {
				cloned.URL.RawPath = "/"
			}
		}
		next.ServeHTTP(w, cloned)
	})
}

func cloneURL(src *url.URL) *url.URL {
	if src == nil {
		return &url.URL{}
	}
	cloned := *src
	return &cloned
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	token, user, err := s.auth.Login(req.Username, req.Password)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user": map[string]string{
			"id":       user.ID,
			"username": user.Username,
			"role":     user.Role,
		},
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || identity.Kind != "user" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, identity)
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := s.requireUserPermission(w, r, "user:list"); !ok {
			return
		}
		writeJSON(w, http.StatusOK, s.users.ListUsers())
	case http.MethodPost:
		identity, ok := s.requireUserPermission(w, r, "user:create")
		if !ok {
			return
		}
		if !rbac.HasPermission(identity.Role, "user:create") && identity.Role != "admin" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
			return
		}
		if !rbac.IsValidRole(req.Role) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid role"})
			return
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		user := store.User{
			ID:       store.NewID("usr"),
			Username: req.Username,
			Password: hash,
			Role:     req.Role,
		}
		if err := s.users.CreateUser(user); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		s.audit.Record(identity.Subject, "user:create", user.ID)
		writeJSON(w, http.StatusCreated, user)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := s.requireUserPermission(w, r, "connection:list"); !ok {
			return
		}
		writeJSON(w, http.StatusOK, s.connection.List())
	case http.MethodPost:
		identity, ok := s.requireUserPermission(w, r, "connection:create")
		if !ok {
			return
		}
		var conn store.Connection
		if err := json.NewDecoder(r.Body).Decode(&conn); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
			return
		}
		created, err := s.connection.Create(identity.Subject, conn)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleConnectionActions(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/connections/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) == 1 && parts[0] != "" {
		connectionID := parts[0]
		switch r.Method {
		case http.MethodPut:
			identity, ok := s.requireUserPermission(w, r, "connection:update")
			if !ok {
				return
			}
			var conn store.Connection
			if err := json.NewDecoder(r.Body).Decode(&conn); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
				return
			}
			updated, err := s.connection.Update(identity.Subject, connectionID, conn)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, updated)
		case http.MethodDelete:
			identity, ok := s.requireUserPermission(w, r, "connection:delete")
			if !ok {
				return
			}
			if err := s.connection.Delete(identity.Subject, connectionID); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		default:
			methodNotAllowed(w)
		}
		return
	}
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	connectionID := parts[0]
	action := parts[1]
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var (
		identity auth.Identity
		ok       bool
		conn     store.Connection
		err      error
	)

	switch action {
	case "start":
		identity, ok = s.requireUserPermission(w, r, "connection:start")
		if !ok {
			return
		}
		conn, err = s.connection.Start(identity.Subject, connectionID)
	case "stop":
		identity, ok = s.requireUserPermission(w, r, "connection:stop")
		if !ok {
			return
		}
		conn, err = s.connection.Stop(identity.Subject, connectionID)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, conn)
}

func (s *Server) handleSecrets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := s.requireUserPermission(w, r, "secret:list"); !ok {
			return
		}
		writeJSON(w, http.StatusOK, s.secret.List())
	case http.MethodPost:
		identity, ok := s.requireUserPermission(w, r, "secret:create")
		if !ok {
			return
		}
		var secret store.Secret
		if err := json.NewDecoder(r.Body).Decode(&secret); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
			return
		}
		created, err := s.secret.Create(identity.Subject, secret)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleSecretActions(w http.ResponseWriter, r *http.Request) {
	secretID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/secrets/"), "/")
	if secretID == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}
	identity, ok := s.requireUserPermission(w, r, "secret:delete")
	if !ok {
		return
	}
	if err := s.secret.Delete(identity.Subject, secretID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAgentRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		ID             string            `json:"id"`
		Name           string            `json:"name"`
		Version        string            `json:"version"`
		AdvertiseAddr  string            `json:"advertiseAddr"`
		BindAddr       string            `json:"bindAddr"`
		Labels         map[string]string `json:"labels"`
		BootstrapToken string            `json:"bootstrapToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if req.BootstrapToken != s.config.AgentBootstrapToken {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid bootstrap token"})
		return
	}
	agent, token, err := s.agent.Register(agentservice.RegisterRequest{
		ID:            req.ID,
		Name:          req.Name,
		Version:       req.Version,
		AdvertiseAddr: req.AdvertiseAddr,
		BindAddr:      req.BindAddr,
		Labels:        req.Labels,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"agent": agent,
		"token": token,
	})
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	if _, ok := s.requireUserPermission(w, r, "agent:list"); !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.agent.List())
}

func (s *Server) handleAgentActions(w http.ResponseWriter, r *http.Request) {
	agentID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agents/"), "/")
	if agentID == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}
	identity, ok := s.requireUserPermission(w, r, "agent:delete")
	if !ok {
		return
	}
	if err := s.agent.Delete(agentID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.audit.Record(identity.Subject, "agent:delete", agentID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	identity, err := s.requireAgent(w, r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	if err := s.agent.Heartbeat(identity.Subject); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAgentOffline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	identity, err := s.requireAgent(w, r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	if err := s.agent.Offline(identity.Subject); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAgentPoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	identity, err := s.requireAgent(w, r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	task, ok, err := s.agent.Poll(identity.Subject)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"task": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) handleAgentTaskReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	identity, err := s.requireAgent(w, r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	taskID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agents/tasks/"), "/")
	if !strings.HasSuffix(taskID, "/report") {
		http.NotFound(w, r)
		return
	}
	taskID = strings.TrimSuffix(taskID, "/report")
	if taskID == "" {
		http.NotFound(w, r)
		return
	}
	var report agentservice.TaskReport
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if err := s.agent.Report(identity.Subject, taskID, report); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	if _, ok := s.requireUserPermission(w, r, "audit:list"); !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.audit.List())
}

func (s *Server) requireUserPermission(w http.ResponseWriter, r *http.Request, permission string) (auth.Identity, bool) {
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || identity.Kind != "user" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return auth.Identity{}, false
	}
	if identity.Role != "admin" && !rbac.HasPermission(identity.Role, permission) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return auth.Identity{}, false
	}
	return identity, true
}

func (s *Server) requireAgent(w http.ResponseWriter, r *http.Request) (auth.Identity, error) {
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || identity.Kind != "agent" {
		return auth.Identity{}, errors.New("unauthorized")
	}
	return identity, nil
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}
