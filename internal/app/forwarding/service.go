package forwarding

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"GoLinkPlex/internal/domain/tunnel"
	"GoLinkPlex/internal/port"
)

var ErrForwardingDependencies = errors.New("forwarding dependencies are not fully configured")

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

func (s *Service) Start(ctx context.Context, spec tunnel.Spec) (*Runtime, error) {
	if s.listeners == nil || s.dialer == nil || s.bridge == nil {
		return nil, ErrForwardingDependencies
	}
	if err := spec.Validate(); err != nil {
		return nil, fmt.Errorf("validate tunnel spec: %w", err)
	}

	listener, err := s.listeners.Listen(ctx, spec.Target.Network, spec.Expose.Address())
	if err != nil {
		return nil, fmt.Errorf("listen local endpoint: %w", err)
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

func (r *Runtime) loop(ctx context.Context, spec tunnel.Spec, dialer port.TunnelDialer, bridge port.StreamBridge) {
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

		go func(localConn net.Conn) {
			remoteConn, dialErr := dialer.Dial(ctx, spec)
			if dialErr != nil {
				_ = localConn.Close()
				return
			}
			if bridgeErr := bridge.Bridge(ctx, localConn, remoteConn); bridgeErr != nil {
				_ = localConn.Close()
				_ = remoteConn.Close()
			}
		}(conn)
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
