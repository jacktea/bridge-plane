package config

import (
	"errors"
	"fmt"
	"os"
	stdpath "path"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type ServerConfig struct {
	ListenAddr          string        `mapstructure:"listen_addr"`
	JWTSecret           string        `mapstructure:"jwt_secret"`
	UserTokenTTL        time.Duration `mapstructure:"user_token_ttl"`
	AgentTokenTTL       time.Duration `mapstructure:"agent_token_ttl"`
	AgentBootstrapToken string        `mapstructure:"agent_bootstrap_token"`
	AdminUsername       string        `mapstructure:"admin_username"`
	AdminPassword       string        `mapstructure:"admin_password"`
	AgentOfflineAfter   time.Duration `mapstructure:"agent_offline_after"`
	ServerWaitTimeout   time.Duration `mapstructure:"server_wait_timeout"`
	WebDir              string        `mapstructure:"web_dir"`
	ContentPath         string        `mapstructure:"content_path"`
	StoreBackend        string        `mapstructure:"store_backend"`
	SQLitePath          string        `mapstructure:"sqlite_path"`
}

type AgentConfig struct {
	ID                string        `mapstructure:"id"`
	Name              string        `mapstructure:"name"`
	Version           string        `mapstructure:"version"`
	ControlPlaneURL   string        `mapstructure:"control_plane_url"`
	AdvertiseAddr     string        `mapstructure:"advertise_addr"`
	BindAddr          string        `mapstructure:"bind_addr"`
	PortRange         string        `mapstructure:"port_range"`
	BootstrapToken    string        `mapstructure:"bootstrap_token"`
	HeartbeatInterval time.Duration `mapstructure:"heartbeat_interval"`
	PollInterval      time.Duration `mapstructure:"poll_interval"`
}

func LoadServerConfig(configFile string) (ServerConfig, error) {
	v := newConfigViper("server", configFile, "BRIDGEPLANE_SERVER_CONFIG_FILE")
	setServerDefaults(v)
	bindServerEnv(v)
	if err := readConfigFile(v); err != nil {
		return ServerConfig{}, err
	}

	cfg := ServerConfig{
		ListenAddr:          v.GetString("listen_addr"),
		JWTSecret:           v.GetString("jwt_secret"),
		UserTokenTTL:        v.GetDuration("user_token_ttl"),
		AgentTokenTTL:       v.GetDuration("agent_token_ttl"),
		AgentBootstrapToken: v.GetString("agent_bootstrap_token"),
		AdminUsername:       v.GetString("admin_username"),
		AdminPassword:       v.GetString("admin_password"),
		AgentOfflineAfter:   v.GetDuration("agent_offline_after"),
		ServerWaitTimeout:   v.GetDuration("server_wait_timeout"),
		WebDir:              v.GetString("web_dir"),
		ContentPath:         strings.TrimSpace(v.GetString("content_path")),
		StoreBackend:        v.GetString("store_backend"),
		SQLitePath:          strings.TrimSpace(v.GetString("sqlite_path")),
	}
	contentPath, err := NormalizeContentPath(cfg.ContentPath)
	if err != nil {
		return ServerConfig{}, err
	}
	cfg.ContentPath = contentPath
	return cfg, validateServerConfig(cfg)
}

func LoadAgentConfig(configFile string) (AgentConfig, error) {
	v := newConfigViper("agent", configFile, "BRIDGEPLANE_AGENT_CONFIG_FILE")
	setAgentDefaults(v)
	bindAgentEnv(v)
	if err := readConfigFile(v); err != nil {
		return AgentConfig{}, err
	}

	cfg := AgentConfig{
		ID:                strings.TrimSpace(v.GetString("id")),
		Name:              v.GetString("name"),
		Version:           v.GetString("version"),
		ControlPlaneURL:   v.GetString("control_plane_url"),
		AdvertiseAddr:     strings.TrimSpace(v.GetString("advertise_addr")),
		BindAddr:          v.GetString("bind_addr"),
		PortRange:         strings.TrimSpace(v.GetString("port_range")),
		BootstrapToken:    v.GetString("bootstrap_token"),
		HeartbeatInterval: v.GetDuration("heartbeat_interval"),
		PollInterval:      v.GetDuration("poll_interval"),
	}
	return cfg, validateAgentConfig(cfg)
}

func newConfigViper(configName string, explicitConfigFile string, configEnvNames ...string) *viper.Viper {
	v := viper.New()
	v.SetConfigName(configName)
	v.AddConfigPath(".")
	v.AddConfigPath("./config")
	v.AddConfigPath("/etc/bridge-plane")

	if explicitConfigFile != "" {
		v.SetConfigFile(explicitConfigFile)
	} else if explicitFile := firstNonEmptyEnv(configEnvNames...); explicitFile != "" {
		v.SetConfigFile(explicitFile)
	}
	return v
}

func bindServerEnv(v *viper.Viper) {
	mustBindEnv(v, "listen_addr", "BRIDGEPLANE_SERVER_ADDR")
	mustBindEnv(v, "jwt_secret", "BRIDGEPLANE_JWT_SECRET")
	mustBindEnv(v, "user_token_ttl", "BRIDGEPLANE_USER_TOKEN_TTL")
	mustBindEnv(v, "agent_token_ttl", "BRIDGEPLANE_AGENT_TOKEN_TTL")
	mustBindEnv(v, "agent_bootstrap_token", "BRIDGEPLANE_AGENT_BOOTSTRAP_TOKEN")
	mustBindEnv(v, "admin_username", "BRIDGEPLANE_ADMIN_USERNAME")
	mustBindEnv(v, "admin_password", "BRIDGEPLANE_ADMIN_PASSWORD")
	mustBindEnv(v, "agent_offline_after", "BRIDGEPLANE_AGENT_OFFLINE_AFTER")
	mustBindEnv(v, "server_wait_timeout", "BRIDGEPLANE_SERVER_WAIT_TIMEOUT")
	mustBindEnv(v, "web_dir", "BRIDGEPLANE_WEB_DIR")
	mustBindEnv(v, "content_path", "BRIDGEPLANE_SERVER_CONTENT_PATH")
	mustBindEnv(v, "store_backend", "BRIDGEPLANE_SERVER_STORE_BACKEND")
	mustBindEnv(v, "sqlite_path", "BRIDGEPLANE_SERVER_SQLITE_PATH")
}

func bindAgentEnv(v *viper.Viper) {
	mustBindEnv(v, "id", "BRIDGEPLANE_AGENT_ID")
	mustBindEnv(v, "name", "BRIDGEPLANE_AGENT_NAME")
	mustBindEnv(v, "version", "BRIDGEPLANE_AGENT_VERSION")
	mustBindEnv(v, "control_plane_url", "BRIDGEPLANE_CONTROL_PLANE_URL")
	mustBindEnv(v, "advertise_addr", "BRIDGEPLANE_AGENT_ADVERTISE_ADDR")
	mustBindEnv(v, "bind_addr", "BRIDGEPLANE_AGENT_BIND_ADDR")
	mustBindEnv(v, "port_range", "BRIDGEPLANE_AGENT_PORT_RANGE")
	mustBindEnv(v, "bootstrap_token", "BRIDGEPLANE_AGENT_BOOTSTRAP_TOKEN")
	mustBindEnv(v, "heartbeat_interval", "BRIDGEPLANE_AGENT_HEARTBEAT_INTERVAL")
	mustBindEnv(v, "poll_interval", "BRIDGEPLANE_AGENT_POLL_INTERVAL")
}

func mustBindEnv(v *viper.Viper, key string, envNames ...string) {
	args := append([]string{key}, envNames...)
	if err := v.BindEnv(args...); err != nil {
		panic(fmt.Errorf("bind env %s: %w", key, err))
	}
}

func firstNonEmptyEnv(envNames ...string) string {
	for _, envName := range envNames {
		if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
			return value
		}
	}
	return ""
}

func readConfigFile(v *viper.Viper) error {
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) {
			return nil
		}
		return fmt.Errorf("read config file: %w", err)
	}
	return nil
}

func setServerDefaults(v *viper.Viper) {
	v.SetDefault("listen_addr", ":8080")
	v.SetDefault("jwt_secret", "change-me-in-production")
	v.SetDefault("user_token_ttl", "24h")
	v.SetDefault("agent_token_ttl", "24h")
	v.SetDefault("agent_bootstrap_token", "agent-bootstrap-token")
	v.SetDefault("admin_username", "admin")
	v.SetDefault("admin_password", "admin123")
	v.SetDefault("agent_offline_after", "30s")
	v.SetDefault("server_wait_timeout", "12s")
	v.SetDefault("web_dir", "web/dist")
	v.SetDefault("content_path", "")
	v.SetDefault("store_backend", "memory")
	v.SetDefault("sqlite_path", "")
}

func setAgentDefaults(v *viper.Viper) {
	v.SetDefault("name", "edge-agent")
	v.SetDefault("version", "0.1.0")
	v.SetDefault("control_plane_url", "http://localhost:8080")
	v.SetDefault("bind_addr", "0.0.0.0")
	v.SetDefault("bootstrap_token", "agent-bootstrap-token")
	v.SetDefault("heartbeat_interval", "10s")
	v.SetDefault("poll_interval", "3s")
}

func validateServerConfig(cfg ServerConfig) error {
	if strings.TrimSpace(cfg.JWTSecret) == "" {
		return errors.New("jwt_secret is required")
	}
	if _, err := NormalizeContentPath(cfg.ContentPath); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.AgentBootstrapToken) == "" {
		return errors.New("agent_bootstrap_token is required")
	}
	switch strings.ToLower(strings.TrimSpace(cfg.StoreBackend)) {
	case "", "memory":
	case "sqlite":
		if strings.TrimSpace(cfg.SQLitePath) == "" {
			return errors.New("sqlite_path is required when store_backend=sqlite")
		}
	default:
		return fmt.Errorf("unsupported store_backend %q", cfg.StoreBackend)
	}
	return nil
}

func NormalizeContentPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		return "", nil
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "", errors.New("content_path must start with /")
	}

	cleaned := stdpath.Clean(trimmed)
	if cleaned == "." || cleaned == "/" {
		return "", nil
	}
	if !strings.HasPrefix(cleaned, "/") {
		return "", errors.New("content_path must start with /")
	}
	return cleaned, nil
}

func validateAgentConfig(cfg AgentConfig) error {
	if strings.TrimSpace(cfg.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(cfg.ControlPlaneURL) == "" {
		return errors.New("control_plane_url is required")
	}
	if strings.TrimSpace(cfg.BootstrapToken) == "" {
		return errors.New("bootstrap_token is required")
	}
	if _, _, err := ParsePortRange(cfg.PortRange); err != nil {
		return err
	}
	return nil
}

func ParsePortRange(raw string) (int, int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, 0, nil
	}

	parts := strings.Split(trimmed, "-")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("port_range must use start-end format")
	}

	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, fmt.Errorf("port_range start must be an integer")
	}
	end, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, fmt.Errorf("port_range end must be an integer")
	}
	if start < 1 || end < 1 || start > 65535 || end > 65535 {
		return 0, 0, fmt.Errorf("port_range must stay within 1-65535")
	}
	if start > end {
		return 0, 0, fmt.Errorf("port_range start must be less than or equal to end")
	}
	return start, end, nil
}
