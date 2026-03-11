package forwarding

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
)

type staticStreamDialer struct {
	conn net.Conn
	err  error
}

func (d staticStreamDialer) DialP2P(_ context.Context, _ tunnel.Spec) (net.Conn, error) {
	if d.err != nil {
		return nil, d.err
	}
	return d.conn, nil
}

func (d staticStreamDialer) DialGateway(_ context.Context, _ tunnel.Spec) (net.Conn, error) {
	if d.err != nil {
		return nil, d.err
	}
	return d.conn, nil
}

func (d staticStreamDialer) DialRelay(_ context.Context, _ tunnel.Spec) (net.Conn, error) {
	if d.err != nil {
		return nil, d.err
	}
	return d.conn, nil
}

func TestCoreRouteDialerDispatchesToConfiguredDialer(t *testing.T) {
	t.Parallel()

	conn, peer := net.Pipe()
	defer peer.Close()

	dialer := NewCoreRouteDialer(staticStreamDialer{conn: conn}, nil, nil)
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	got, err := dialer.DialRoute(context.Background(), session.RouteP2P, spec)
	if err != nil {
		t.Fatalf("DialRoute() error = %v", err)
	}
	if got != conn {
		t.Fatalf("DialRoute() conn = %#v, want configured conn", got)
	}
}

func TestCoreRouteDialerRejectsMissingConfiguredRoute(t *testing.T) {
	t.Parallel()

	dialer := NewCoreRouteDialer(nil, nil, nil)
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	_, err := dialer.DialRoute(context.Background(), session.RouteGateway, spec)
	if err == nil || !strings.Contains(err.Error(), "gateway") {
		t.Fatalf("DialRoute() error = %v, want missing gateway dialer", err)
	}
}

func TestCoreRouteDialerPropagatesRouteError(t *testing.T) {
	t.Parallel()

	dialer := NewCoreRouteDialer(nil, staticStreamDialer{err: errors.New("gateway timeout")}, nil)
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	_, err := dialer.DialRoute(context.Background(), session.RouteGateway, spec)
	if err == nil || !strings.Contains(err.Error(), "gateway timeout") {
		t.Fatalf("DialRoute() error = %v, want propagated gateway failure", err)
	}
}

func TestCoreRouteDialerRejectsUnsupportedRoute(t *testing.T) {
	t.Parallel()

	dialer := NewCoreRouteDialer(nil, nil, nil)
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	_, err := dialer.DialRoute(context.Background(), session.Route("custom"), spec)
	if err == nil || !strings.Contains(err.Error(), "unsupported route") {
		t.Fatalf("DialRoute() error = %v, want unsupported route failure", err)
	}
}
