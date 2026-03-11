package p2p

import (
	"context"
	"fmt"
	"net"
	"time"

	domainp2p "GoLinkPlex/internal/domain/p2p"
	domainsignaling "GoLinkPlex/internal/domain/signaling"
	"GoLinkPlex/internal/port"
)

type ResponderRuntime struct {
	discovery port.PeerDiscovery
	signaling port.SignalExchange
	accept    *AcceptRuntime
	spec      domainp2p.ConnectSpec
	now       func() time.Time
}

func NewResponderRuntime(discovery port.PeerDiscovery, signaling port.SignalExchange, accept *AcceptRuntime, spec domainp2p.ConnectSpec) *ResponderRuntime {
	return &ResponderRuntime{
		discovery: discovery,
		signaling: signaling,
		accept:    accept,
		spec:      spec,
		now:       time.Now,
	}
}

func (r *ResponderRuntime) Serve(ctx context.Context) error {
	if r.discovery == nil || r.signaling == nil || r.accept == nil {
		return fmt.Errorf("responder runtime dependencies are not fully configured")
	}
	if err := r.spec.Validate(); err != nil {
		return fmt.Errorf("validate responder spec: %w", err)
	}
	if err := r.discovery.Bootstrap(ctx); err != nil {
		return fmt.Errorf("bootstrap responder discovery: %w", err)
	}

	port, err := r.spec.ListenPort()
	if err != nil {
		return fmt.Errorf("resolve responder listen port: %w", err)
	}

	stream, err := r.discovery.Announce(ctx, r.spec.RendezvousKey, port)
	if err != nil {
		return fmt.Errorf("announce responder rendezvous: %w", err)
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-stream:
				if !ok {
					return
				}
			}
		}
	}()

	if err := r.publishCandidates(ctx); err != nil {
		return err
	}

	return r.accept.Serve(ctx)
}

func (r *ResponderRuntime) publishCandidates(ctx context.Context) error {
	body, err := r.spec.Advertisement(r.now().UTC()).Marshal()
	if err != nil {
		return err
	}
	message := domainsignaling.Message{
		RendezvousKey: r.spec.RendezvousKey,
		SenderID:      r.spec.LocalPeerID,
		ReceiverID:    r.spec.RemotePeerID,
		Kind:          domainsignaling.KindCandidate,
		Body:          body,
		CreatedAt:     r.now().UTC(),
		ExpiresAt:     r.now().UTC().Add(r.spec.SignalTTL),
		Metadata: map[string]string{
			"transport": "udp",
			"phase":     "respond",
		},
	}
	if err := r.signaling.Publish(ctx, message); err != nil {
		return fmt.Errorf("publish responder candidates: %w", err)
	}
	return nil
}

func ResolveLocalCandidate(address string) []string {
	host, portText, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return nil
	}
	return []string{net.JoinHostPort(host, portText)}
}
