package port

import (
	"context"
	"net"

	"GoLinkPlex/internal/domain/tunnel"
)

type P2PStreamDialer interface {
	DialP2P(ctx context.Context, spec tunnel.Spec) (net.Conn, error)
}

type GatewayStreamDialer interface {
	DialGateway(ctx context.Context, spec tunnel.Spec) (net.Conn, error)
}

type RelayStreamDialer interface {
	DialRelay(ctx context.Context, spec tunnel.Spec) (net.Conn, error)
}
