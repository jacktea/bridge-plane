package audit

import (
	"time"

	"github.com/jacktea/bridge-plane/internal/store"
)

type Service struct {
	store store.AuditStore
}

func NewService(store store.AuditStore) *Service {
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
