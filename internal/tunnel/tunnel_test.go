package tunnel

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/jacktea/bridge-plane/internal/store"
)

func TestNewBackendSelectsByMode(t *testing.T) {
	if _, ok := newBackend(store.Connection{Mode: store.ConnectionModeDirect}).(*directBackend); !ok {
		t.Fatalf("expected direct backend for direct mode")
	}
	if _, ok := newBackend(store.Connection{Mode: store.ConnectionModeSSH}).(*sshBackend); !ok {
		t.Fatalf("expected ssh backend for ssh mode")
	}
	if _, ok := newBackend(store.Connection{}).(*sshBackend); !ok {
		t.Fatalf("expected default ssh backend when mode is empty")
	}
}

func TestRuntimeManagerDirectModeForwardsTraffic(t *testing.T) {
	targetListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen target: %v", err)
	}
	defer targetListener.Close()

	done := make(chan struct{})
	var once sync.Once
	go func() {
		for {
			conn, err := targetListener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				message, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				_, _ = conn.Write([]byte("echo:" + message))
				once.Do(func() {
					close(done)
				})
			}(conn)
		}
	}()

	targetAddr := targetListener.Addr().(*net.TCPAddr)
	manager := NewRuntimeManager("127.0.0.1", 0, 0)
	connection := store.Connection{
		ID:        "conn-1",
		Name:      "echo-service",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		Target: store.TargetConfig{
			Host:  targetAddr.IP.String(),
			Port:  targetAddr.Port,
			Label: "internal-api",
		},
	}

	localPort, err := manager.Start(connection)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer manager.Stop(connection.ID)

	clientConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", localPort), 2*time.Second)
	if err != nil {
		t.Fatalf("dial local listener: %v", err)
	}
	defer clientConn.Close()

	if _, err := clientConn.Write([]byte("hello\n")); err != nil {
		t.Fatalf("write local listener: %v", err)
	}

	reply, err := bufio.NewReader(clientConn).ReadString('\n')
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}
	if reply != "echo:hello\n" {
		t.Fatalf("unexpected reply %q", reply)
	}

	<-done
}

func TestRuntimeManagerDefaultsBindAddr(t *testing.T) {
	manager := NewRuntimeManager("", 0, 0)
	if manager.bindAddr != store.DefaultAgentBindAddr {
		t.Fatalf("expected default bind addr %q, got %q", store.DefaultAgentBindAddr, manager.bindAddr)
	}
}

func TestRuntimeManagerAutoSelectsPortFromRange(t *testing.T) {
	targetListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen target: %v", err)
	}
	defer targetListener.Close()

	go acceptAndClose(t, targetListener)

	targetAddr := targetListener.Addr().(*net.TCPAddr)
	occupied, rangeStart, rangeEnd := reservePortRange(t)
	defer occupied.Close()

	manager := NewRuntimeManager("127.0.0.1", rangeStart, rangeEnd)
	connection := store.Connection{
		ID:        "conn-range",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		Target: store.TargetConfig{
			Host: targetAddr.IP.String(),
			Port: targetAddr.Port,
		},
	}

	localPort, err := manager.Start(connection)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer manager.Stop(connection.ID)

	if localPort != rangeStart+1 {
		t.Fatalf("expected second port in range after skipping occupied port, got %d", localPort)
	}
	if localPort < rangeStart || localPort > rangeEnd {
		t.Fatalf("expected local port %d to stay within range %d-%d", localPort, rangeStart, rangeEnd)
	}
}

func TestRuntimeManagerPreservesExplicitLocalPort(t *testing.T) {
	targetListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen target: %v", err)
	}
	defer targetListener.Close()

	go acceptAndClose(t, targetListener)

	targetAddr := targetListener.Addr().(*net.TCPAddr)
	explicitPort := reserveFreePort(t)
	manager := NewRuntimeManager("127.0.0.1", explicitPort+10, explicitPort+20)
	connection := store.Connection{
		ID:        "conn-fixed",
		LocalPort: explicitPort,
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		Target: store.TargetConfig{
			Host: targetAddr.IP.String(),
			Port: targetAddr.Port,
		},
	}

	localPort, err := manager.Start(connection)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer manager.Stop(connection.ID)

	if localPort != explicitPort {
		t.Fatalf("expected explicit local port %d, got %d", explicitPort, localPort)
	}
}

func TestRuntimeManagerFailsWhenPortRangeExhausted(t *testing.T) {
	targetListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen target: %v", err)
	}
	defer targetListener.Close()

	go acceptAndClose(t, targetListener)

	targetAddr := targetListener.Addr().(*net.TCPAddr)
	firstListener, rangeStart, rangeEnd := reservePortRange(t)
	secondListener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", rangeEnd))
	if err != nil {
		t.Fatalf("reserve second range port: %v", err)
	}
	defer firstListener.Close()
	defer secondListener.Close()

	manager := NewRuntimeManager("127.0.0.1", rangeStart, rangeEnd)
	connection := store.Connection{
		ID:        "conn-exhausted",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		Target: store.TargetConfig{
			Host: targetAddr.IP.String(),
			Port: targetAddr.Port,
		},
	}

	if _, err := manager.Start(connection); err == nil {
		t.Fatalf("expected port range exhaustion error")
	}
}

func TestRuntimeManagerDirectModeUnreachableTarget(t *testing.T) {
	connection := store.Connection{
		ID:        "conn-2",
		Transport: store.ConnectionTransportTCP,
		Mode:      store.ConnectionModeDirect,
		Target: store.TargetConfig{
			Host: "127.0.0.1",
			Port: 1,
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tunnel := New(connection, "127.0.0.1")
	defer tunnel.Stop()
	_, err := tunnel.Start(ctx)
	if err == nil {
		t.Fatalf("expected error for unreachable direct target")
	}
}

func TestTunnelRejectsUnsupportedTransport(t *testing.T) {
	connection := store.Connection{
		ID:        "conn-3",
		Transport: "udp",
		Mode:      store.ConnectionModeDirect,
		Target: store.TargetConfig{
			Host: "127.0.0.1",
			Port: 53,
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	tunnel := New(connection, "127.0.0.1")
	defer tunnel.Stop()
	_, err := tunnel.Start(ctx)
	if err == nil {
		t.Fatalf("expected unsupported transport error")
	}
}

func acceptAndClose(t *testing.T, listener net.Listener) {
	t.Helper()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		_ = conn.Close()
	}
}

func reservePortRange(t *testing.T) (net.Listener, int, int) {
	t.Helper()
	start := reserveFreePort(t)
	for end := start + 1; end <= 65535; end++ {
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", start))
		if err != nil {
			start = reserveFreePort(t)
			end = start
			continue
		}
		if probe, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", end)); err == nil {
			_ = probe.Close()
			return listener, start, end
		}
		_ = listener.Close()
		start = reserveFreePort(t)
	}
	t.Fatalf("failed to reserve port range")
	return nil, 0, 0
}

func reserveFreePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve free port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("close free port probe: %v", err)
	}
	return port
}
