package forwarding

import (
	"context"
	"strings"
	"testing"

	"GoLinkPlex/internal/domain/tunnel"
)

func TestMockStreamDialerReturnsDefaultPlaceholderError(t *testing.T) {
	t.Parallel()

	dialer := NewMockStreamDialer("p2p", nil)
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	_, err := dialer.DialP2P(context.Background(), spec)
	if err == nil || !strings.Contains(err.Error(), "no live stream implementation yet") {
		t.Fatalf("DialP2P() error = %v, want placeholder failure", err)
	}
}

func TestMockStreamDialerPropagatesCustomErrorForAllRoutes(t *testing.T) {
	t.Parallel()

	dialer := NewMockStreamDialer("gateway", assertErr("gateway unavailable"))
	spec := tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
	}

	check := func(name string, err error) {
		t.Helper()
		if err == nil || err.Error() != "gateway unavailable" {
			t.Fatalf("%s error = %v, want gateway unavailable", name, err)
		}
	}

	_, err := dialer.DialGateway(context.Background(), spec)
	check("DialGateway()", err)
	_, err = dialer.DialRelay(context.Background(), spec)
	check("DialRelay()", err)
}

type assertErr string

func (e assertErr) Error() string {
	return string(e)
}
