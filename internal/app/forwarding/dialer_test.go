package forwarding

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
	"GoLinkPlex/internal/port"
)

type fakeRouteDialer struct {
	mu      sync.Mutex
	records []session.Route
	conns   map[session.Route]net.Conn
	errs    map[session.Route]error
}

func (d *fakeRouteDialer) DialRoute(_ context.Context, route session.Route, _ tunnel.Spec) (net.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.records = append(d.records, route)
	if err := d.errs[route]; err != nil {
		return nil, err
	}
	return d.conns[route], nil
}

type fakeRecoveryCoordinator struct {
	result session.RecoveryResult
	err    error
	calls  int
	state  session.State
}

func (r *fakeRecoveryCoordinator) Recover(_ context.Context, state session.State) (session.RecoveryResult, error) {
	r.calls++
	r.state = state
	if r.err != nil {
		return session.RecoveryResult{}, r.err
	}
	return r.result, nil
}

type fakeTunnelStateStore struct {
	mu    sync.Mutex
	state session.State
	err   error
	saved []session.State
}

func (s *fakeTunnelStateStore) Load(_ context.Context, _ string) (session.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return session.State{}, s.err
	}
	return s.state, nil
}

func (s *fakeTunnelStateStore) Save(_ context.Context, state session.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = append(s.saved, state)
	s.state = state
	return nil
}

func TestResilientDialerUsesPrimaryRouteWhenHealthy(t *testing.T) {
	t.Parallel()

	primaryConn, peer := net.Pipe()
	defer peer.Close()

	routes := &fakeRouteDialer{
		conns: map[session.Route]net.Conn{
			session.RouteP2P: primaryConn,
		},
		errs: map[session.Route]error{},
	}
	recovery := &fakeRecoveryCoordinator{}
	store := &fakeTunnelStateStore{err: port.ErrTunnelStateNotFound}
	dialer := NewResilientDialer(routes, recovery, store)

	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	conn, err := dialer.Dial(context.Background(), spec)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	if conn != primaryConn {
		t.Fatalf("Dial() conn = %#v, want primary conn", conn)
	}
	if recovery.calls != 0 {
		t.Fatalf("Recover() calls = %d, want 0", recovery.calls)
	}
	if len(routes.records) != 1 || routes.records[0] != session.RouteP2P {
		t.Fatalf("route attempts = %+v, want [p2p]", routes.records)
	}
	if len(store.saved) != 1 || store.saved[0].LastRoute != session.RouteP2P {
		t.Fatalf("saved states = %+v, want p2p state", store.saved)
	}
}

func TestResilientDialerRecoversAndRetriesOnAlternateRoute(t *testing.T) {
	t.Parallel()

	relayConn, peer := net.Pipe()
	defer peer.Close()

	routes := &fakeRouteDialer{
		conns: map[session.Route]net.Conn{
			session.RouteRelay: relayConn,
		},
		errs: map[session.Route]error{
			session.RouteP2P: errors.New("p2p timeout"),
		},
	}
	recovery := &fakeRecoveryCoordinator{
		result: session.RecoveryResult{
			Strategy: "relay-fallback",
			Route:    session.RouteRelay,
		},
	}
	store := &fakeTunnelStateStore{
		state: session.State{
			SessionID: "mysql-dev",
			PeerID:    "peer-db",
			LastRoute: session.RouteP2P,
		},
	}
	dialer := NewResilientDialer(routes, recovery, store)

	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	conn, err := dialer.Dial(context.Background(), spec)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	if conn != relayConn {
		t.Fatalf("Dial() conn = %#v, want relay conn", conn)
	}
	if recovery.calls != 1 {
		t.Fatalf("Recover() calls = %d, want 1", recovery.calls)
	}
	if got := strings.Join([]string{string(routes.records[0]), string(routes.records[1])}, ","); got != "p2p,relay" {
		t.Fatalf("route attempts = %s, want p2p,relay", got)
	}
	if last := store.state.LastRoute; last != session.RouteRelay {
		t.Fatalf("stored route = %s, want relay", last)
	}
}

func TestResilientDialerReturnsAggregatedFailure(t *testing.T) {
	t.Parallel()

	routes := &fakeRouteDialer{
		errs: map[session.Route]error{
			session.RouteP2P:     errors.New("timeout"),
			session.RouteGateway: errors.New("gateway refused"),
		},
	}
	recovery := &fakeRecoveryCoordinator{
		result: session.RecoveryResult{
			Strategy: "gateway-fallback",
			Route:    session.RouteGateway,
		},
	}
	store := &fakeTunnelStateStore{err: port.ErrTunnelStateNotFound}
	dialer := NewResilientDialer(routes, recovery, store)

	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	_, err := dialer.Dial(context.Background(), spec)
	if err == nil {
		t.Fatal("Dial() error = nil, want failure")
	}
	if !strings.Contains(err.Error(), "timeout") || !strings.Contains(err.Error(), "gateway refused") {
		t.Fatalf("Dial() error = %v, want aggregated route failures", err)
	}
}

func TestResilientDialerRejectsMissingDependencies(t *testing.T) {
	t.Parallel()

	dialer := NewResilientDialer(nil, nil, nil)
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	if _, err := dialer.Dial(context.Background(), spec); err != ErrResilientDialerDependencies {
		t.Fatalf("Dial() error = %v, want %v", err, ErrResilientDialerDependencies)
	}
}
