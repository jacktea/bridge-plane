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
content_path: "/from-file/"
store_backend: "sqlite"
sqlite_path: "/tmp/bridgeplane.db"
`), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	t.Setenv("BRIDGEPLANE_SERVER_CONFIG_FILE", configPath)
	t.Setenv("BRIDGEPLANE_WEB_DIR", "dist-from-env")
	t.Setenv("BRIDGEPLANE_SERVER_CONTENT_PATH", "/from-env/")

	cfg, err := LoadServerConfig("")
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
	if cfg.ContentPath != "/from-env" {
		t.Fatalf("expected normalized env override for content path, got %q", cfg.ContentPath)
	}
	if cfg.StoreBackend != "sqlite" {
		t.Fatalf("expected file store backend, got %q", cfg.StoreBackend)
	}
	if cfg.SQLitePath != "/tmp/bridgeplane.db" {
		t.Fatalf("expected file sqlite path, got %q", cfg.SQLitePath)
	}
}

func TestLoadAgentConfigFromFileAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "agent.yaml")
	if err := os.WriteFile(configPath, []byte(`
name: "file-agent"
control_plane_url: "http://file-server:8080"
bind_addr: "127.0.0.1"
port_range: "20000-20010"
bootstrap_token: "file-bootstrap"
`), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	t.Setenv("BRIDGEPLANE_AGENT_CONFIG_FILE", configPath)
	t.Setenv("BRIDGEPLANE_AGENT_BIND_ADDR", "0.0.0.0")
	t.Setenv("BRIDGEPLANE_AGENT_PORT_RANGE", "21000-21010")

	cfg, err := LoadAgentConfig("")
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
	if cfg.PortRange != "21000-21010" {
		t.Fatalf("expected env override for port range, got %q", cfg.PortRange)
	}
}

func TestLoadServerConfigDefaultsToMemoryStore(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "server.yaml")
	if err := os.WriteFile(configPath, []byte(`
jwt_secret: "file-secret"
agent_bootstrap_token: "file-token"
`), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	t.Setenv("BRIDGEPLANE_SERVER_CONFIG_FILE", configPath)

	cfg, err := LoadServerConfig("")
	if err != nil {
		t.Fatalf("LoadServerConfig() error = %v", err)
	}
	if cfg.StoreBackend != "memory" {
		t.Fatalf("expected default memory backend, got %q", cfg.StoreBackend)
	}
	if cfg.SQLitePath != "" {
		t.Fatalf("expected empty sqlite path, got %q", cfg.SQLitePath)
	}
}

func TestLoadServerConfigRejectsSQLiteWithoutPath(t *testing.T) {
	t.Setenv("BRIDGEPLANE_JWT_SECRET", "secret")
	t.Setenv("BRIDGEPLANE_AGENT_BOOTSTRAP_TOKEN", "token")
	t.Setenv("BRIDGEPLANE_SERVER_STORE_BACKEND", "sqlite")

	if _, err := LoadServerConfig(""); err == nil {
		t.Fatalf("expected sqlite path validation error")
	}
}

func TestLoadServerConfigRejectsInvalidContentPath(t *testing.T) {
	t.Setenv("BRIDGEPLANE_JWT_SECRET", "secret")
	t.Setenv("BRIDGEPLANE_AGENT_BOOTSTRAP_TOKEN", "token")
	t.Setenv("BRIDGEPLANE_SERVER_CONTENT_PATH", "bridge-plane")

	if _, err := LoadServerConfig(""); err == nil {
		t.Fatalf("expected invalid content path validation error")
	}
}

func TestLoadAgentConfigRejectsInvalidPortRange(t *testing.T) {
	t.Setenv("BRIDGEPLANE_AGENT_NAME", "agent")
	t.Setenv("BRIDGEPLANE_CONTROL_PLANE_URL", "http://localhost:8080")
	t.Setenv("BRIDGEPLANE_AGENT_BOOTSTRAP_TOKEN", "token")
	t.Setenv("BRIDGEPLANE_AGENT_PORT_RANGE", "20010-20000")

	if _, err := LoadAgentConfig(""); err == nil {
		t.Fatalf("expected invalid port range validation error")
	}
}

func TestParsePortRange(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantA   int
		wantB   int
		wantErr bool
	}{
		{name: "empty", raw: "", wantA: 0, wantB: 0},
		{name: "valid", raw: "20000-20100", wantA: 20000, wantB: 20100},
		{name: "spaces", raw: " 20000 - 20100 ", wantA: 20000, wantB: 20100},
		{name: "bad format", raw: "20000", wantErr: true},
		{name: "bad integer", raw: "x-20100", wantErr: true},
		{name: "descending", raw: "20100-20000", wantErr: true},
		{name: "out of range", raw: "0-20000", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start, end, err := ParsePortRange(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParsePortRange(%q) error = %v", tc.raw, err)
			}
			if start != tc.wantA || end != tc.wantB {
				t.Fatalf("ParsePortRange(%q) = %d-%d, want %d-%d", tc.raw, start, end, tc.wantA, tc.wantB)
			}
		})
	}
}

func TestNormalizeContentPath(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "empty", raw: "", want: ""},
		{name: "root", raw: "/", want: ""},
		{name: "valid", raw: "/bridge-plane", want: "/bridge-plane"},
		{name: "trim trailing slash", raw: "/bridge-plane/", want: "/bridge-plane"},
		{name: "clean path", raw: "/bridge-plane/../ops", want: "/ops"},
		{name: "missing slash", raw: "bridge-plane", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeContentPath(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeContentPath(%q) error = %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("NormalizeContentPath(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
