package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	agentservice "github.com/jacktea/db-gateway/internal/agent"
	"github.com/jacktea/db-gateway/internal/api"
	"github.com/jacktea/db-gateway/internal/audit"
	"github.com/jacktea/db-gateway/internal/auth"
	"github.com/jacktea/db-gateway/internal/manager"
	"github.com/jacktea/db-gateway/internal/scheduler"
	"github.com/jacktea/db-gateway/internal/store"
	"github.com/jacktea/db-gateway/pkg/config"
	jwtpkg "github.com/jacktea/db-gateway/pkg/jwt"
	"github.com/jacktea/db-gateway/pkg/logger"
)

func main() {
	cfg, err := config.LoadServerConfig()
	if err != nil {
		log.Fatalf("load server config: %v", err)
	}
	log := logger.New("server")

	memStore := store.NewMemoryStore()
	auditService := audit.NewService(memStore)
	jwtManager := jwtpkg.NewManager(cfg.JWTSecret)
	authService := auth.NewService(memStore, auditService, jwtManager, cfg.UserTokenTTL, cfg.AgentTokenTTL)
	agentSvc := agentservice.NewService(memStore, authService)
	connSvc := manager.NewConnectionService(memStore, auditService, agentSvc, cfg.ServerWaitTimeout)

	adminHash, err := auth.HashPassword(cfg.AdminPassword)
	if err != nil {
		log.Fatalf("hash admin password: %v", err)
	}
	if _, exists := memStore.GetUserByUsername(cfg.AdminUsername); !exists {
		if err := memStore.CreateUser(store.User{
			ID:       store.NewID("usr"),
			Username: cfg.AdminUsername,
			Password: adminHash,
			Role:     "admin",
		}); err != nil {
			log.Fatalf("seed admin user: %v", err)
		}
	}

	server := api.NewServer(cfg, memStore, authService, auditService, agentSvc, connSvc, log)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	go scheduler.NewOfflineWatcher(agentSvc, 10*time.Second, cfg.AgentOfflineAfter, log).Run(ctx)

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	log.Printf("control plane listening on %s", cfg.ListenAddr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("listen: %v", err)
	}
}
