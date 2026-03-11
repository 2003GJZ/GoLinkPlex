package forwarding

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"GoLinkPlex/internal/domain/tunnel"
)

func TestDirectTCPStreamDialerConnectsToTarget(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer listener.Close()

	done := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			done <- acceptErr
			return
		}
		defer conn.Close()

		buf := make([]byte, len("ping"))
		if _, readErr := io.ReadFull(conn, buf); readErr != nil {
			done <- readErr
			return
		}
		if string(buf) != "ping" {
			done <- assertErr("unexpected payload")
			return
		}
		_, writeErr := conn.Write([]byte("pong"))
		done <- writeErr
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: uint16(port)},
	}

	dialer := NewDirectTCPStreamDialer(time.Second)
	conn, err := dialer.DialP2P(context.Background(), spec)
	if err != nil {
		t.Fatalf("DialP2P() error = %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	reply := make([]byte, len("pong"))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("ReadFull() error = %v", err)
	}
	if string(reply) != "pong" {
		t.Fatalf("reply = %q, want pong", string(reply))
	}

	if err := <-done; err != nil {
		t.Fatalf("server error = %v", err)
	}
}

func TestDirectTCPStreamDialerPropagatesNetworkFailure(t *testing.T) {
	t.Parallel()

	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 1},
	}

	dialer := NewDirectTCPStreamDialer(100 * time.Millisecond)
	_, err := dialer.DialGateway(context.Background(), spec)
	if err == nil || !strings.Contains(err.Error(), "direct gateway dial") {
		t.Fatalf("DialGateway() error = %v, want wrapped gateway dial failure", err)
	}
}

func TestDirectTCPStreamDialerRejectsInvalidSpec(t *testing.T) {
	t.Parallel()

	dialer := NewDirectTCPStreamDialer(time.Second)
	_, err := dialer.DialRelay(context.Background(), tunnel.Spec{})
	if err == nil || !strings.Contains(err.Error(), "validate tunnel spec") {
		t.Fatalf("DialRelay() error = %v, want validation failure", err)
	}
}
