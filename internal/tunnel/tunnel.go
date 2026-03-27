package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"syscall"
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
	bindAddr   string
	rangeStart int
	rangeEnd   int
	mu         sync.Mutex
	tunnels    map[string]*Tunnel
	cancel     map[string]context.CancelFunc
	ports      map[int]string
	portByID   map[string]int
}

func NewRuntimeManager(bindAddr string, rangeStart, rangeEnd int) *RuntimeManager {
	return &RuntimeManager{
		bindAddr:   store.NormalizeAgentBindAddr(bindAddr),
		rangeStart: rangeStart,
		rangeEnd:   rangeEnd,
		tunnels:    make(map[string]*Tunnel),
		cancel:     make(map[string]context.CancelFunc),
		ports:      make(map[int]string),
		portByID:   make(map[string]int),
	}
}

func (m *RuntimeManager) Start(conn store.Connection) (int, error) {
	if port, ok, err := m.currentPort(conn.ID); ok || err != nil {
		return port, err
	}

	if conn.LocalPort > 0 || !m.hasPortRange() {
		return m.startTunnel(conn, conn.LocalPort, false)
	}

	for port := m.rangeStart; port <= m.rangeEnd; port++ {
		ok, err := m.tryReservePort(conn.ID, port)
		if err != nil {
			return 0, err
		}
		if !ok {
			continue
		}

		selectedPort, err := m.startTunnel(conn, port, true)
		if err == nil {
			return selectedPort, nil
		}
		if isAddrInUseError(err) {
			continue
		}
		return 0, err
	}

	return 0, fmt.Errorf("no available local port in range %d-%d", m.rangeStart, m.rangeEnd)
}

func (m *RuntimeManager) Stop(connectionID string) error {
	m.mu.Lock()
	tun, ok := m.tunnels[connectionID]
	cancel, hasCancel := m.cancel[connectionID]
	port := m.portByID[connectionID]
	delete(m.tunnels, connectionID)
	delete(m.cancel, connectionID)
	delete(m.portByID, connectionID)
	if port != 0 {
		delete(m.ports, port)
	}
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

func (m *RuntimeManager) hasPortRange() bool {
	return m.rangeStart > 0 && m.rangeEnd >= m.rangeStart
}

func (m *RuntimeManager) currentPort(connectionID string) (int, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.tunnels[connectionID]
	if !ok {
		return 0, false, nil
	}
	if existing.listener == nil {
		return 0, true, errors.New("existing tunnel missing listener")
	}
	if tcpAddr, ok := existing.listener.Addr().(*net.TCPAddr); ok {
		return tcpAddr.Port, true, nil
	}
	return m.portByID[connectionID], true, nil
}

func (m *RuntimeManager) startTunnel(conn store.Connection, requestedPort int, alreadyReserved bool) (int, error) {
	if !alreadyReserved && requestedPort > 0 {
		ok, err := m.tryReservePort(conn.ID, requestedPort)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, fmt.Errorf("local port %d is already in use by another tunnel", requestedPort)
		}
		alreadyReserved = true
	}

	m.mu.Lock()
	if existing, ok := m.tunnels[conn.ID]; ok {
		m.mu.Unlock()
		if existing.listener == nil {
			m.releaseReservation(conn.ID, requestedPort)
			return 0, errors.New("existing tunnel missing listener")
		}
		if tcpAddr, ok := existing.listener.Addr().(*net.TCPAddr); ok {
			if requestedPort > 0 && requestedPort != tcpAddr.Port {
				m.releaseReservation(conn.ID, requestedPort)
			}
			return tcpAddr.Port, nil
		}
		m.releaseReservation(conn.ID, requestedPort)
		return conn.LocalPort, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	conn.LocalPort = requestedPort
	tun := New(conn, m.bindAddr)
	m.tunnels[conn.ID] = tun
	m.cancel[conn.ID] = cancel
	m.mu.Unlock()

	port, err := tun.Start(ctx)
	if err != nil {
		m.cleanupStartFailure(conn.ID, requestedPort)
		cancel()
		return 0, err
	}

	m.mu.Lock()
	m.ports[port] = conn.ID
	m.portByID[conn.ID] = port
	m.mu.Unlock()
	return port, nil
}

func (m *RuntimeManager) tryReservePort(connectionID string, port int) (bool, error) {
	if port <= 0 {
		return false, fmt.Errorf("local port must be positive")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if existingID, ok := m.ports[port]; ok && existingID != connectionID {
		return false, nil
	}
	m.ports[port] = connectionID
	m.portByID[connectionID] = port
	return true, nil
}

func (m *RuntimeManager) cleanupStartFailure(connectionID string, reservedPort int) {
	m.mu.Lock()
	delete(m.tunnels, connectionID)
	delete(m.cancel, connectionID)
	if port, ok := m.portByID[connectionID]; ok {
		delete(m.ports, port)
		delete(m.portByID, connectionID)
	}
	if reservedPort > 0 {
		delete(m.ports, reservedPort)
	}
	m.mu.Unlock()
}

func (m *RuntimeManager) releaseReservation(connectionID string, port int) {
	if port <= 0 {
		return
	}

	m.mu.Lock()
	if existingID, ok := m.ports[port]; ok && existingID == connectionID {
		delete(m.ports, port)
	}
	if reservedPort, ok := m.portByID[connectionID]; ok && reservedPort == port {
		delete(m.portByID, connectionID)
	}
	m.mu.Unlock()
}

func isAddrInUseError(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE)
}
