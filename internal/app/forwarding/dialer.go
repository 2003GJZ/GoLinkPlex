package forwarding

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/domain/tunnel"
	"GoLinkPlex/internal/port"
)

var ErrResilientDialerDependencies = errors.New("resilient dialer dependencies are not fully configured")

type ResilientDialer struct {
	routes   port.RouteDialer
	recovery port.RecoveryCoordinator
	states   port.TunnelStateStore
	now      func() time.Time
}

func NewResilientDialer(routes port.RouteDialer, recovery port.RecoveryCoordinator, states port.TunnelStateStore) *ResilientDialer {
	return &ResilientDialer{
		routes:   routes,
		recovery: recovery,
		states:   states,
		now:      time.Now,
	}
}

func (d *ResilientDialer) Dial(ctx context.Context, spec tunnel.Spec) (net.Conn, error) {
	if d.routes == nil || d.recovery == nil || d.states == nil {
		return nil, ErrResilientDialerDependencies
	}
	if err := spec.Validate(); err != nil {
		return nil, fmt.Errorf("validate tunnel spec: %w", err)
	}

	state, err := d.loadState(ctx, spec)
	if err != nil {
		return nil, err
	}

	conn, primaryErr := d.routes.DialRoute(ctx, state.LastRoute, spec)
	if primaryErr == nil {
		_ = d.states.Save(ctx, state)
		return conn, nil
	}

	primaryRoute := state.LastRoute
	state.TimeoutAt = d.now().UTC()
	recoveryResult, recoveryErr := d.recovery.Recover(ctx, state)
	if recoveryErr != nil {
		return nil, fmt.Errorf(
			"dial primary route %s failed: %v; recover failed: %w",
			state.LastRoute,
			primaryErr,
			recoveryErr,
		)
	}

	conn, recoveredErr := d.routes.DialRoute(ctx, recoveryResult.Route, spec)
	if recoveredErr != nil {
		return nil, fmt.Errorf(
			"dial primary route %s failed: %v; recovered route %s via %s failed: %w",
			primaryRoute,
			primaryErr,
			recoveryResult.Route,
			recoveryResult.Strategy,
			recoveredErr,
		)
	}

	state.LastRoute = recoveryResult.Route
	if err := d.states.Save(ctx, state); err != nil {
		return nil, fmt.Errorf("persist recovered route: %w", err)
	}
	return conn, nil
}

func (d *ResilientDialer) loadState(ctx context.Context, spec tunnel.Spec) (session.State, error) {
	state, err := d.states.Load(ctx, spec.ID)
	if err == nil {
		if state.LastRoute == "" {
			state.LastRoute = session.RouteP2P
		}
		if state.SessionID == "" {
			state.SessionID = spec.ID
		}
		if state.PeerID == "" {
			state.PeerID = spec.PeerID
		}
		return state, nil
	}
	if !errors.Is(err, port.ErrTunnelStateNotFound) {
		return session.State{}, fmt.Errorf("load tunnel state: %w", err)
	}

	return session.State{
		SessionID: spec.ID,
		PeerID:    spec.PeerID,
		LastRoute: session.RouteP2P,
	}, nil
}
