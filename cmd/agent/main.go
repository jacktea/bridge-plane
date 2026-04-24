package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	agentservice "github.com/jacktea/bridge-plane/internal/agent"
	"github.com/jacktea/bridge-plane/internal/tunnel"
	"github.com/jacktea/bridge-plane/pkg/config"
	"github.com/jacktea/bridge-plane/pkg/logger"
	"github.com/jacktea/bridge-plane/pkg/retry"
)

func main() {
	var configFile string
	flag.StringVar(&configFile, "c", "", "config file path")
	flag.Parse()

	cfg, err := config.LoadAgentConfig(configFile)
	if err != nil {
		log.Fatalf("load agent config: %v", err)
	}
	rangeStart, rangeEnd, err := config.ParsePortRange(cfg.PortRange)
	if err != nil {
		log.Fatalf("parse agent port range: %v", err)
	}
	cfg.ID = resolveAgentID(cfg.ID, cfg.Name)
	log := logger.New("agent")
	client := agentservice.NewAPIClient(cfg.ControlPlaneURL)
	runtime := tunnel.NewRuntimeManager(cfg.BindAddr, rangeStart, rangeEnd)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	unauthorizedCh := make(chan struct{}, 1)
	var agentID string

	for {
		if err := retry.Do(ctx, 10, 2*time.Second, func() error {
			agent, _, err := client.Register(ctx, agentservice.RegisterRequest{
				ID:            cfg.ID,
				Name:          cfg.Name,
				Version:       cfg.Version,
				AdvertiseAddr: cfg.AdvertiseAddr,
				BindAddr:      cfg.BindAddr,
				Labels: map[string]string{
					"mode": "edge",
				},
			}, cfg.BootstrapToken)
			if err == nil {
				agentID = agent.ID
				log.Printf("registered agent %s", agentID)
			}
			return err
		}); err != nil {
			if ctx.Err() != nil {
				break
			}
			log.Fatalf("register agent: %v", err)
		}

		workerCtx, workerCancel := context.WithCancel(ctx)
		go runHeartbeat(workerCtx, client, cfg.HeartbeatInterval, log, unauthorizedCh)
		go runPoller(workerCtx, client, runtime, cfg.PollInterval, log, unauthorizedCh)

		select {
		case <-ctx.Done():
			workerCancel()
			goto shutdown
		case <-unauthorizedCh:
			log.Printf("authentication expired for agent %s, re-registering...", agentID)
			workerCancel()
			time.Sleep(1 * time.Second)
			continue
		}
	}

shutdown:
	runtime.StopAll()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := client.Offline(shutdownCtx); err != nil {
		log.Printf("mark agent %s offline failed: %v", agentID, err)
	}
	log.Printf("agent %s shutting down", agentID)
}

func runHeartbeat(ctx context.Context, client *agentservice.APIClient, interval time.Duration, log *logger.Logger, unauthorizedCh chan<- struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := client.Heartbeat(ctx); err != nil {
				log.Printf("heartbeat failed: %v", err)
				if errors.Is(err, agentservice.ErrUnauthorized) {
					select {
					case unauthorizedCh <- struct{}{}:
					default:
					}
					return
				}
			}
		}
	}
}

func runPoller(ctx context.Context, client *agentservice.APIClient, runtime *tunnel.RuntimeManager, interval time.Duration, log *logger.Logger, unauthorizedCh chan<- struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			task, err := client.Poll(ctx)
			if err != nil {
				log.Printf("poll failed: %v", err)
				if errors.Is(err, agentservice.ErrUnauthorized) {
					select {
					case unauthorizedCh <- struct{}{}:
					default:
					}
					return
				}
				continue
			}
			if task == nil {
				continue
			}
			switch task.Type {
			case "start_tunnel":
				port, err := runtime.Start(task.Connection)
				report := agentservice.TaskReport{Status: "running", LocalPort: port}
				if err != nil {
					report.Status = "error"
					report.Error = err.Error()
				}
				if err := client.Report(ctx, task.ID, report); err != nil {
					log.Printf("report start task %s failed: %v", task.ID, err)
				}
			case "stop_tunnel":
				err := runtime.Stop(task.ConnectionID)
				report := agentservice.TaskReport{Status: "stopped"}
				if err != nil {
					report.Status = "error"
					report.Error = err.Error()
				}
				if err := client.Report(ctx, task.ID, report); err != nil {
					log.Printf("report stop task %s failed: %v", task.ID, err)
				}
			default:
				log.Printf("unknown task type %s", task.Type)
				_ = client.Report(ctx, task.ID, agentservice.TaskReport{
					Status: "error",
					Error:  "unknown task type",
				})
			}
		}
	}
}


func resolveAgentID(configuredID, agentName string) string {
	configuredID = strings.TrimSpace(configuredID)
	if configuredID != "" {
		return configuredID
	}

	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown-host"
	}

	base := sanitizeIDComponent(hostname) + "-" + sanitizeIDComponent(agentName)
	sum := sha1.Sum([]byte(fmt.Sprintf("%s:%s", hostname, agentName)))
	return "agt_" + base + "_" + hex.EncodeToString(sum[:4])
}

var nonIDChars = regexp.MustCompile(`[^a-z0-9]+`)

func sanitizeIDComponent(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "unknown"
	}
	value = nonIDChars.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")
	if value == "" {
		return "unknown"
	}
	return value
}
