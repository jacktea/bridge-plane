package ssh

import (
	"fmt"
	"os"
	"time"

	xssh "golang.org/x/crypto/ssh"

	"github.com/jacktea/db-gateway/internal/store"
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
		keyData, err := os.ReadFile(conn.Jump.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("read key path: %w", err)
		}
		signer, err := xssh.ParsePrivateKey(keyData)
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
