package forwarding

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestTCPListenerFactoryListenAcceptsConnection(t *testing.T) {
	t.Parallel()

	factory := NewTCPListenerFactory()
	listener, err := factory.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer listener.Close()

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	client, err := net.DialTimeout("tcp", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("DialTimeout() error = %v", err)
	}
	defer client.Close()

	select {
	case conn := <-accepted:
		_ = conn.Close()
	case <-time.After(2 * time.Second):
		t.Fatal("Accept() did not receive a connection")
	}
}
