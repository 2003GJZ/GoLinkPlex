package forwarding

import (
	"context"
	"net"
	"strings"
	"testing"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
)

func TestRouteDialerRegistryDispatchesByRoute(t *testing.T) {
	t.Parallel()

	registry := NewRouteDialerRegistry()
	conn, peer := net.Pipe()
	defer peer.Close()

	registry.Register(session.RouteP2P, func(_ context.Context, spec tunnel.Spec) (net.Conn, error) {
		if spec.PeerID != "peer-db" {
			t.Fatalf("spec.PeerID = %s, want peer-db", spec.PeerID)
		}
		return conn, nil
	})

	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	got, err := registry.DialRoute(context.Background(), session.RouteP2P, spec)
	if err != nil {
		t.Fatalf("DialRoute() error = %v", err)
	}
	if got != conn {
		t.Fatalf("DialRoute() conn = %#v, want registered conn", got)
	}
}

func TestRouteDialerRegistryRejectsMissingRoute(t *testing.T) {
	t.Parallel()

	registry := NewRouteDialerRegistry()
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	_, err := registry.DialRoute(context.Background(), session.RouteRelay, spec)
	if err == nil || !strings.Contains(err.Error(), "relay") {
		t.Fatalf("DialRoute() error = %v, want missing relay dialer", err)
	}
}
