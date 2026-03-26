package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/jacktea/bridge-plane/internal/audit"
	"github.com/jacktea/bridge-plane/internal/store"
	jwtpkg "github.com/jacktea/bridge-plane/pkg/jwt"
)

type contextKey string

const identityKey contextKey = "identity"

type Identity struct {
	Subject  string `json:"subject"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Kind     string `json:"kind"`
}

type Service struct {
	store         store.UserStore
	audit         *audit.Service
	jwt           *jwtpkg.Manager
	userTokenTTL  time.Duration
	agentTokenTTL time.Duration
}

func NewService(store store.UserStore, audit *audit.Service, jwt *jwtpkg.Manager, userTokenTTL, agentTokenTTL time.Duration) *Service {
	return &Service{
		store:         store,
		audit:         audit,
		jwt:           jwt,
		userTokenTTL:  userTokenTTL,
		agentTokenTTL: agentTokenTTL,
	}
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func VerifyPassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

func (s *Service) Login(username, password string) (string, store.User, error) {
	user, ok := s.store.GetUserByUsername(username)
	if !ok {
		return "", store.User{}, errors.New("invalid credentials")
	}
	if err := VerifyPassword(user.Password, password); err != nil {
		return "", store.User{}, errors.New("invalid credentials")
	}
	token, err := s.jwt.Issue(jwtpkg.Claims{
		Sub:      user.ID,
		Username: user.Username,
		Role:     user.Role,
		Kind:     "user",
	}, s.userTokenTTL)
	if err != nil {
		return "", store.User{}, err
	}
	s.audit.Record(user.ID, "user:login", user.Username)
	return token, user, nil
}

func (s *Service) IssueAgentToken(agent store.Agent) (string, error) {
	return s.jwt.Issue(jwtpkg.Claims{
		Sub:      agent.ID,
		Username: agent.Name,
		Role:     "agent",
		Kind:     "agent",
	}, s.agentTokenTTL)
}

func (s *Service) ParseToken(token string) (Identity, error) {
	claims, err := s.jwt.Parse(token)
	if err != nil {
		return Identity{}, err
	}
	return Identity{
		Subject:  claims.Sub,
		Username: claims.Username,
		Role:     claims.Role,
		Kind:     claims.Kind,
	}, nil
}

func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r.Header.Get("Authorization"))
		if token == "" {
			writeUnauthorized(w)
			return
		}
		identity, err := s.ParseToken(token)
		if err != nil {
			writeUnauthorized(w)
			return
		}
		ctx := context.WithValue(r.Context(), identityKey, identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func IdentityFromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityKey).(Identity)
	return identity, ok
}

func bearerToken(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
}
