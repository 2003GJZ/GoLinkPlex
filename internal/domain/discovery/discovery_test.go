package discovery

import (
	"net"
	"testing"
)

func TestRendezvousInfoHashIsDeterministic(t *testing.T) {
	t.Parallel()

	first := RendezvousInfoHash("peer-a:peer-b")
	second := RendezvousInfoHash("peer-a:peer-b")
	if first != second {
		t.Fatalf("RendezvousInfoHash() mismatch: %x vs %x", first, second)
	}
	if RendezvousID("peer-a:peer-b") == RendezvousID("peer-a:peer-c") {
		t.Fatal("RendezvousID() should differ for different keys")
	}
}

func TestPeerAddressFormatsHostPort(t *testing.T) {
	t.Parallel()

	peer := Peer{
		IP:   net.ParseIP("127.0.0.1"),
		Port: 43123,
	}
	if got := peer.Address(); got != "127.0.0.1:43123" {
		t.Fatalf("Address() = %s, want 127.0.0.1:43123", got)
	}
}
