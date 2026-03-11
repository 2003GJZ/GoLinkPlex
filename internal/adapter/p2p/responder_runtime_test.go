package p2p

import (
	"context"
	"net"
	"testing"
	"time"

	domaindiscovery "GoLinkPlex/internal/domain/discovery"
	domainp2p "GoLinkPlex/internal/domain/p2p"
	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

type fakeDiscovery struct {
	bootstrapCalls int
	announceKey    string
	announcePort   int
}

func (d *fakeDiscovery) Bootstrap(context.Context) error {
	d.bootstrapCalls++
	return nil
}

func (d *fakeDiscovery) Announce(context.Context, string, int) (<-chan domaindiscovery.Peer, error) {
	peers := make(chan domaindiscovery.Peer)
	close(peers)
	return peers, nil
}

func (d *fakeDiscovery) Close() error { return nil }

type fakeExchange struct {
	published []domainsignaling.Message
	err       error
}

func (e *fakeExchange) Publish(_ context.Context, message domainsignaling.Message) error {
	if e.err != nil {
		return e.err
	}
	e.published = append(e.published, message)
	return nil
}

func (e *fakeExchange) Fetch(context.Context, domainsignaling.Query) ([]domainsignaling.Message, error) {
	return nil, nil
}

func TestResponderRuntimePublishesCandidatesBeforeServe(t *testing.T) {
	t.Parallel()

	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket() error = %v", err)
	}
	defer packetConn.Close()

	discovery := &fakeDiscovery{}
	exchange := &fakeExchange{}
	runtime := NewResponderRuntime(
		discovery,
		exchange,
		NewAcceptRuntime(packetConn, pipeBridge{}, time.Second),
		domainp2p.ConnectSpec{
			LocalPeerID:        "peer-a",
			RemotePeerID:       "peer-b",
			RendezvousKey:      "peer-a:peer-b",
			PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: packetConn.LocalAddr().String(), Attempts: 3, ProbeInterval: 100 * time.Millisecond},
			DiscoveryWindow:    time.Second,
			SignalTTL:          time.Minute,
			SignalPollInterval: 100 * time.Millisecond,
			SignalFetchLimit:   4,
			LocalCandidates:    []string{packetConn.LocalAddr().String()},
		},
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := runtime.Serve(ctx); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
	if discovery.bootstrapCalls != 1 {
		t.Fatalf("Bootstrap() calls = %d, want 1", discovery.bootstrapCalls)
	}
	if len(exchange.published) != 1 {
		t.Fatalf("Publish() calls = %d, want 1", len(exchange.published))
	}
}

func TestResolveLocalCandidateFiltersUnspecifiedAddresses(t *testing.T) {
	t.Parallel()

	if got := ResolveLocalCandidate("0.0.0.0:43100"); got != nil {
		t.Fatalf("ResolveLocalCandidate() = %+v, want nil", got)
	}
	got := ResolveLocalCandidate("127.0.0.1:43100")
	if len(got) != 1 || got[0] != "127.0.0.1:43100" {
		t.Fatalf("ResolveLocalCandidate() = %+v, want loopback candidate", got)
	}
}

func TestResponderRuntimeReturnsPublishError(t *testing.T) {
	t.Parallel()

	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket() error = %v", err)
	}
	defer packetConn.Close()

	runtime := NewResponderRuntime(
		&fakeDiscovery{},
		&fakeExchange{err: assertErr("publish failed")},
		NewAcceptRuntime(packetConn, pipeBridge{}, time.Second),
		domainp2p.ConnectSpec{
			LocalPeerID:        "peer-a",
			RemotePeerID:       "peer-b",
			RendezvousKey:      "peer-a:peer-b",
			PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: packetConn.LocalAddr().String(), Attempts: 3, ProbeInterval: 100 * time.Millisecond},
			DiscoveryWindow:    time.Second,
			SignalTTL:          time.Minute,
			SignalPollInterval: 100 * time.Millisecond,
			SignalFetchLimit:   4,
		},
	)

	err = runtime.Serve(context.Background())
	if err == nil || err.Error() != "publish responder candidates: publish failed" {
		t.Fatalf("Serve() error = %v, want publish failure", err)
	}
}
