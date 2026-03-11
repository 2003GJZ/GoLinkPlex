package p2p

import (
	"errors"
	"testing"
	"time"
)

func TestConnectSpecValidateAcceptsFixedPunchPort(t *testing.T) {
	t.Parallel()

	spec := ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 3, ProbeInterval: 150 * time.Millisecond},
		DiscoveryWindow:    2 * time.Second,
		SignalTTL:          5 * time.Minute,
		SignalPollInterval: 200 * time.Millisecond,
		SignalFetchLimit:   8,
		LocalCandidates:    []string{"10.0.0.12:43100"},
	}

	if err := spec.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	port, err := spec.ListenPort()
	if err != nil {
		t.Fatalf("ListenPort() error = %v", err)
	}
	if port != 43100 {
		t.Fatalf("ListenPort() = %d, want 43100", port)
	}
}

func TestConnectSpecValidateRejectsDynamicPunchPort(t *testing.T) {
	t.Parallel()

	spec := ConnectSpec{
		LocalPeerID:        "peer-a",
		RemotePeerID:       "peer-b",
		RendezvousKey:      "peer-a:peer-b",
		PunchConfig:        PunchConfig{LocalListenAddr: "0.0.0.0:0", Attempts: 1, ProbeInterval: 50 * time.Millisecond},
		DiscoveryWindow:    time.Second,
		SignalTTL:          time.Minute,
		SignalPollInterval: 100 * time.Millisecond,
		SignalFetchLimit:   4,
	}

	if err := spec.Validate(); !errors.Is(err, ErrDynamicListenPort) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrDynamicListenPort)
	}
}

func TestConnectSpecValidateRejectsMissingFieldsAndLimits(t *testing.T) {
	t.Parallel()

	spec := ConnectSpec{}
	if err := spec.Validate(); !errors.Is(err, ErrEmptyLocalPeerID) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyLocalPeerID)
	}

	spec.LocalPeerID = "peer-a"
	if err := spec.Validate(); !errors.Is(err, ErrEmptyRemotePeerID) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyRemotePeerID)
	}

	spec.RemotePeerID = "peer-b"
	if err := spec.Validate(); !errors.Is(err, ErrEmptyRendezvousKey) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyRendezvousKey)
	}

	spec.RendezvousKey = "peer-a:peer-b"
	if err := spec.Validate(); !errors.Is(err, ErrInvalidAttempts) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidAttempts)
	}

	spec.PunchConfig = PunchConfig{LocalListenAddr: "0.0.0.0:43100", Attempts: 1, ProbeInterval: 50 * time.Millisecond}
	if err := spec.Validate(); !errors.Is(err, ErrInvalidDiscoveryWindow) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidDiscoveryWindow)
	}

	spec.DiscoveryWindow = time.Second
	if err := spec.Validate(); !errors.Is(err, ErrInvalidSignalTTL) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidSignalTTL)
	}

	spec.SignalTTL = time.Minute
	if err := spec.Validate(); !errors.Is(err, ErrInvalidSignalPoll) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidSignalPoll)
	}

	spec.SignalPollInterval = 100 * time.Millisecond
	if err := spec.Validate(); !errors.Is(err, ErrInvalidSignalFetch) {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidSignalFetch)
	}
}

func TestCandidateAdvertisementRoundTrip(t *testing.T) {
	t.Parallel()

	advertisement := CandidateAdvertisement{
		Candidates:  []string{"198.51.100.10:43100", "203.0.113.20:43101"},
		PublishedAt: time.Date(2026, 3, 12, 10, 0, 0, 0, time.UTC),
	}

	body, err := advertisement.Marshal()
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	decoded, err := ParseCandidateAdvertisement(body)
	if err != nil {
		t.Fatalf("ParseCandidateAdvertisement() error = %v", err)
	}
	if len(decoded.Candidates) != 2 {
		t.Fatalf("decoded candidates = %+v", decoded.Candidates)
	}

	candidates, err := decoded.ResolveCandidates()
	if err != nil {
		t.Fatalf("ResolveCandidates() error = %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("ResolveCandidates() len = %d, want 2", len(candidates))
	}
}

func TestCandidateAdvertisementRejectsInvalidAddress(t *testing.T) {
	t.Parallel()

	decoded, err := ParseCandidateAdvertisement(`{"candidates":["bad-address"],"published_at":"2026-03-12T10:00:00Z"}`)
	if err != nil {
		t.Fatalf("ParseCandidateAdvertisement() error = %v", err)
	}

	if _, err := decoded.ResolveCandidates(); !errors.Is(err, ErrInvalidCandidateAddress) {
		t.Fatalf("ResolveCandidates() error = %v, want %v", err, ErrInvalidCandidateAddress)
	}
}

func TestConnectSpecAdvertisementCopiesCandidates(t *testing.T) {
	t.Parallel()

	spec := ConnectSpec{
		LocalCandidates: []string{"10.0.0.12:43100"},
	}
	advertisement := spec.Advertisement(time.Date(2026, 3, 12, 10, 0, 0, 0, time.UTC))
	spec.LocalCandidates[0] = "mutated"

	if advertisement.Candidates[0] != "10.0.0.12:43100" {
		t.Fatalf("Advertisement() candidates = %+v", advertisement.Candidates)
	}
}

func TestParseCandidateAdvertisementRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	if _, err := ParseCandidateAdvertisement("{"); err == nil {
		t.Fatal("ParseCandidateAdvertisement() error = nil, want invalid json")
	}
}
