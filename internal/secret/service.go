package secret

import (
	"errors"
	"fmt"
	"strings"

	xssh "golang.org/x/crypto/ssh"

	"github.com/jacktea/bridge-plane/internal/audit"
	"github.com/jacktea/bridge-plane/internal/store"
)

type Service struct {
	store store.SecretConnectionStore
	audit *audit.Service
}

func NewService(store store.SecretConnectionStore, audit *audit.Service) *Service {
	return &Service{store: store, audit: audit}
}

func (s *Service) Create(userID string, secret store.Secret) (store.Secret, error) {
	secret.Type = normalizeSecretType(secret.Type)
	if strings.TrimSpace(secret.Name) == "" {
		return store.Secret{}, errors.New("secret name is required")
	}
	if err := validateSecret(secret); err != nil {
		return store.Secret{}, err
	}
	secret.ID = store.NewID("sec")
	if err := s.store.CreateSecret(secret); err != nil {
		return store.Secret{}, err
	}
	s.audit.Record(userID, "secret:create", secret.ID)
	return secret.Redacted(), nil
}

func (s *Service) List() []store.Secret {
	items := s.store.ListSecrets()
	redacted := make([]store.Secret, 0, len(items))
	for _, item := range items {
		redacted = append(redacted, item.Redacted())
	}
	return redacted
}

func (s *Service) Get(secretID string) (store.Secret, bool) {
	return s.store.GetSecret(secretID)
}

func (s *Service) Delete(userID, secretID string) error {
	if _, ok := s.store.GetSecret(secretID); !ok {
		return errors.New("secret not found")
	}
	for _, conn := range s.store.ListConnections() {
		if conn.Jump.SecretID == secretID {
			return fmt.Errorf("secret is in use by connection %s", conn.Name)
		}
	}
	if err := s.store.DeleteSecret(secretID); err != nil {
		return err
	}
	s.audit.Record(userID, "secret:delete", secretID)
	return nil
}

func normalizeSecretType(secretType string) string {
	normalized := strings.ToLower(strings.TrimSpace(secretType))
	if normalized == "" {
		return store.SecretTypeSSHPrivateKey
	}
	return normalized
}

func validateSecret(secret store.Secret) error {
	switch secret.Type {
	case store.SecretTypeSSHPrivateKey:
	default:
		return fmt.Errorf("unsupported secret type %q", secret.Type)
	}

	if strings.TrimSpace(secret.PrivateKey) == "" {
		return errors.New("private key is required")
	}

	var err error
	if secret.Passphrase != "" {
		_, err = xssh.ParsePrivateKeyWithPassphrase([]byte(secret.PrivateKey), []byte(secret.Passphrase))
	} else {
		_, err = xssh.ParsePrivateKey([]byte(secret.PrivateKey))
	}
	if err != nil {
		return fmt.Errorf("invalid private key: %w", err)
	}
	return nil
}
