package scheduler

import (
	"context"
	"time"

	agentservice "github.com/jacktea/db-gateway/internal/agent"
	"github.com/jacktea/db-gateway/pkg/logger"
)

type OfflineWatcher struct {
	agentService *agentservice.Service
	interval     time.Duration
	timeout      time.Duration
	logger       *logger.Logger
}

func NewOfflineWatcher(agentService *agentservice.Service, interval, timeout time.Duration, log *logger.Logger) *OfflineWatcher {
	return &OfflineWatcher{
		agentService: agentService,
		interval:     interval,
		timeout:      timeout,
		logger:       log,
	}
}

func (w *OfflineWatcher) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, agent := range w.agentService.MarkOffline(w.timeout) {
				w.logger.Printf("agent %s marked offline", agent.ID)
			}
		}
	}
}
