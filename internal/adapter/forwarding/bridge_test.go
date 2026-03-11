package forwarding

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

func TestBiDirectionalBridgeCopiesTrafficBothWays(t *testing.T) {
	t.Parallel()

	leftApp, leftProxy := net.Pipe()
	rightProxy, rightApp := net.Pipe()
	defer leftApp.Close()
	defer rightApp.Close()

	bridge := NewBiDirectionalBridge()
	done := make(chan error, 1)
	go func() {
		done <- bridge.Bridge(context.Background(), leftProxy, rightProxy)
	}()

	writeAndRead := func(writer net.Conn, reader net.Conn, payload string) {
		t.Helper()
		if _, err := writer.Write([]byte(payload)); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		buf := make([]byte, len(payload))
		if _, err := io.ReadFull(reader, buf); err != nil {
			t.Fatalf("ReadFull() error = %v", err)
		}
		if string(buf) != payload {
			t.Fatalf("payload = %q, want %q", string(buf), payload)
		}
	}

	writeAndRead(leftApp, rightApp, "hello-mysql")
	writeAndRead(rightApp, leftApp, "hello-client")

	_ = leftApp.Close()
	_ = rightApp.Close()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Bridge() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Bridge() did not complete")
	}
}

func TestBiDirectionalBridgeHonorsContextCancellation(t *testing.T) {
	t.Parallel()

	leftApp, leftProxy := net.Pipe()
	rightProxy, rightApp := net.Pipe()
	defer leftApp.Close()
	defer rightApp.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	bridge := NewBiDirectionalBridge()
	if err := bridge.Bridge(ctx, leftProxy, rightProxy); err != context.Canceled {
		t.Fatalf("Bridge() error = %v, want %v", err, context.Canceled)
	}
}
