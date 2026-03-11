package forwarding

import (
	"context"
	"net"
	"testing"
	"time"

	appp2p "GoLinkPlex/internal/app/p2p"
	domainp2p "GoLinkPlex/internal/domain/p2p"
	"GoLinkPlex/internal/domain/tunnel"
)

type fakeConnectOrchestrator struct {
	spec domainp2p.ConnectSpec
	path *appp2p.EstablishedPath
	err  error
}

func (o *fakeConnectOrchestrator) Establish(_ context.Context, spec domainp2p.ConnectSpec) (*appp2p.EstablishedPath, error) {
	o.spec = spec
	if o.err != nil {
		return nil, o.err
	}
	return o.path, nil
}

func TestP2PStreamDialerBuildsConnectSpecFromTunnel(t *testing.T) {
	t.Parallel()

	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket() error = %v", err)
	}
	defer conn.Close()

	remote, err := net.ResolveUDPAddr("udp", "127.0.0.1:43101")
	if err != nil {
		t.Fatalf("ResolveUDPAddr() error = %v", err)
	}

	orchestrator := &fakeConnectOrchestrator{
		path: appp2p.NewEstablishedPath(conn, remote, domainp2p.ConnectResult{
			PunchResult: domainp2p.PunchResult{
				LocalAddr:  conn.LocalAddr().String(),
				RemoteAddr: remote.String(),
				RTT:        25 * time.Millisecond,
			},
		}),
	}

	dialer := NewP2PStreamDialer(orchestrator, 2*time.Second)
	_, err = dialer.DialP2P(context.Background(), tunnel.Spec{
		ID:     "mysql-dev",
		PeerID: "peer-b",
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{BindHost: "127.0.0.1", BindPort: 13306},
		Target: tunnel.Endpoint{Network: "tcp", Host: "127.0.0.1", Port: 3306},
		P2P: tunnel.P2PProfile{
			LocalPeerID:        "peer-a",
			RendezvousKey:      "peer-a:peer-b",
			UDPListenAddr:      "127.0.0.1:43100",
			DiscoveryWindow:    2 * time.Second,
			SignalTTL:          5 * time.Minute,
			SignalPollInterval: 100 * time.Millisecond,
			SignalFetchLimit:   8,
			LocalCandidates:    []string{"10.0.0.12:43100"},
		},
	})
	if err == nil {
		t.Fatal("DialP2P() error = nil, want handshake failure because no remote runtime is attached")
	}

	if orchestrator.spec.LocalPeerID != "peer-a" || orchestrator.spec.RemotePeerID != "peer-b" {
		t.Fatalf("ConnectSpec() peer mapping = %+v", orchestrator.spec)
	}
	if orchestrator.spec.PunchConfig.LocalListenAddr != "127.0.0.1:43100" || orchestrator.spec.SignalFetchLimit != 8 {
		t.Fatalf("ConnectSpec() p2p mapping = %+v", orchestrator.spec)
	}
}
