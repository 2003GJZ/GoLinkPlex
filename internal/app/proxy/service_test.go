package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	adapterforwarding "GoLinkPlex/internal/adapter/forwarding"
	domainproxy "GoLinkPlex/internal/domain/proxy"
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
}

func newFakeListener(address string) *fakeListener {
	return &fakeListener{
		addr:     fakeAddr(address),
		acceptCh: make(chan net.Conn, 1),
		closeCh:  make(chan struct{}),
	}
}

func (l *fakeListener) Accept() (net.Conn, error) {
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

func (l *fakeListener) Addr() net.Addr { return l.addr }

type fakeAddr string

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return string(a) }

type fakeDialer struct {
	conn net.Conn
	spec tunnel.Spec
	err  error
}

func (d *fakeDialer) Dial(_ context.Context, spec tunnel.Spec) (net.Conn, error) {
	d.spec = spec
	if d.err != nil {
		return nil, d.err
	}
	return d.conn, nil
}

func TestServiceHandlesNoAuthConnectAndBridges(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:1080")
	remote, remotePeer := net.Pipe()
	defer remotePeer.Close()

	dialer := &fakeDialer{conn: remote}
	service := NewService(
		fakeListenerFactory{listener: listener},
		dialer,
		adapterforwarding.NewBiDirectionalBridge(),
	)

	spec := domainproxy.Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}
	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer runtime.Close()

	client, server := net.Pipe()
	listener.acceptCh <- server

	if _, err := client.Write([]byte{domainproxy.Version5, 1, domainproxy.MethodNoAuth}); err != nil {
		t.Fatalf("Write(greeting) error = %v", err)
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(client, reply); err != nil {
		t.Fatalf("ReadFull(method reply) error = %v", err)
	}
	if reply[0] != domainproxy.Version5 || reply[1] != domainproxy.MethodNoAuth {
		t.Fatalf("method reply = %v, want [5 0]", reply)
	}

	request := []byte{
		domainproxy.Version5, domainproxy.CommandConnect, 0x00, domainproxy.AddressDomain,
		0x0b,
		'd', 'b', '.', 'i', 'n', 't', 'e', 'r', 'n', 'a', 'l',
		0x0c, 0xea,
	}
	if _, err := client.Write(request); err != nil {
		t.Fatalf("Write(connect request) error = %v", err)
	}

	connectReply := make([]byte, 10)
	if _, err := io.ReadFull(client, connectReply); err != nil {
		t.Fatalf("ReadFull(connect reply) error = %v", err)
	}
	if connectReply[1] != domainproxy.ReplySucceeded {
		t.Fatalf("connect reply code = %d, want %d", connectReply[1], domainproxy.ReplySucceeded)
	}
	if dialer.spec.PeerID != "peer-db" || dialer.spec.Target.Host != "db.internal" || dialer.spec.Target.Port != 3306 {
		t.Fatalf("dial spec = %+v", dialer.spec)
	}

	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatalf("Write(payload) error = %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(remotePeer, buf); err != nil {
		t.Fatalf("ReadFull(remote) error = %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("remote payload = %q, want ping", string(buf))
	}

	_ = remotePeer.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := remotePeer.Write([]byte("pong")); err != nil {
		t.Fatalf("Write(remote) error = %v", err)
	}
	if _, err := io.ReadFull(client, buf); err != nil {
		t.Fatalf("ReadFull(client) error = %v", err)
	}
	if string(buf) != "pong" {
		t.Fatalf("client payload = %q, want pong", string(buf))
	}
}

func TestServiceRejectsUnsupportedMethod(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:1080")
	service := NewService(
		fakeListenerFactory{listener: listener},
		&fakeDialer{},
		adapterforwarding.NewBiDirectionalBridge(),
	)

	spec := domainproxy.Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}
	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer runtime.Close()

	client, server := net.Pipe()
	listener.acceptCh <- server

	if _, err := client.Write([]byte{domainproxy.Version5, 1, domainproxy.MethodUserPass}); err != nil {
		t.Fatalf("Write(greeting) error = %v", err)
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(client, reply); err != nil {
		t.Fatalf("ReadFull(method reply) error = %v", err)
	}
	if reply[1] != domainproxy.MethodNoAcceptable {
		t.Fatalf("method reply = %v, want no acceptable", reply)
	}
}

func TestServiceRejectsUnsupportedCommand(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:1080")
	service := NewService(
		fakeListenerFactory{listener: listener},
		&fakeDialer{},
		adapterforwarding.NewBiDirectionalBridge(),
	)

	spec := domainproxy.Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}
	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer runtime.Close()

	client, server := net.Pipe()
	listener.acceptCh <- server

	_, _ = client.Write([]byte{domainproxy.Version5, 1, domainproxy.MethodNoAuth})
	reply := make([]byte, 2)
	if _, err := io.ReadFull(client, reply); err != nil {
		t.Fatalf("ReadFull(method reply) error = %v", err)
	}

	if _, err := client.Write([]byte{domainproxy.Version5, domainproxy.CommandUDPAssociate, 0x00, domainproxy.AddressIPv4}); err != nil {
		t.Fatalf("Write(command) error = %v", err)
	}
	connectReply := make([]byte, 10)
	if _, err := io.ReadFull(client, connectReply); err != nil {
		t.Fatalf("ReadFull(connect reply) error = %v", err)
	}
	if connectReply[1] != domainproxy.ReplyCommandNotSupported {
		t.Fatalf("reply code = %d, want %d", connectReply[1], domainproxy.ReplyCommandNotSupported)
	}
}

func TestServiceStartRejectsMissingDependencies(t *testing.T) {
	t.Parallel()

	service := NewService(nil, nil, nil)
	spec := domainproxy.Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}

	if _, err := service.Start(context.Background(), spec); err != ErrProxyDependencies {
		t.Fatalf("Start() error = %v, want %v", err, ErrProxyDependencies)
	}
}

func TestServiceStartRejectsInvalidSpec(t *testing.T) {
	t.Parallel()

	service := NewService(
		fakeListenerFactory{listener: newFakeListener("127.0.0.1:1080")},
		&fakeDialer{},
		adapterforwarding.NewBiDirectionalBridge(),
	)
	if _, err := service.Start(context.Background(), domainproxy.Socks5Spec{}); err == nil {
		t.Fatal("Start() error = nil, want validation failure")
	}
}

func TestRuntimeWaitReturnsNilAfterClose(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:1080")
	service := NewService(
		fakeListenerFactory{listener: listener},
		&fakeDialer{},
		adapterforwarding.NewBiDirectionalBridge(),
	)
	spec := domainproxy.Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}

	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if runtime.Addr() != "127.0.0.1:1080" {
		t.Fatalf("Addr() = %s, want 127.0.0.1:1080", runtime.Addr())
	}
	if err := runtime.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := runtime.Wait(); err != nil {
		t.Fatalf("Wait() error = %v, want nil", err)
	}
}

func TestServiceReturnsGeneralFailureWhenDialFails(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:1080")
	service := NewService(
		fakeListenerFactory{listener: listener},
		&fakeDialer{err: errors.New("dial failed")},
		adapterforwarding.NewBiDirectionalBridge(),
	)

	spec := domainproxy.Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}
	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer runtime.Close()

	client, server := net.Pipe()
	listener.acceptCh <- server

	_, _ = client.Write([]byte{domainproxy.Version5, 1, domainproxy.MethodNoAuth})
	methodReply := make([]byte, 2)
	if _, err := io.ReadFull(client, methodReply); err != nil {
		t.Fatalf("ReadFull(method reply) error = %v", err)
	}

	request := []byte{
		domainproxy.Version5, domainproxy.CommandConnect, 0x00, domainproxy.AddressIPv4,
		127, 0, 0, 1,
		0x00, 0x50,
	}
	if _, err := client.Write(request); err != nil {
		t.Fatalf("Write(connect request) error = %v", err)
	}
	reply := make([]byte, 10)
	if _, err := io.ReadFull(client, reply); err != nil {
		t.Fatalf("ReadFull(connect reply) error = %v", err)
	}
	if reply[1] != domainproxy.ReplyGeneralFailure {
		t.Fatalf("reply code = %d, want %d", reply[1], domainproxy.ReplyGeneralFailure)
	}
}

func TestServiceReturnsAddressNotSupported(t *testing.T) {
	t.Parallel()

	listener := newFakeListener("127.0.0.1:1080")
	service := NewService(
		fakeListenerFactory{listener: listener},
		&fakeDialer{},
		adapterforwarding.NewBiDirectionalBridge(),
	)

	spec := domainproxy.Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}
	runtime, err := service.Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer runtime.Close()

	client, server := net.Pipe()
	listener.acceptCh <- server

	_, _ = client.Write([]byte{domainproxy.Version5, 1, domainproxy.MethodNoAuth})
	methodReply := make([]byte, 2)
	if _, err := io.ReadFull(client, methodReply); err != nil {
		t.Fatalf("ReadFull(method reply) error = %v", err)
	}

	if _, err := client.Write([]byte{domainproxy.Version5, domainproxy.CommandConnect, 0x00, 0x09}); err != nil {
		t.Fatalf("Write(connect request) error = %v", err)
	}
	reply := make([]byte, 10)
	if _, err := io.ReadFull(client, reply); err != nil {
		t.Fatalf("ReadFull(connect reply) error = %v", err)
	}
	if reply[1] != domainproxy.ReplyAddressNotSupported {
		t.Fatalf("reply code = %d, want %d", reply[1], domainproxy.ReplyAddressNotSupported)
	}
}
