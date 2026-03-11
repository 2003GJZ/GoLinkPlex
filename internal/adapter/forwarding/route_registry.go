package forwarding

import (
	"context"
	"fmt"
	"net"
	"sync"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
)

type RouteDialFunc func(ctx context.Context, spec tunnel.Spec) (net.Conn, error)

type RouteDialerRegistry struct {
	mu       sync.RWMutex
	handlers map[session.Route]RouteDialFunc
}

func NewRouteDialerRegistry() *RouteDialerRegistry {
	return &RouteDialerRegistry{
		handlers: make(map[session.Route]RouteDialFunc),
	}
}

func (r *RouteDialerRegistry) Register(route session.Route, handler RouteDialFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[route] = handler
}

func (r *RouteDialerRegistry) DialRoute(ctx context.Context, route session.Route, spec tunnel.Spec) (net.Conn, error) {
	r.mu.RLock()
	handler, ok := r.handlers[route]
	r.mu.RUnlock()
	if !ok || handler == nil {
		return nil, fmt.Errorf("no route dialer registered for %s", route)
	}
	return handler(ctx, spec)
}
