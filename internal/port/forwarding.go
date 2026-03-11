package port

import (
	"context"
	"errors"
	"net"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
)

var ErrTunnelStateNotFound = errors.New("tunnel state not found")

type AcceptCloser interface {
	Accept() (net.Conn, error)
	Close() error
	Addr() net.Addr
}

type ListenerFactory interface {
	Listen(ctx context.Context, network string, address string) (AcceptCloser, error)
}

type TunnelDialer interface {
	Dial(ctx context.Context, spec tunnel.Spec) (net.Conn, error)
}

type RouteDialer interface {
	DialRoute(ctx context.Context, route session.Route, spec tunnel.Spec) (net.Conn, error)
}

type RecoveryCoordinator interface {
	Recover(ctx context.Context, state session.State) (session.RecoveryResult, error)
}

type TunnelStateStore interface {
	Load(ctx context.Context, tunnelID string) (session.State, error)
	Save(ctx context.Context, state session.State) error
}

type StreamBridge interface {
	Bridge(ctx context.Context, left net.Conn, right net.Conn) error
}
