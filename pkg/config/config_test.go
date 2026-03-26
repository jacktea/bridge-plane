package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadServerConfigFromFileAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "server.yaml")
	if err := os.WriteFile(configPath, []byte(`
listen_addr: ":18080"
jwt_secret: "file-secret"
agent_bootstrap_token: "file-token"
web_dir: "dist-from-file"
`), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	t.Setenv("DBGW_SERVER_CONFIG_FILE", configPath)
	t.Setenv("DBGW_WEB_DIR", "dist-from-env")

	cfg, err := LoadServerConfig()
	if err != nil {
		t.Fatalf("LoadServerConfig() error = %v", err)
	}
	if cfg.ListenAddr != ":18080" {
		t.Fatalf("expected file listen addr, got %q", cfg.ListenAddr)
	}
	if cfg.JWTSecret != "file-secret" {
		t.Fatalf("expected file jwt secret, got %q", cfg.JWTSecret)
	}
	if cfg.WebDir != "dist-from-env" {
		t.Fatalf("expected env override for web dir, got %q", cfg.WebDir)
	}
}

func TestLoadAgentConfigFromFileAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "agent.yaml")
	if err := os.WriteFile(configPath, []byte(`
name: "file-agent"
control_plane_url: "http://file-server:8080"
bind_addr: "127.0.0.1"
bootstrap_token: "file-bootstrap"
`), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	t.Setenv("DBGW_AGENT_CONFIG_FILE", configPath)
	t.Setenv("DBGW_AGENT_BIND_ADDR", "0.0.0.0")

	cfg, err := LoadAgentConfig()
	if err != nil {
		t.Fatalf("LoadAgentConfig() error = %v", err)
	}
	if cfg.Name != "file-agent" {
		t.Fatalf("expected file name, got %q", cfg.Name)
	}
	if cfg.ControlPlaneURL != "http://file-server:8080" {
		t.Fatalf("expected file control plane url, got %q", cfg.ControlPlaneURL)
	}
	if cfg.BindAddr != "0.0.0.0" {
		t.Fatalf("expected env override for bind addr, got %q", cfg.BindAddr)
	}
}
