package ssh

import (
	"fmt"
	"os"
	"time"

	xssh "golang.org/x/crypto/ssh"

	"github.com/jacktea/bridge-plane/internal/store"
)

func DialJump(conn store.Connection) (*xssh.Client, error) {
	config, err := ClientConfig(conn)
	if err != nil {
		return nil, err
	}
	addr := fmt.Sprintf("%s:%d", conn.Jump.Host, conn.Jump.Port)
	return xssh.Dial("tcp", addr, config)
}

func ClientConfig(conn store.Connection) (*xssh.ClientConfig, error) {
	var authMethod xssh.AuthMethod
	switch conn.Jump.AuthType {
	case "password":
		authMethod = xssh.Password(conn.Jump.Password)
	case "key":
		keyData, err := resolvePrivateKey(conn)
		if err != nil {
			return nil, err
		}
		signer, err := parseSigner(keyData, conn.Jump.Passphrase)
		if err != nil {
			return nil, fmt.Errorf("parse private key: %w", err)
		}
		authMethod = xssh.PublicKeys(signer)
	default:
		return nil, fmt.Errorf("unsupported auth type %q", conn.Jump.AuthType)
	}

	// ProxyJump and Zero Trust adapters can be inserted here in the future.
	return &xssh.ClientConfig{
		User:            conn.Jump.User,
		Auth:            []xssh.AuthMethod{authMethod},
		HostKeyCallback: xssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}, nil
}

func resolvePrivateKey(conn store.Connection) ([]byte, error) {
	if conn.Jump.PrivateKey != "" {
		return []byte(conn.Jump.PrivateKey), nil
	}
	keyData, err := os.ReadFile(conn.Jump.KeyPath)
	if err != nil {
		return nil, fmt.Errorf("read key path: %w", err)
	}
	return keyData, nil
}

func parseSigner(keyData []byte, passphrase string) (xssh.Signer, error) {
	if passphrase != "" {
		return xssh.ParsePrivateKeyWithPassphrase(keyData, []byte(passphrase))
	}
	return xssh.ParsePrivateKey(keyData)
}
