package forwarding

import (
	"context"
	"fmt"
	"net"

	"GoLinkPlex/internal/port"
)

type TCPListenerFactory struct {
	config net.ListenConfig
}

func NewTCPListenerFactory() TCPListenerFactory {
	return TCPListenerFactory{}
}

func (f TCPListenerFactory) Listen(ctx context.Context, network string, address string) (port.AcceptCloser, error) {
	listener, err := f.config.Listen(ctx, network, address)
	if err != nil {
		return nil, fmt.Errorf("listen %s %s: %w", network, address, err)
	}
	return listener, nil
}
