package forwarding

import (
	"context"
	"fmt"
	"net"
	"time"

	adapterp2p "GoLinkPlex/internal/adapter/p2p"
	appp2p "GoLinkPlex/internal/app/p2p"
	domainp2p "GoLinkPlex/internal/domain/p2p"
	"GoLinkPlex/internal/domain/tunnel"
)

type connectEstablisher interface {
	Establish(ctx context.Context, spec domainp2p.ConnectSpec) (*appp2p.EstablishedPath, error)
}

type P2PStreamDialer struct {
	orchestrator connectEstablisher
	handshakeTTL time.Duration
}

func NewP2PStreamDialer(orchestrator connectEstablisher, handshakeTTL time.Duration) P2PStreamDialer {
	if handshakeTTL <= 0 {
		handshakeTTL = 5 * time.Second
	}
	return P2PStreamDialer{
		orchestrator: orchestrator,
		handshakeTTL: handshakeTTL,
	}
}

func (d P2PStreamDialer) DialP2P(ctx context.Context, spec tunnel.Spec) (net.Conn, error) {
	if d.orchestrator == nil {
		return nil, fmt.Errorf("p2p stream dialer is not configured")
	}
	if err := spec.Validate(); err != nil {
		return nil, fmt.Errorf("validate tunnel spec: %w", err)
	}
	if err := spec.P2P.Validate(); err != nil {
		return nil, fmt.Errorf("validate p2p profile: %w", err)
	}

	path, err := d.orchestrator.Establish(ctx, domainp2p.ConnectSpec{
		LocalPeerID:        spec.P2P.LocalPeerID,
		RemotePeerID:       spec.PeerID,
		RendezvousKey:      spec.P2P.RendezvousKey,
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: spec.P2P.UDPListenAddr, Attempts: 3, ProbeInterval: 100 * time.Millisecond},
		DiscoveryWindow:    spec.P2P.DiscoveryWindow,
		SignalTTL:          spec.P2P.SignalTTL,
		SignalPollInterval: spec.P2P.SignalPollInterval,
		SignalFetchLimit:   spec.P2P.SignalFetchLimit,
		LocalCandidates:    append([]string(nil), spec.P2P.LocalCandidates...),
	})
	if err != nil {
		return nil, fmt.Errorf("establish p2p path: %w", err)
	}

	handshakeCtx, cancel := context.WithTimeout(ctx, d.handshakeTTL)
	defer cancel()

	session, err := adapterp2p.DialSession(handshakeCtx, path.Conn(), path.RemoteAddr(), domainp2p.OpenPayload{
		Network: spec.Target.Network,
		Host:    spec.Target.Host,
		Port:    spec.Target.Port,
	})
	if err != nil {
		_ = path.Close()
		return nil, fmt.Errorf("open p2p stream: %w", err)
	}
	return session, nil
}
