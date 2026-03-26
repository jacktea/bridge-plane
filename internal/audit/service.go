package audit

import (
	"time"

	"github.com/jacktea/db-gateway/internal/store"
)

type Service struct {
	store *store.MemoryStore
}

func NewService(store *store.MemoryStore) *Service {
	return &Service{store: store}
}

func (s *Service) Record(userID, action, target string) {
	s.store.AppendAudit(store.AuditLog{
		UserID: userID,
		Action: action,
		Target: target,
		Time:   time.Now().UTC(),
	})
}

func (s *Service) List() []store.AuditLog {
	return s.store.ListAudit()
}
