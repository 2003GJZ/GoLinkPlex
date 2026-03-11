package p2p

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	domaindiscovery "GoLinkPlex/internal/domain/discovery"
	domainp2p "GoLinkPlex/internal/domain/p2p"
	domainsignaling "GoLinkPlex/internal/domain/signaling"
	"GoLinkPlex/internal/port"
)

var ErrConnectOrchestratorDependencies = errors.New("p2p connect orchestrator dependencies are not fully configured")
var ErrEstablishedPathUnsupported = errors.New("configured hole puncher does not support reusable packet paths")

type ConnectOrchestrator struct {
	discovery port.PeerDiscovery
	signaling port.SignalExchange
	puncher   port.HolePuncher
	now       func() time.Time
	sleep     func(context.Context, time.Duration) error
}

func NewConnectOrchestrator(discovery port.PeerDiscovery, signaling port.SignalExchange, puncher port.HolePuncher) *ConnectOrchestrator {
	return &ConnectOrchestrator{
		discovery: discovery,
		signaling: signaling,
		puncher:   puncher,
		now:       time.Now,
		sleep: func(ctx context.Context, d time.Duration) error {
			timer := time.NewTimer(d)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		},
	}
}

func (o *ConnectOrchestrator) Connect(ctx context.Context, spec domainp2p.ConnectSpec) (domainp2p.ConnectResult, error) {
	path, err := o.Establish(ctx, spec)
	if err != nil {
		return domainp2p.ConnectResult{}, err
	}
	defer path.Close()
	return path.Result(), nil
}

func (o *ConnectOrchestrator) Establish(ctx context.Context, spec domainp2p.ConnectSpec) (*EstablishedPath, error) {
	if o.discovery == nil || o.signaling == nil || o.puncher == nil {
		return nil, ErrConnectOrchestratorDependencies
	}
	if err := spec.Validate(); err != nil {
		return nil, fmt.Errorf("validate p2p connect spec: %w", err)
	}
	if err := o.discovery.Bootstrap(ctx); err != nil {
		return nil, fmt.Errorf("bootstrap p2p discovery: %w", err)
	}

	punchPort, err := spec.ListenPort()
	if err != nil {
		return nil, fmt.Errorf("resolve p2p punch port: %w", err)
	}

	discoveryCtx, cancel := context.WithTimeout(ctx, spec.DiscoveryWindow)
	defer cancel()

	peerStream, err := o.discovery.Announce(discoveryCtx, spec.RendezvousKey, punchPort)
	if err != nil {
		return nil, fmt.Errorf("announce p2p rendezvous: %w", err)
	}

	publishedAt := o.now().UTC()
	advertisement := spec.Advertisement(publishedAt)
	body, err := advertisement.Marshal()
	if err != nil {
		return nil, err
	}
	message := domainsignaling.Message{
		RendezvousKey: spec.RendezvousKey,
		SenderID:      spec.LocalPeerID,
		ReceiverID:    spec.RemotePeerID,
		Kind:          domainsignaling.KindCandidate,
		Body:          body,
		CreatedAt:     publishedAt,
		ExpiresAt:     publishedAt.Add(spec.SignalTTL),
		Metadata: map[string]string{
			"transport": "udp",
			"phase":     "connect",
		},
	}
	if err := o.signaling.Publish(ctx, message); err != nil {
		return nil, fmt.Errorf("publish p2p candidate signal: %w", err)
	}

	discoveredPeers := make([]domaindiscovery.Peer, 0, spec.SignalFetchLimit)
	signaledMessages := make([]domainsignaling.Message, 0, spec.SignalFetchLimit)
	for {
		discoveredPeers = append(discoveredPeers, drainDiscoveredPeers(peerStream)...)

		messages, err := o.signaling.Fetch(ctx, domainsignaling.Query{
			RendezvousKey: spec.RendezvousKey,
			ReceiverID:    spec.LocalPeerID,
			Limit:         spec.SignalFetchLimit,
		})
		if err != nil {
			return nil, fmt.Errorf("fetch p2p candidate signal: %w", err)
		}
		signaledMessages = append(signaledMessages, filterCandidateMessages(messages, spec.RemotePeerID, o.now())...)

		if len(discoveredPeers) > 0 || len(signaledMessages) > 0 {
			break
		}
		if err := discoveryCtx.Err(); err != nil {
			break
		}
		if err := o.sleep(discoveryCtx, spec.SignalPollInterval); err != nil {
			break
		}
	}

	cancel()
	discoveredPeers = append(discoveredPeers, collectRemainingPeers(peerStream)...)

	candidates, signaledCount, err := mergeCandidates(discoveredPeers, signaledMessages)
	if err != nil {
		return nil, fmt.Errorf("merge p2p candidates: %w", err)
	}
	if len(candidates) == 0 {
		return nil, domainp2p.ErrNoCandidates
	}

	reusablePuncher, ok := o.puncher.(port.ReusableHolePuncher)
	if !ok {
		return nil, ErrEstablishedPathUnsupported
	}

	conn, remoteAddr, result, err := reusablePuncher.PunchPath(ctx, spec.PunchConfig, candidates)
	if err != nil {
		return nil, fmt.Errorf("execute udp hole punch: %w", err)
	}

	return NewEstablishedPath(conn, remoteAddr, domainp2p.ConnectResult{
		PunchResult:        result,
		DiscoveredPeers:    len(discoveredPeers),
		SignaledCandidates: signaledCount,
		CandidatesTried:    len(candidates),
	}), nil
}

func drainDiscoveredPeers(peerStream <-chan domaindiscovery.Peer) []domaindiscovery.Peer {
	var peers []domaindiscovery.Peer
	for {
		select {
		case peer, ok := <-peerStream:
			if !ok {
				return peers
			}
			peers = append(peers, peer)
		default:
			return peers
		}
	}
}

func collectRemainingPeers(peerStream <-chan domaindiscovery.Peer) []domaindiscovery.Peer {
	var peers []domaindiscovery.Peer
	for peer := range peerStream {
		peers = append(peers, peer)
	}
	return peers
}

func filterCandidateMessages(messages []domainsignaling.Message, remotePeerID string, now time.Time) []domainsignaling.Message {
	filtered := make([]domainsignaling.Message, 0, len(messages))
	for _, message := range messages {
		if message.Kind != domainsignaling.KindCandidate {
			continue
		}
		if message.SenderID != remotePeerID {
			continue
		}
		if !message.ExpiresAt.After(now.UTC()) {
			continue
		}
		filtered = append(filtered, message)
	}
	return filtered
}

func mergeCandidates(discoveredPeers []domaindiscovery.Peer, signaledMessages []domainsignaling.Message) ([]domainp2p.Candidate, int, error) {
	unique := make(map[string]domainp2p.Candidate, len(discoveredPeers)+len(signaledMessages))

	for _, peer := range discoveredPeers {
		addr, err := netResolvePeer(peer)
		if err != nil {
			continue
		}
		unique[addr.Addr.String()] = addr
	}

	signaledCount := 0
	for _, message := range signaledMessages {
		advertisement, err := domainp2p.ParseCandidateAdvertisement(message.Body)
		if err != nil {
			continue
		}
		resolved, err := advertisement.ResolveCandidates()
		if err != nil {
			continue
		}
		signaledCount += len(resolved)
		for _, candidate := range resolved {
			unique[candidate.Addr.String()] = candidate
		}
	}

	candidates := make([]domainp2p.Candidate, 0, len(unique))
	for _, candidate := range unique {
		candidates = append(candidates, candidate)
	}
	return candidates, signaledCount, nil
}

func netResolvePeer(peer domaindiscovery.Peer) (domainp2p.Candidate, error) {
	addr, err := net.ResolveUDPAddr("udp", peer.Address())
	if err != nil {
		return domainp2p.Candidate{}, err
	}
	return domainp2p.Candidate{Addr: addr}, nil
}
