package proxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	domainproxy "GoLinkPlex/internal/domain/proxy"
	"GoLinkPlex/internal/port"
)

var ErrProxyDependencies = errors.New("proxy dependencies are not fully configured")

type Service struct {
	listeners port.ListenerFactory
	dialer    port.TunnelDialer
	bridge    port.StreamBridge
}

func NewService(listeners port.ListenerFactory, dialer port.TunnelDialer, bridge port.StreamBridge) *Service {
	return &Service{
		listeners: listeners,
		dialer:    dialer,
		bridge:    bridge,
	}
}

type Runtime struct {
	listener  port.AcceptCloser
	done      chan error
	closed    chan struct{}
	closeOnce sync.Once
}

func (s *Service) Start(ctx context.Context, spec domainproxy.Socks5Spec) (*Runtime, error) {
	if s.listeners == nil || s.dialer == nil || s.bridge == nil {
		return nil, ErrProxyDependencies
	}
	if err := spec.Validate(); err != nil {
		return nil, fmt.Errorf("validate socks5 spec: %w", err)
	}

	listener, err := s.listeners.Listen(ctx, "tcp", spec.Address())
	if err != nil {
		return nil, fmt.Errorf("listen socks5 endpoint: %w", err)
	}

	runtime := &Runtime{
		listener: listener,
		done:     make(chan error, 1),
		closed:   make(chan struct{}),
	}
	go runtime.loop(ctx, spec, s.dialer, s.bridge)
	return runtime, nil
}

func (r *Runtime) Addr() string {
	return r.listener.Addr().String()
}

func (r *Runtime) Close() error {
	var err error
	r.closeOnce.Do(func() {
		close(r.closed)
		err = r.listener.Close()
	})
	return err
}

func (r *Runtime) Wait() error {
	return <-r.done
}

func (r *Runtime) loop(ctx context.Context, spec domainproxy.Socks5Spec, dialer port.TunnelDialer, bridge port.StreamBridge) {
	defer close(r.done)

	for {
		conn, err := r.listener.Accept()
		if err != nil {
			if ctx.Err() != nil || r.isClosed() || errors.Is(err, net.ErrClosed) {
				r.done <- nil
				return
			}
			r.done <- err
			return
		}

		go handleConn(ctx, spec, conn, dialer, bridge)
	}
}

func handleConn(ctx context.Context, spec domainproxy.Socks5Spec, client net.Conn, dialer port.TunnelDialer, bridge port.StreamBridge) {
	methods, err := domainproxy.ReadClientMethods(client)
	if err != nil {
		_ = client.Close()
		return
	}

	method, err := domainproxy.SelectAuthMethod(spec, methods)
	if err != nil {
		_ = domainproxy.WriteMethodSelection(client, domainproxy.MethodNoAcceptable)
		_ = client.Close()
		return
	}
	if err := domainproxy.WriteMethodSelection(client, method); err != nil {
		_ = client.Close()
		return
	}

	req, err := domainproxy.ReadRequest(client)
	if err != nil {
		reply := domainproxy.ReplyGeneralFailure
		switch {
		case errors.Is(err, domainproxy.ErrUnsupportedCommand):
			reply = domainproxy.ReplyCommandNotSupported
		case errors.Is(err, domainproxy.ErrUnsupportedAddressType):
			reply = domainproxy.ReplyAddressNotSupported
		}
		_ = domainproxy.WriteReply(client, reply, nil)
		_ = client.Close()
		return
	}

	tunnelSpec := domainproxy.BuildConnectTunnelSpec(spec, req)
	remote, err := dialer.Dial(ctx, tunnelSpec)
	if err != nil {
		_ = domainproxy.WriteReply(client, domainproxy.ReplyGeneralFailure, nil)
		_ = client.Close()
		return
	}
	if err := domainproxy.WriteReply(client, domainproxy.ReplySucceeded, remote.LocalAddr()); err != nil {
		_ = client.Close()
		_ = remote.Close()
		return
	}

	if err := bridge.Bridge(ctx, client, remote); err != nil {
		_ = client.Close()
		_ = remote.Close()
	}
}

func (r *Runtime) isClosed() bool {
	select {
	case <-r.closed:
		return true
	default:
		return false
	}
}
