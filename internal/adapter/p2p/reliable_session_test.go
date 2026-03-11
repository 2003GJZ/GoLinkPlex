package p2p

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	domainp2p "GoLinkPlex/internal/domain/p2p"
	"GoLinkPlex/internal/domain/transport"
)

func TestDialSessionAndAcceptRuntimeExchangeTCPPayload(t *testing.T) {
	t.Parallel()

	targetListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer targetListener.Close()

	targetDone := make(chan error, 1)
	go func() {
		conn, acceptErr := targetListener.Accept()
		if acceptErr != nil {
			targetDone <- acceptErr
			return
		}
		defer conn.Close()

		buf := make([]byte, 4)
		if _, err := io.ReadFull(conn, buf); err != nil {
			targetDone <- err
			return
		}
		if string(buf) != "ping" {
			targetDone <- assertErr("unexpected target payload")
			return
		}
		_, err = conn.Write([]byte("pong"))
		targetDone <- err
	}()

	serverConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(server) error = %v", err)
	}
	defer serverConn.Close()

	runtime := NewAcceptRuntime(serverConn, pipeBridge{}, 2*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runtime.Serve(ctx)
	}()

	clientConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(client) error = %v", err)
	}
	defer clientConn.Close()

	session, err := DialSession(context.Background(), clientConn, serverConn.LocalAddr().(*net.UDPAddr), domainp2p.OpenPayload{
		Network: "tcp",
		Host:    "127.0.0.1",
		Port:    uint16(targetListener.Addr().(*net.TCPAddr).Port),
	})
	if err != nil {
		t.Fatalf("DialSession() error = %v", err)
	}
	defer session.Close()

	if _, err := session.Write([]byte("ping")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(session, reply); err != nil {
		t.Fatalf("ReadFull() error = %v", err)
	}
	if string(reply) != "pong" {
		t.Fatalf("reply = %q, want pong", string(reply))
	}

	if err := <-targetDone; err != nil {
		t.Fatalf("target server error = %v", err)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
}

func TestAcceptRuntimeEchoesPunchPayload(t *testing.T) {
	t.Parallel()

	serverConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(server) error = %v", err)
	}
	defer serverConn.Close()

	runtime := NewAcceptRuntime(serverConn, pipeBridge{}, 0)
	if runtime.dialTimeout != 5*time.Second {
		t.Fatalf("dialTimeout = %s, want 5s default", runtime.dialTimeout)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runtime.Serve(ctx)
	}()

	clientConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(client) error = %v", err)
	}
	defer clientConn.Close()

	if _, err := clientConn.WriteTo([]byte("golinkplex-punch"), serverConn.LocalAddr()); err != nil {
		t.Fatalf("WriteTo() error = %v", err)
	}
	buf := make([]byte, 64)
	_ = clientConn.SetReadDeadline(time.Now().Add(time.Second))
	n, _, err := clientConn.ReadFrom(buf)
	if err != nil {
		t.Fatalf("ReadFrom() error = %v", err)
	}
	if string(buf[:n]) != "golinkplex-punch" {
		t.Fatalf("echo payload = %q, want golinkplex-punch", string(buf[:n]))
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
}

func TestDialSessionReturnsRemoteOpenFailure(t *testing.T) {
	t.Parallel()

	serverConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(server) error = %v", err)
	}
	defer serverConn.Close()

	go func() {
		buf := make([]byte, 2048)
		n, addr, err := serverConn.ReadFrom(buf)
		if err != nil {
			return
		}
		header, payload, err := domainp2p.ParseDatagram(buf[:n])
		if err != nil {
			return
		}
		frame, err := domainp2p.ParseControlFrame(payload)
		if err != nil || frame.Opcode != domainp2p.OpcodeOpen {
			return
		}
		reply, _ := domainp2p.MarshalControlFrame(domainp2p.ControlFrame{
			Opcode: domainp2p.OpcodeOpenAck,
			Body:   domainp2p.OpenAckPayload{OK: false, Error: "dial target failed"},
		})
		packet, _ := domainp2p.MarshalDatagram(transportHeader(1, header.Sequence), reply)
		_, _ = serverConn.WriteTo(packet, addr)
	}()

	clientConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(client) error = %v", err)
	}
	defer clientConn.Close()

	_, err = DialSession(context.Background(), clientConn, serverConn.LocalAddr().(*net.UDPAddr), domainp2p.OpenPayload{
		Network: "tcp",
		Host:    "127.0.0.1",
		Port:    3306,
	})
	if err == nil || err.Error() != "dial target failed" {
		t.Fatalf("DialSession() error = %v, want remote open failure", err)
	}
}

func TestReliableUDPConnDeadlinesAndAddresses(t *testing.T) {
	t.Parallel()

	clientConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(client) error = %v", err)
	}
	defer clientConn.Close()

	remote, err := net.ResolveUDPAddr("udp", "127.0.0.1:43109")
	if err != nil {
		t.Fatalf("ResolveUDPAddr() error = %v", err)
	}

	session := NewReliableUDPConn(clientConn, remote, false, nil, 2, 2)
	defer session.Close()

	if session.LocalAddr().String() != clientConn.LocalAddr().String() {
		t.Fatalf("LocalAddr() = %s, want %s", session.LocalAddr(), clientConn.LocalAddr())
	}
	if session.RemoteAddr().String() != remote.String() {
		t.Fatalf("RemoteAddr() = %s, want %s", session.RemoteAddr(), remote)
	}
	if err := session.SetDeadline(time.Now().Add(-time.Millisecond)); err != nil {
		t.Fatalf("SetDeadline() error = %v", err)
	}
	if _, err := session.Read(make([]byte, 1)); err == nil {
		t.Fatal("Read() error = nil, want deadline exceeded")
	} else {
		var netErr net.Error
		if !errors.As(err, &netErr) || !netErr.Timeout() {
			t.Fatalf("Read() error = %v, want timeout", err)
		}
	}
	if err := session.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("SetReadDeadline() error = %v", err)
	}
	if err := session.SetWriteDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
		t.Fatalf("SetWriteDeadline() error = %v", err)
	}
	if _, err := session.Write([]byte("ping")); err == nil {
		t.Fatal("Write() error = nil, want deadline exceeded")
	}
}

type assertErr string

func (e assertErr) Error() string { return string(e) }

type pipeBridge struct{}

func (pipeBridge) Bridge(ctx context.Context, left net.Conn, right net.Conn) error {
	errCh := make(chan error, 2)

	go func() {
		_, err := io.Copy(left, right)
		_ = left.Close()
		errCh <- err
	}()
	go func() {
		_, err := io.Copy(right, left)
		_ = right.Close()
		errCh <- err
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-errCh:
		}
	}
	return nil
}

func transportHeader(sequence uint32, ack uint32) transport.LPLayerHeader {
	return transport.LPLayerHeader{
		Version:  1,
		StreamID: domainp2p.StreamIDControl,
		Sequence: sequence,
		Ack:      ack,
		Window:   1,
	}
}
