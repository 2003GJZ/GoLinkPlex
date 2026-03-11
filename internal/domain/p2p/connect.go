package p2p

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

var (
	ErrEmptyLocalPeerID        = errors.New("local peer id is required")
	ErrEmptyRemotePeerID       = errors.New("remote peer id is required")
	ErrEmptyRendezvousKey      = errors.New("p2p rendezvous key is required")
	ErrInvalidDiscoveryWindow  = errors.New("discovery window must be greater than zero")
	ErrInvalidSignalTTL        = errors.New("signal ttl must be greater than zero")
	ErrInvalidSignalPoll       = errors.New("signal poll interval must be greater than zero")
	ErrInvalidSignalFetch      = errors.New("signal fetch limit must be greater than zero")
	ErrDynamicListenPort       = errors.New("p2p connect orchestration requires a fixed udp listen port")
	ErrInvalidCandidateAddress = errors.New("candidate address must be a valid udp host:port")
)

type ConnectSpec struct {
	LocalPeerID        string
	RemotePeerID       string
	RendezvousKey      string
	PunchConfig        PunchConfig
	DiscoveryWindow    time.Duration
	SignalTTL          time.Duration
	SignalPollInterval time.Duration
	SignalFetchLimit   int
	LocalCandidates    []string
}

func (s ConnectSpec) Validate() error {
	if s.LocalPeerID == "" {
		return ErrEmptyLocalPeerID
	}
	if s.RemotePeerID == "" {
		return ErrEmptyRemotePeerID
	}
	if s.RendezvousKey == "" {
		return ErrEmptyRendezvousKey
	}
	if err := s.PunchConfig.Validate(); err != nil {
		return err
	}
	if _, err := s.ListenPort(); err != nil {
		return err
	}
	if s.DiscoveryWindow <= 0 {
		return ErrInvalidDiscoveryWindow
	}
	if s.SignalTTL <= 0 {
		return ErrInvalidSignalTTL
	}
	if s.SignalPollInterval <= 0 {
		return ErrInvalidSignalPoll
	}
	if s.SignalFetchLimit <= 0 {
		return ErrInvalidSignalFetch
	}
	return nil
}

func (s ConnectSpec) ListenPort() (int, error) {
	_, rawPort, err := net.SplitHostPort(s.PunchConfig.LocalListenAddr)
	if err != nil {
		return 0, fmt.Errorf("split udp listen addr: %w", err)
	}
	port, err := net.LookupPort("udp", rawPort)
	if err != nil {
		return 0, fmt.Errorf("resolve udp listen port: %w", err)
	}
	if port == 0 {
		return 0, ErrDynamicListenPort
	}
	return port, nil
}

func (s ConnectSpec) Advertisement(now time.Time) CandidateAdvertisement {
	candidates := append([]string(nil), s.LocalCandidates...)
	return CandidateAdvertisement{
		Candidates:  candidates,
		PublishedAt: now.UTC(),
	}
}

type ConnectResult struct {
	PunchResult        PunchResult
	DiscoveredPeers    int
	SignaledCandidates int
	CandidatesTried    int
}

type CandidateAdvertisement struct {
	Candidates  []string  `json:"candidates"`
	PublishedAt time.Time `json:"published_at"`
}

func (a CandidateAdvertisement) Marshal() (string, error) {
	body, err := json.Marshal(a)
	if err != nil {
		return "", fmt.Errorf("marshal candidate advertisement: %w", err)
	}
	return string(body), nil
}

func ParseCandidateAdvertisement(body string) (CandidateAdvertisement, error) {
	var advertisement CandidateAdvertisement
	if err := json.Unmarshal([]byte(body), &advertisement); err != nil {
		return CandidateAdvertisement{}, fmt.Errorf("decode candidate advertisement: %w", err)
	}
	return advertisement, nil
}

func (a CandidateAdvertisement) ResolveCandidates() ([]Candidate, error) {
	candidates := make([]Candidate, 0, len(a.Candidates))
	for _, raw := range a.Candidates {
		addr, err := net.ResolveUDPAddr("udp", raw)
		if err != nil {
			return nil, ErrInvalidCandidateAddress
		}
		candidates = append(candidates, Candidate{Addr: addr})
	}
	return candidates, nil
}
