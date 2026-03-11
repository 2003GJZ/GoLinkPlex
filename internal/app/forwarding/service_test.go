package forwarding

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"GoLinkPlex/internal/domain/tunnel"
	"GoLinkPlex/internal/port"
)

type fakeListenerFactory struct {
	listener *fakeListener
	err      error
}

func (f fakeListenerFactory) Listen(_ context.Context, _, _ string) (port.AcceptCloser, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.listener, nil
}

type fakeListener struct {
	addr     fakeAddr
	acceptCh chan net.Conn
	closeCh  chan struct{}
	err      error
}

func newFakeListener(address string) *fakeListener {
	return &fakeListener{
		addr:     fakeAddr(address),
		acceptCh: make(chan net.Conn, 1),
		closeCh:  make(chan struct{}),
	}
}

func (l *fakeListener) Accept() (net.Conn, error) {
	if l.err != nil {
		return nil, l.err
	}
	select {
	case conn := <-l.acceptCh:
		if conn == nil {
			return nil, net.ErrClosed
		}
		return conn, nil
	case <-l.closeCh:
		return nil, net.ErrClosed
	}
}

func (l *fakeListener) Close() error {
	select {
	case <-l.closeCh:
		return nil
	default:
		close(l.closeCh)
		return nil
	}
}

func (l *fakeListener) Addr() net.Addr {
	return l.addr
}

type fakeAddr string

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return string(a) }

type fakeDialer struct {
	conn  net.Conn
	err   error
	calls int
	mu    sync.Mutex
}

func (d *fakeDialer) Dial(_ context.Context, _ tunnel.Spec) (net.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls++
	if d.err != nil {
		return nil, d.err
	}
	return d.conn, nil
}

type fakeBridge struct {
	called chan [2]net.Conn
}

func (b fakeBridge) Bridge(_ context.Context, left net.Conn, right net.Conn) error {
	b.called <- [2]net.Conn{left, right}
	return nil
}

func TestServiceStartBridgesAcceptedConnection(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:13306")
	remoteSide, remotePeer := net.Pipe()
	defer remotePeer.Close()

	dialer := &fakeDialer{conn: remoteSide}
	bridge := fakeBridge{called: make(chan [2]net.Conn, 1)}
	service := NewService(fakeListenerFactory{listener: listener}, dialer, bridge)

	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer runtime.Close()

	localSide, acceptedPeer := net.Pipe()
	defer acceptedPeer.Close()
	listener.acceptCh <- localSide

	select {
	case bridged := <-bridge.called:
		if bridged[0] != localSide || bridged[1] != remoteSide {
			t.Fatalf("Bridge() conns = %+v, want local/remote", bridged)
		}
		if runtime.Addr() != "127.0.0.1:13306" {
			t.Fatalf("Addr() = %s, want 127.0.0.1:13306", runtime.Addr())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Bridge() was not called")
	}
}

func TestServiceStartRejectsInvalidSpec(t *testing.T) {
	t.Parallel()

	service := NewService(fakeListenerFactory{listener: newFakeListener("127.0.0.1:13306")}, &fakeDialer{}, fakeBridge{called: make(chan [2]net.Conn, 1)})
	_, err := service.Start(context.Background(), tunnel.Spec{})
	if err == nil {
		t.Fatal("Start() error = nil, want validation failure")
	}
}

func TestRuntimeWaitReturnsNilAfterClose(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:13306")
	service := NewService(fakeListenerFactory{listener: listener}, &fakeDialer{err: errors.New("unused")}, fakeBridge{called: make(chan [2]net.Conn, 1)})
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := runtime.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := runtime.Wait(); err != nil {
		t.Fatalf("Wait() error = %v, want nil", err)
	}
}

func TestServiceStartRejectsMissingDependencies(t *testing.T) {
	t.Parallel()

	service := NewService(nil, nil, nil)
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	if _, err := service.Start(context.Background(), spec); err != ErrForwardingDependencies {
		t.Fatalf("Start() error = %v, want %v", err, ErrForwardingDependencies)
	}
}

func TestServiceStartPropagatesListenError(t *testing.T) {
	t.Parallel()

	service := NewService(fakeListenerFactory{err: errors.New("listen failed")}, &fakeDialer{}, fakeBridge{called: make(chan [2]net.Conn, 1)})
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	if _, err := service.Start(context.Background(), spec); err == nil {
		t.Fatal("Start() error = nil, want listen failure")
	}
}

func TestRuntimeWaitReturnsAcceptError(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:13306")
	listener.err = io.ErrUnexpectedEOF
	service := NewService(fakeListenerFactory{listener: listener}, &fakeDialer{}, fakeBridge{called: make(chan [2]net.Conn, 1)})
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := runtime.Wait(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Wait() error = %v, want %v", err, io.ErrUnexpectedEOF)
	}
}

func TestServiceClosesAcceptedConnWhenDialFails(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:13306")
	dialer := &fakeDialer{err: errors.New("dial failed")}
	service := NewService(fakeListenerFactory{listener: listener}, dialer, fakeBridge{called: make(chan [2]net.Conn, 1)})
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer runtime.Close()

	localSide, peer := net.Pipe()
	defer peer.Close()
	listener.acceptCh <- localSide

	deadline := time.Now().Add(2 * time.Second)
	_ = peer.SetReadDeadline(deadline)
	buf := make([]byte, 1)
	if _, err := peer.Read(buf); err == nil {
		t.Fatal("Read() error = nil, want closed connection after dial failure")
	}
}
