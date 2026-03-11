package forwarding

import (
	"context"
	"fmt"
	"net"
	"time"

	"GoLinkPlex/internal/domain/tunnel"
)

type DirectTCPStreamDialer struct {
	dialer net.Dialer
}

func NewDirectTCPStreamDialer(timeout time.Duration) DirectTCPStreamDialer {
	dialer := net.Dialer{}
	if timeout > 0 {
		dialer.Timeout = timeout
	}
	return DirectTCPStreamDialer{dialer: dialer}
}

func (d DirectTCPStreamDialer) DialP2P(ctx context.Context, spec tunnel.Spec) (net.Conn, error) {
	return d.dialTarget(ctx, "p2p", spec)
}

func (d DirectTCPStreamDialer) DialGateway(ctx context.Context, spec tunnel.Spec) (net.Conn, error) {
	return d.dialTarget(ctx, "gateway", spec)
}

func (d DirectTCPStreamDialer) DialRelay(ctx context.Context, spec tunnel.Spec) (net.Conn, error) {
	return d.dialTarget(ctx, "relay", spec)
}

func (d DirectTCPStreamDialer) dialTarget(ctx context.Context, routeName string, spec tunnel.Spec) (net.Conn, error) {
	if err := spec.Validate(); err != nil {
		return nil, fmt.Errorf("validate tunnel spec for %s direct dial: %w", routeName, err)
	}

	conn, err := d.dialer.DialContext(ctx, spec.Target.Network, spec.Target.Address())
	if err != nil {
		return nil, fmt.Errorf("direct %s dial to %s failed: %w", routeName, spec.Target.Address(), err)
	}
	return conn, nil
}
