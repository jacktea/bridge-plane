package store

import (
	"fmt"
	"strings"

	"github.com/jacktea/bridge-plane/pkg/config"
)

func NormalizeStoreBackend(backend string) string {
	normalized := strings.ToLower(strings.TrimSpace(backend))
	if normalized == "" {
		return StoreBackendMemory
	}
	return normalized
}

func OpenServerStore(cfg config.ServerConfig) (Store, error) {
	switch NormalizeStoreBackend(cfg.StoreBackend) {
	case StoreBackendMemory:
		return NewMemoryStore(), nil
	case StoreBackendSQLite:
		return OpenSQLiteStore(cfg.SQLitePath)
	default:
		return nil, fmt.Errorf("unsupported store backend %q", cfg.StoreBackend)
	}
}
