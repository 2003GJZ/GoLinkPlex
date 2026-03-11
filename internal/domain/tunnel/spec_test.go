package tunnel

import (
	"errors"
	"testing"
	"time"
)

func TestSpecValidateAcceptsLocalMysqlForward(t *testing.T) {
	t.Parallel()

	spec := Spec{
		ID:     "mysql-dev",
		PeerID: "peer-db",
		Mode:   ModeLocalForward,
		Expose: Exposure{
			BindHost: "127.0.0.1",
			BindPort: 13306,
		},
		Target: Endpoint{
			Network: "tcp",
			Host:    "127.0.0.1",
			Port:    3306,
		},
	}

	if err := spec.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if got := spec.Expose.Address(); got != "127.0.0.1:13306" {
		t.Fatalf("Expose.Address() = %s, want 127.0.0.1:13306", got)
	}
	if got := spec.Target.Address(); got != "127.0.0.1:3306" {
		t.Fatalf("Target.Address() = %s, want 127.0.0.1:3306", got)
	}
}

func TestSpecValidateRejectsPublicBindByDefault(t *testing.T) {
	t.Parallel()

	spec := Spec{
		ID:     "mysql-public",
		PeerID: "peer-db",
		Mode:   ModeLocalForward,
		Expose: Exposure{
			BindHost: "0.0.0.0",
			BindPort: 13306,
		},
		Target: Endpoint{
			Network: "tcp",
			Host:    "127.0.0.1",
			Port:    3306,
		},
	}

	if err := spec.Validate(); err != ErrPublicBindRequiresOptIn {
		t.Fatalf("Validate() error = %v, want %v", err, ErrPublicBindRequiresOptIn)
	}
}

func TestSpecValidateRejectsUnsupportedTargetNetwork(t *testing.T) {
	t.Parallel()

	spec := Spec{
		ID:     "mysql-udp",
		PeerID: "peer-db",
		Mode:   ModeLocalForward,
		Expose: Exposure{
			BindHost: "127.0.0.1",
			BindPort: 13306,
		},
		Target: Endpoint{
			Network: "udp",
			Host:    "127.0.0.1",
			Port:    3306,
		},
	}

	if err := spec.Validate(); err == nil {
		t.Fatal("Validate() error = nil, want unsupported network failure")
	}
}

func TestSpecValidateAllowsPublicBindWithOptIn(t *testing.T) {
	t.Parallel()

	spec := Spec{
		ID:              "mysql-public",
		PeerID:          "peer-db",
		Mode:            ModeLocalForward,
		AllowPublicBind: true,
		Expose: Exposure{
			BindHost: "0.0.0.0",
			BindPort: 13306,
		},
		Target: Endpoint{
			Network: "tcp",
			Host:    "127.0.0.1",
			Port:    3306,
		},
	}

	if err := spec.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestSpecValidateRejectsMissingIdentityAndMode(t *testing.T) {
	t.Parallel()

	spec := Spec{}
	if err := spec.Validate(); err != ErrEmptyTunnelID {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyTunnelID)
	}

	spec.ID = "mysql-dev"
	if err := spec.Validate(); err != ErrEmptyPeerID {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyPeerID)
	}

	spec.PeerID = "peer-db"
	if err := spec.Validate(); err == nil {
		t.Fatal("Validate() error = nil, want unsupported mode failure")
	}
}

func TestEndpointValidateRejectsMissingHostAndPort(t *testing.T) {
	t.Parallel()

	endpoint := Endpoint{Network: "tcp"}
	if err := endpoint.Validate(); err != ErrEmptyHost {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyHost)
	}

	endpoint.Host = "127.0.0.1"
	if err := endpoint.Validate(); err != ErrZeroPort {
		t.Fatalf("Validate() error = %v, want %v", err, ErrZeroPort)
	}
}

func TestP2PProfileValidateAcceptsFixedPortProfile(t *testing.T) {
	t.Parallel()

	profile := P2PProfile{
		LocalPeerID:        "peer-a",
		RendezvousKey:      "peer-a:peer-b",
		UDPListenAddr:      "0.0.0.0:43100",
		DiscoveryWindow:    2 * time.Second,
		SignalTTL:          5 * time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   8,
		LocalCandidates:    []string{"10.0.0.12:43100"},
	}

	if err := profile.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	if got := profile.ListenPort(); got != 43100 {
		t.Fatalf("ListenPort() = %d, want 43100", got)
	}

	copied := profile.Copy()
	copied.LocalCandidates[0] = "127.0.0.1:9999"
	if profile.LocalCandidates[0] != "10.0.0.12:43100" {
		t.Fatalf("Copy() should not alias LocalCandidates, got %+v", profile.LocalCandidates)
	}
}

func TestP2PProfileValidateRejectsMissingFieldsAndDynamicPort(t *testing.T) {
	t.Parallel()

	profile := P2PProfile{}
	if err := profile.Validate(); !errors.Is(err, ErrEmptyP2PLocalPeerID) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyP2PLocalPeerID)
	}

	profile.LocalPeerID = "peer-a"
	if err := profile.Validate(); !errors.Is(err, ErrEmptyP2PRendezvousKey) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyP2PRendezvousKey)
	}

	profile.RendezvousKey = "peer-a:peer-b"
	profile.UDPListenAddr = "0.0.0.0:0"
	profile.DiscoveryWindow = time.Second
	profile.SignalTTL = time.Minute
	profile.SignalPollInterval = 100 * time.Millisecond
	profile.SignalFetchLimit = 4
	if err := profile.Validate(); !errors.Is(err, ErrDynamicP2PListenPort) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrDynamicP2PListenPort)
	}
}

func TestP2PProfileValidateRejectsInvalidTimingAndCandidates(t *testing.T) {
	t.Parallel()

	profile := P2PProfile{
		LocalPeerID:        "peer-a",
		RendezvousKey:      "peer-a:peer-b",
		UDPListenAddr:      "0.0.0.0:43100",
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: time.Millisecond,
		SignalFetchLimit:   1,
		LocalCandidates:    []string{"invalid"},
	}

	if err := profile.Validate(); !errors.Is(err, ErrInvalidP2PCandidateAddress) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidP2PCandidateAddress)
	}

	profile.LocalCandidates = nil
	profile.DiscoveryWindow = 0
	if err := profile.Validate(); !errors.Is(err, ErrInvalidP2PDiscoveryWindow) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidP2PDiscoveryWindow)
	}
}
