package forwarding

import (
	"context"
	"fmt"
	"net"

	"GoLinkPlex/internal/domain/tunnel"
)

type MockStreamDialer struct {
	RouteName string
	Err       error
}

func NewMockStreamDialer(routeName string, err error) MockStreamDialer {
	return MockStreamDialer{
		RouteName: routeName,
		Err:       err,
	}
}

func (d MockStreamDialer) DialP2P(_ context.Context, _ tunnel.Spec) (net.Conn, error) {
	return nil, d.wrapErr()
}

func (d MockStreamDialer) DialGateway(_ context.Context, _ tunnel.Spec) (net.Conn, error) {
	return nil, d.wrapErr()
}

func (d MockStreamDialer) DialRelay(_ context.Context, _ tunnel.Spec) (net.Conn, error) {
	return nil, d.wrapErr()
}

func (d MockStreamDialer) wrapErr() error {
	if d.Err != nil {
		return d.Err
	}
	return fmt.Errorf("%s mock dialer has no live stream implementation yet", d.RouteName)
}
