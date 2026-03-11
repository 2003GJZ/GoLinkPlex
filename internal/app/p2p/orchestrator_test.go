package p2p

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	domaindiscovery "GoLinkPlex/internal/domain/discovery"
	domainp2p "GoLinkPlex/internal/domain/p2p"
	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

type fakePeerDiscovery struct {
	bootstrapCalls int
	bootstrapErr   error
	announceKey    string
	announcePort   int
	announceErr    error
	peers          <-chan domaindiscovery.Peer
}

func (d *fakePeerDiscovery) Bootstrap(context.Context) error {
	d.bootstrapCalls++
	return d.bootstrapErr
}

func (d *fakePeerDiscovery) Announce(_ context.Context, rendezvousKey string, port int) (<-chan domaindiscovery.Peer, error) {
	d.announceKey = rendezvousKey
	d.announcePort = port
	if d.announceErr != nil {
		return nil, d.announceErr
	}
	return d.peers, nil
}

func (d *fakePeerDiscovery) Close() error {
	return nil
}

type fakeSignalExchange struct {
	mu         sync.Mutex
	published  []domainsignaling.Message
	queries    []domainsignaling.Query
	fetches    [][]domainsignaling.Message
	publishErr error
	fetchErr   error
}

func (e *fakeSignalExchange) Publish(_ context.Context, message domainsignaling.Message) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.publishErr != nil {
		return e.publishErr
	}
	e.published = append(e.published, message)
	return nil
}

func (e *fakeSignalExchange) Fetch(_ context.Context, query domainsignaling.Query) ([]domainsignaling.Message, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queries = append(e.queries, query)
	if e.fetchErr != nil {
		return nil, e.fetchErr
	}
	if len(e.fetches) == 0 {
		return nil, nil
	}
	next := e.fetches[0]
	e.fetches = e.fetches[1:]
	return next, nil
}

type fakeHolePuncher struct {
	cfg        domainp2p.PunchConfig
	candidates []domainp2p.Candidate
	result     domainp2p.PunchResult
	conn       net.PacketConn
	remote     *net.UDPAddr
	err        error
}

func (p *fakeHolePuncher) Punch(_ context.Context, cfg domainp2p.PunchConfig, candidates []domainp2p.Candidate) (domainp2p.PunchResult, error) {
	p.cfg = cfg
	p.candidates = append([]domainp2p.Candidate(nil), candidates...)
	if p.err != nil {
		return domainp2p.PunchResult{}, p.err
	}
	return p.result, nil
}

func (p *fakeHolePuncher) PunchPath(ctx context.Context, cfg domainp2p.PunchConfig, candidates []domainp2p.Candidate) (net.PacketConn, *net.UDPAddr, domainp2p.PunchResult, error) {
	p.cfg = cfg
	p.candidates = append([]domainp2p.Candidate(nil), candidates...)
	if p.err != nil {
		return nil, nil, domainp2p.PunchResult{}, p.err
	}
	return p.conn, p.remote, p.result, nil
}

func TestConnectOrchestratorPublishesCandidatesAndPunchesMergedPeers(t *testing.T) {
	t.Parallel()

	discoveredPeers := make(chan domaindiscovery.Peer, 1)
	discoveredPeers <- domaindiscovery.Peer{IP: net.ParseIP("198.51.100.10"), Port: 43102, Source: "dht"}
	close(discoveredPeers)

	advertisement, err := domainp2p.CandidateAdvertisement{
		Candidates:  []string{"203.0.113.20:43103"},
		PublishedAt: time.Date(2026, 3, 12, 10, 1, 0, 0, time.UTC),
	}.Marshal()
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	discovery := &fakePeerDiscovery{peers: discoveredPeers}
	signaling := &fakeSignalExchange{
		fetches: [][]domainsignaling.Message{
			{{
				RendezvousKey: "peer-a:peer-b",
				SenderID:      "peer-b",
				ReceiverID:    "peer-a",
				Kind:          domainsignaling.KindCandidate,
				Body:          advertisement,
				CreatedAt:     time.Date(2026, 3, 12, 10, 1, 0, 0, time.UTC),
				ExpiresAt:     time.Date(2026, 3, 12, 10, 6, 0, 0, time.UTC),
			}},
		},
	}
	puncher := &fakeHolePuncher{
		result: domainp2p.PunchResult{
			LocalAddr:  "0.0.0.0:43100",
			RemoteAddr: "203.0.113.20:43103",
			RTT:        25 * time.Millisecond,
		},
	}

	orchestrator := NewConnectOrchestrator(discovery, signaling, puncher)
	orchestrator.now = func() time.Time {
		return time.Date(2026, 3, 12, 10, 0, 0, 0, time.UTC)
	}

	result, err := orchestrator.Connect(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 2, ProbeInterval: 100 * time.Millisecond},
		DiscoveryWindow:    2 * time.Second,
		SignalTTL:          5 * time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   8,
		LocalCandidates:    []string{"10.0.0.12:43100"},
	})
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	if discovery.bootstrapCalls != 1 {
		t.Fatalf("Bootstrap() calls = %d, want 1", discovery.bootstrapCalls)
	}
	if discovery.announceKey != "peer-a:peer-b" || discovery.announcePort != 43100 {
		t.Fatalf("Announce() = (%s,%d), want (peer-a:peer-b,43100)", discovery.announceKey, discovery.announcePort)
	}
	if len(signaling.published) != 1 {
		t.Fatalf("Publish() calls = %d, want 1", len(signaling.published))
	}
	if signaling.published[0].ReceiverID != "peer-b" || signaling.published[0].Kind != domainsignaling.KindCandidate {
		t.Fatalf("published message = %+v", signaling.published[0])
	}
	publishedAdvertisement, err := domainp2p.ParseCandidateAdvertisement(signaling.published[0].Body)
	if err != nil {
		t.Fatalf("ParseCandidateAdvertisement() error = %v", err)
	}
	if len(publishedAdvertisement.Candidates) != 1 || publishedAdvertisement.Candidates[0] != "10.0.0.12:43100" {
		t.Fatalf("published candidates = %+v", publishedAdvertisement.Candidates)
	}
	if len(puncher.candidates) != 2 {
		t.Fatalf("Punch() candidates len = %d, want 2", len(puncher.candidates))
	}
	if result.DiscoveredPeers != 1 || result.SignaledCandidates != 1 || result.CandidatesTried != 2 {
		t.Fatalf("Connect() result stats = %+v", result)
	}
}

func TestConnectOrchestratorPollsUntilSignalsArrive(t *testing.T) {
	t.Parallel()

	discoveredPeers := make(chan domaindiscovery.Peer)
	close(discoveredPeers)

	advertisement, err := domainp2p.CandidateAdvertisement{
		Candidates:  []string{"203.0.113.21:43104"},
		PublishedAt: time.Date(2026, 3, 12, 10, 2, 0, 0, time.UTC),
	}.Marshal()
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	discovery := &fakePeerDiscovery{peers: discoveredPeers}
	signaling := &fakeSignalExchange{
		fetches: [][]domainsignaling.Message{
			nil,
			{{
				RendezvousKey: "peer-a:peer-b",
				SenderID:      "peer-b",
				ReceiverID:    "peer-a",
				Kind:          domainsignaling.KindCandidate,
				Body:          advertisement,
				CreatedAt:     time.Date(2026, 3, 12, 10, 2, 0, 0, time.UTC),
				ExpiresAt:     time.Date(2026, 3, 12, 10, 7, 0, 0, time.UTC),
			}},
		},
	}
	puncher := &fakeHolePuncher{result: domainp2p.PunchResult{LocalAddr: "0.0.0.0:43100", RemoteAddr: "203.0.113.21:43104"}}
	orchestrator := NewConnectOrchestrator(discovery, signaling, puncher)
	sleepCalls := 0
	orchestrator.sleep = func(context.Context, time.Duration) error {
		sleepCalls++
		return nil
	}

	_, err = orchestrator.Connect(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          5 * time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	})
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	if sleepCalls != 1 {
		t.Fatalf("sleep calls = %d, want 1", sleepCalls)
	}
	if len(signaling.queries) != 2 {
		t.Fatalf("Fetch() calls = %d, want 2", len(signaling.queries))
	}
}

func TestConnectOrchestratorRejectsMissingDependencies(t *testing.T) {
	t.Parallel()

	orchestrator := NewConnectOrchestrator(nil, nil, nil)
	_, err := orchestrator.Connect(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	})
	if !errors.Is(err, ErrConnectOrchestratorDependencies) {
		t.Fatalf("Connect() error = %v, want %v", err, ErrConnectOrchestratorDependencies)
	}
}

func TestConnectOrchestratorReturnsBootstrapFailure(t *testing.T) {
	t.Parallel()

	orchestrator := NewConnectOrchestrator(&fakePeerDiscovery{bootstrapErr: errors.New("bootstrap failed")}, &fakeSignalExchange{}, &fakeHolePuncher{})
	_, err := orchestrator.Connect(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	})
	if err == nil || err.Error() != "bootstrap p2p discovery: bootstrap failed" {
		t.Fatalf("Connect() error = %v", err)
	}
}

func TestConnectOrchestratorReturnsPublishFailure(t *testing.T) {
	t.Parallel()

	discoveredPeers := make(chan domaindiscovery.Peer)
	close(discoveredPeers)

	orchestrator := NewConnectOrchestrator(
		&fakePeerDiscovery{peers: discoveredPeers},
		&fakeSignalExchange{publishErr: errors.New("publish failed")},
		&fakeHolePuncher{},
	)

	_, err := orchestrator.Connect(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	})
	if err == nil || err.Error() != "publish p2p candidate signal: publish failed" {
		t.Fatalf("Connect() error = %v", err)
	}
}

func TestConnectOrchestratorReturnsNoCandidatesAfterFilteringSignals(t *testing.T) {
	t.Parallel()

	discoveredPeers := make(chan domaindiscovery.Peer)
	close(discoveredPeers)

	expiredAdvertisement, err := domainp2p.CandidateAdvertisement{
		Candidates:  []string{"203.0.113.30:43105"},
		PublishedAt: time.Date(2026, 3, 12, 10, 2, 0, 0, time.UTC),
	}.Marshal()
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	signaling := &fakeSignalExchange{
		fetches: [][]domainsignaling.Message{
			{{
				RendezvousKey: "peer-a:peer-b",
				SenderID:      "peer-c",
				ReceiverID:    "peer-a",
				Kind:          domainsignaling.KindCandidate,
				Body:          expiredAdvertisement,
				CreatedAt:     time.Date(2026, 3, 12, 10, 0, 0, 0, time.UTC),
				ExpiresAt:     time.Date(2026, 3, 12, 10, 0, 30, 0, time.UTC),
			}},
		},
	}

	orchestrator := NewConnectOrchestrator(&fakePeerDiscovery{peers: discoveredPeers}, signaling, &fakeHolePuncher{})
	orchestrator.now = func() time.Time {
		return time.Date(2026, 3, 12, 10, 5, 0, 0, time.UTC)
	}
	orchestrator.sleep = func(context.Context, time.Duration) error {
		return context.DeadlineExceeded
	}

	_, err = orchestrator.Connect(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	})
	if !errors.Is(err, domainp2p.ErrNoCandidates) {
		t.Fatalf("Connect() error = %v, want %v", err, domainp2p.ErrNoCandidates)
	}
}

func TestConnectOrchestratorReturnsFetchFailure(t *testing.T) {
	t.Parallel()

	discoveredPeers := make(chan domaindiscovery.Peer)
	close(discoveredPeers)

	orchestrator := NewConnectOrchestrator(
		&fakePeerDiscovery{peers: discoveredPeers},
		&fakeSignalExchange{fetchErr: errors.New("fetch failed")},
		&fakeHolePuncher{},
	)

	_, err := orchestrator.Connect(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	})
	if err == nil || err.Error() != "fetch p2p candidate signal: fetch failed" {
		t.Fatalf("Connect() error = %v", err)
	}
}

func TestNewConnectOrchestratorSleepHonorsContext(t *testing.T) {
	t.Parallel()

	orchestrator := NewConnectOrchestrator(&fakePeerDiscovery{}, &fakeSignalExchange{}, &fakeHolePuncher{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := orchestrator.sleep(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("sleep() error = %v, want %v", err, context.Canceled)
	}
}

func TestConnectOrchestratorEstablishReturnsReusablePath(t *testing.T) {
	t.Parallel()

	discoveredPeers := make(chan domaindiscovery.Peer, 1)
	discoveredPeers <- domaindiscovery.Peer{IP: net.ParseIP("198.51.100.10"), Port: 43102, Source: "dht"}
	close(discoveredPeers)

	remote, err := net.ResolveUDPAddr("udp", "203.0.113.20:43103")
	if err != nil {
		t.Fatalf("ResolveUDPAddr() error = %v", err)
	}

	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket() error = %v", err)
	}

	puncher := &fakeHolePuncher{
		conn:   packetConn,
		remote: remote,
		result: domainp2p.PunchResult{
			LocalAddr:  packetConn.LocalAddr().String(),
			RemoteAddr: remote.String(),
			RTT:        25 * time.Millisecond,
		},
	}
	orchestrator := NewConnectOrchestrator(&fakePeerDiscovery{peers: discoveredPeers}, &fakeSignalExchange{}, puncher)

	path, err := orchestrator.Establish(context.Background(), domainp2p.ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        domainp2p.PunchConfig{LocalListenAddr: "127.0.0.1:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	})
	if err != nil {
		t.Fatalf("Establish() error = %v", err)
	}
	defer path.Close()

	if path.RemoteAddr().String() != remote.String() {
		t.Fatalf("RemoteAddr() = %s, want %s", path.RemoteAddr(), remote)
	}
	if path.Result().PunchResult.RemoteAddr != remote.String() {
		t.Fatalf("Result() = %+v", path.Result())
	}
}
