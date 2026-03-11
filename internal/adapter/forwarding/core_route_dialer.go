package forwarding

import (
	"context"
	"fmt"
	"net"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
	"GoLinkPlex/internal/port"
)

type CoreRouteDialer struct {
	p2p     port.P2PStreamDialer
	gateway port.GatewayStreamDialer
	relay   port.RelayStreamDialer
}

func NewCoreRouteDialer(p2p port.P2PStreamDialer, gateway port.GatewayStreamDialer, relay port.RelayStreamDialer) CoreRouteDialer {
	return CoreRouteDialer{
		p2p:     p2p,
		gateway: gateway,
		relay:   relay,
	}
}

func (d CoreRouteDialer) DialRoute(ctx context.Context, route session.Route, spec tunnel.Spec) (net.Conn, error) {
	switch route {
	case session.RouteP2P:
		if d.p2p == nil {
			return nil, fmt.Errorf("p2p stream dialer is not configured")
		}
		return d.p2p.DialP2P(ctx, spec)
	case session.RouteGateway:
		if d.gateway == nil {
			return nil, fmt.Errorf("gateway stream dialer is not configured")
		}
		return d.gateway.DialGateway(ctx, spec)
	case session.RouteRelay:
		if d.relay == nil {
			return nil, fmt.Errorf("relay stream dialer is not configured")
		}
		return d.relay.DialRelay(ctx, spec)
	default:
		return nil, fmt.Errorf("unsupported route: %s", route)
	}
}
