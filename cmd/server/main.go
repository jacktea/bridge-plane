package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	agentservice "github.com/jacktea/bridge-plane/internal/agent"
	"github.com/jacktea/bridge-plane/internal/api"
	"github.com/jacktea/bridge-plane/internal/audit"
	"github.com/jacktea/bridge-plane/internal/auth"
	"github.com/jacktea/bridge-plane/internal/manager"
	"github.com/jacktea/bridge-plane/internal/scheduler"
	secretservice "github.com/jacktea/bridge-plane/internal/secret"
	"github.com/jacktea/bridge-plane/internal/store"
	"github.com/jacktea/bridge-plane/pkg/config"
	jwtpkg "github.com/jacktea/bridge-plane/pkg/jwt"
	"github.com/jacktea/bridge-plane/pkg/logger"
)

func main() {
	var configFile string
	flag.StringVar(&configFile, "c", "", "config file path")
	flag.Parse()

	cfg, err := config.LoadServerConfig(configFile)
	if err != nil {
		log.Fatalf("load server config: %v", err)
	}
	log := logger.New("server")

	serverStore, err := store.OpenServerStore(cfg)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer serverStore.Close()

	auditService := audit.NewService(serverStore)
	jwtManager := jwtpkg.NewManager(cfg.JWTSecret)
	authService := auth.NewService(serverStore, auditService, jwtManager, cfg.UserTokenTTL, cfg.AgentTokenTTL)
	agentSvc := agentservice.NewService(serverStore, authService)
	secretSvc := secretservice.NewService(serverStore, auditService)
	connSvc := manager.NewConnectionService(serverStore, auditService, agentSvc, secretSvc, cfg.ServerWaitTimeout)

	adminHash, err := auth.HashPassword(cfg.AdminPassword)
	if err != nil {
		log.Fatalf("hash admin password: %v", err)
	}
	if _, exists := serverStore.GetUserByUsername(cfg.AdminUsername); !exists {
		if err := serverStore.CreateUser(store.User{
			ID:       store.NewID("usr"),
			Username: cfg.AdminUsername,
			Password: adminHash,
			Role:     "admin",
		}); err != nil {
			log.Fatalf("seed admin user: %v", err)
		}
	}

	server := api.NewServer(cfg, serverStore, authService, auditService, agentSvc, secretSvc, connSvc, log)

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
