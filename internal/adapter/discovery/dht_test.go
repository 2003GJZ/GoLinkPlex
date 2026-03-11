package discovery

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/anacrolix/dht"
	"github.com/anacrolix/dht/krpc"
)

func TestFlattenPeersConvertsDHTValues(t *testing.T) {
	t.Parallel()

	values := dht.PeersValues{
		Peers: []dht.Peer{
			{IP: net.ParseIP("203.0.113.10"), Port: 43123},
			{IP: net.ParseIP("203.0.113.11"), Port: 43124},
		},
		NodeInfo: krpc.NodeInfo{
			Addr: krpc.NodeAddr{
				IP:   net.ParseIP("198.51.100.20"),
				Port: 6881,
			},
		},
	}

	peers := flattenPeers(values)
	if len(peers) != 2 {
		t.Fatalf("flattenPeers() len = %d, want 2", len(peers))
	}
	if peers[0].Address() != "203.0.113.10:43123" {
		t.Fatalf("flattenPeers()[0] = %+v", peers[0])
	}
}

func TestNewDHTPeerDiscoveryCreatesLocalServer(t *testing.T) {
	t.Parallel()

	discovery, err := NewDHTPeerDiscovery(DHTConfig{
		ListenAddr: ":0",
		NoSecurity: true,
		StartingNodes: func() ([]dht.Addr, error) {
			return nil, nil
		},
	})
	if err != nil {
		t.Fatalf("NewDHTPeerDiscovery() error = %v", err)
	}
	defer discovery.Close()
}

func TestBootstrapRespectsContextCancellation(t *testing.T) {
	t.Parallel()

	discovery, err := NewDHTPeerDiscovery(DHTConfig{
		ListenAddr: ":0",
		NoSecurity: true,
		StartingNodes: func() ([]dht.Addr, error) {
			time.Sleep(200 * time.Millisecond)
			return nil, nil
		},
	})
	if err != nil {
		t.Fatalf("NewDHTPeerDiscovery() error = %v", err)
	}
	defer discovery.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := discovery.Bootstrap(ctx); err != context.Canceled {
		t.Fatalf("Bootstrap() error = %v, want %v", err, context.Canceled)
	}
}

func TestBootstrapReturnsWrappedErrorWhenNoInitialNodes(t *testing.T) {
	t.Parallel()

	discovery, err := NewDHTPeerDiscovery(DHTConfig{
		ListenAddr: ":0",
		NoSecurity: true,
		StartingNodes: func() ([]dht.Addr, error) {
			return nil, nil
		},
	})
	if err != nil {
		t.Fatalf("NewDHTPeerDiscovery() error = %v", err)
	}
	defer discovery.Close()

	err = discovery.Bootstrap(context.Background())
	if err == nil {
		t.Fatal("Bootstrap() error = nil, want wrapped no initial nodes failure")
	}
}

func TestAnnounceReturnsWrappedErrorWhenNoInitialNodes(t *testing.T) {
	t.Parallel()

	discovery, err := NewDHTPeerDiscovery(DHTConfig{
		ListenAddr: ":0",
		NoSecurity: true,
		StartingNodes: func() ([]dht.Addr, error) {
			return nil, nil
		},
	})
	if err != nil {
		t.Fatalf("NewDHTPeerDiscovery() error = %v", err)
	}
	defer discovery.Close()

	_, err = discovery.Announce(context.Background(), "peer-a:peer-b", 43123)
	if err == nil {
		t.Fatal("Announce() error = nil, want wrapped no initial nodes failure")
	}
}

func TestCloseCanBeCalledAfterLifecycleMethods(t *testing.T) {
	t.Parallel()

	discovery, err := NewDHTPeerDiscovery(DHTConfig{
		ListenAddr: ":0",
		NoSecurity: true,
		StartingNodes: func() ([]dht.Addr, error) {
			return nil, nil
		},
	})
	if err != nil {
		t.Fatalf("NewDHTPeerDiscovery() error = %v", err)
	}

	_ = discovery.Close()
	if err := discovery.Close(); err == nil {
		t.Fatal("Close() second call = nil, want socket close error")
	}
}

func TestAwaitBootstrapWrapsFailure(t *testing.T) {
	t.Parallel()

	err := awaitBootstrap(context.Background(), func() error {
		return errors.New("boom")
	})
	if err == nil || err.Error() != "bootstrap dht discovery: boom" {
		t.Fatalf("awaitBootstrap() error = %v", err)
	}
}

func TestStreamPeerValuesForwardsAndCloses(t *testing.T) {
	t.Parallel()

	in := make(chan dht.PeersValues, 1)
	closed := false
	out := streamPeerValues(context.Background(), in, func() {
		closed = true
	})

	in <- dht.PeersValues{
		Peers: []dht.Peer{
			{IP: net.ParseIP("203.0.113.10"), Port: 43123},
		},
		NodeInfo: krpc.NodeInfo{
			Addr: krpc.NodeAddr{
				IP:   net.ParseIP("198.51.100.20"),
				Port: 6881,
			},
		},
	}
	close(in)

	peer := <-out
	if peer.Address() != "203.0.113.10:43123" || peer.Source != "198.51.100.20:6881" {
		t.Fatalf("streamPeerValues() peer = %+v", peer)
	}
	if _, ok := <-out; ok {
		t.Fatal("streamPeerValues() channel should be closed")
	}
	if !closed {
		t.Fatal("streamPeerValues() closeFn was not called")
	}
}

func TestStreamPeerValuesHonorsContextCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan dht.PeersValues)
	closed := false
	out := streamPeerValues(ctx, in, func() {
		closed = true
	})
	cancel()
	if _, ok := <-out; ok {
		t.Fatal("streamPeerValues() channel should close on context cancellation")
	}
	if !closed {
		t.Fatal("streamPeerValues() closeFn was not called")
	}
}
