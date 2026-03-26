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
	manager := NewRuntimeManager("127.0.0.1")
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
	manager := NewRuntimeManager("")
	if manager.bindAddr != store.DefaultAgentBindAddr {
		t.Fatalf("expected default bind addr %q, got %q", store.DefaultAgentBindAddr, manager.bindAddr)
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
