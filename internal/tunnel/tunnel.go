package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	xssh "golang.org/x/crypto/ssh"

	"github.com/jacktea/bridge-plane/internal/proxy"
	sshservice "github.com/jacktea/bridge-plane/internal/ssh"
	"github.com/jacktea/bridge-plane/internal/store"
	"github.com/jacktea/bridge-plane/pkg/retry"
)

type Tunnel struct {
	conn     store.Connection
	bindAddr string
	listener net.Listener
	backend  backendDialer
}

func New(conn store.Connection, bindAddr string) *Tunnel {
	return &Tunnel{
		conn:     conn,
		bindAddr: store.NormalizeAgentBindAddr(bindAddr),
		backend:  newBackend(conn),
	}
}

func (t *Tunnel) Start(ctx context.Context) (int, error) {
	if store.NormalizeConnectionTransport(t.conn.Transport) != store.ConnectionTransportTCP {
		return 0, fmt.Errorf("unsupported transport %q", t.conn.Transport)
	}

	listenAddr := fmt.Sprintf("%s:%d", t.bindAddr, t.conn.LocalPort)
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return 0, err
	}
	t.listener = listener

	preflightCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := t.backend.Preflight(preflightCtx); err != nil {
		_ = listener.Close()
		return 0, err
	}

	go t.acceptLoop(ctx)

	if tcpAddr, ok := listener.Addr().(*net.TCPAddr); ok {
		return tcpAddr.Port, nil
	}
	return t.conn.LocalPort, nil
}

func (t *Tunnel) Stop() error {
	if t.listener != nil {
		_ = t.listener.Close()
	}
	if t.backend != nil {
		return t.backend.Close()
	}
	return nil
}

func (t *Tunnel) acceptLoop(ctx context.Context) {
	for {
		clientConn, err := t.listener.Accept()
		if err != nil {
			return
		}
		go func(conn net.Conn) {
			defer func() {
				if ctx.Err() != nil {
					_ = conn.Close()
				}
			}()
			targetConn, err := t.backend.Dial(ctx)
			if err != nil {
				_ = conn.Close()
				return
			}
			proxy.BidirectionalCopy(conn, targetConn)
		}(clientConn)
	}
}

type backendDialer interface {
	Preflight(ctx context.Context) error
	Dial(ctx context.Context) (net.Conn, error)
	Close() error
}

func newBackend(conn store.Connection) backendDialer {
	switch store.NormalizeConnectionMode(conn.Mode) {
	case store.ConnectionModeDirect:
		return &directBackend{conn: conn}
	case store.ConnectionModeSSH:
		return &sshBackend{conn: conn}
	default:
		return &unsupportedBackend{mode: conn.Mode}
	}
}

type unsupportedBackend struct {
	mode string
}

func (b *unsupportedBackend) Preflight(ctx context.Context) error {
	return fmt.Errorf("unsupported connection mode %q", b.mode)
}

func (b *unsupportedBackend) Dial(ctx context.Context) (net.Conn, error) {
	return nil, fmt.Errorf("unsupported connection mode %q", b.mode)
}

func (b *unsupportedBackend) Close() error {
	return nil
}

type directBackend struct {
	conn   store.Connection
	dialer net.Dialer
}

func (b *directBackend) Preflight(ctx context.Context) error {
	targetConn, err := b.Dial(ctx)
	if err != nil {
		return err
	}
	return targetConn.Close()
}

func (b *directBackend) Dial(ctx context.Context) (net.Conn, error) {
	var targetConn net.Conn
	target := fmt.Sprintf("%s:%d", b.conn.Target.Host, b.conn.Target.Port)
	if b.dialer.Timeout == 0 {
		b.dialer.Timeout = 10 * time.Second
	}
	err := retry.Do(ctx, 3, time.Second, func() error {
		conn, err := b.dialer.DialContext(ctx, "tcp", target)
		if err != nil {
			return err
		}
		targetConn = conn
		return nil
	})
	if err != nil {
		return nil, err
	}
	return targetConn, nil
}

func (b *directBackend) Close() error {
	return nil
}

type sshBackend struct {
	conn      store.Connection
	sshClient *xssh.Client
	mu        sync.Mutex
}

func (b *sshBackend) Preflight(ctx context.Context) error {
	targetConn, err := b.Dial(ctx)
	if err != nil {
		return err
	}
	return targetConn.Close()
}

func (b *sshBackend) Dial(ctx context.Context) (net.Conn, error) {
	var targetConn net.Conn
	if err := retry.Do(ctx, 3, time.Second, func() error {
		client, err := b.ensureSSH()
		if err != nil {
			return err
		}
		target := fmt.Sprintf("%s:%d", b.conn.Target.Host, b.conn.Target.Port)
		targetConn, err = client.Dial("tcp", target)
		if err != nil {
			b.resetSSH()
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return targetConn, nil
}

func (b *sshBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.sshClient != nil {
		return b.sshClient.Close()
	}
	return nil
}

func (b *sshBackend) ensureSSH() (*xssh.Client, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.sshClient != nil {
		session, err := b.sshClient.NewSession()
		if err == nil {
			_ = session.Close()
			return b.sshClient, nil
		}
		_ = b.sshClient.Close()
		b.sshClient = nil
	}

	client, err := sshservice.DialJump(b.conn)
	if err != nil {
		return nil, err
	}
	b.sshClient = client
	return client, nil
}

func (b *sshBackend) resetSSH() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.sshClient != nil {
		_ = b.sshClient.Close()
		b.sshClient = nil
	}
}

type RuntimeManager struct {
	bindAddr string
	mu       sync.Mutex
	tunnels  map[string]*Tunnel
	cancel   map[string]context.CancelFunc
}

func NewRuntimeManager(bindAddr string) *RuntimeManager {
	return &RuntimeManager{
		bindAddr: store.NormalizeAgentBindAddr(bindAddr),
		tunnels:  make(map[string]*Tunnel),
		cancel:   make(map[string]context.CancelFunc),
	}
}

func (m *RuntimeManager) Start(conn store.Connection) (int, error) {
	m.mu.Lock()
	if existing, ok := m.tunnels[conn.ID]; ok {
		m.mu.Unlock()
		if existing.listener == nil {
			return 0, errors.New("existing tunnel missing listener")
		}
		if tcpAddr, ok := existing.listener.Addr().(*net.TCPAddr); ok {
			return tcpAddr.Port, nil
		}
		return conn.LocalPort, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	tun := New(conn, m.bindAddr)
	m.tunnels[conn.ID] = tun
	m.cancel[conn.ID] = cancel
	m.mu.Unlock()

	port, err := tun.Start(ctx)
	if err != nil {
		m.mu.Lock()
		delete(m.tunnels, conn.ID)
		delete(m.cancel, conn.ID)
		m.mu.Unlock()
		cancel()
		return 0, err
	}
	return port, nil
}

func (m *RuntimeManager) Stop(connectionID string) error {
	m.mu.Lock()
	tun, ok := m.tunnels[connectionID]
	cancel, hasCancel := m.cancel[connectionID]
	delete(m.tunnels, connectionID)
	delete(m.cancel, connectionID)
	m.mu.Unlock()

	if hasCancel {
		cancel()
	}
	if !ok {
		return nil
	}
	return tun.Stop()
}

func (m *RuntimeManager) StopAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.tunnels))
	for id := range m.tunnels {
		ids = append(ids, id)
	}
	m.mu.Unlock()

	for _, id := range ids {
		_ = m.Stop(id)
	}
}
