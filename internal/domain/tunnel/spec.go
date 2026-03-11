package tunnel

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

type Mode string

const (
	ModeLocalForward   Mode = "local_forward"
	ModeReverseForward Mode = "reverse_forward"
)

var (
	ErrEmptyTunnelID           = errors.New("tunnel id is required")
	ErrEmptyPeerID             = errors.New("peer id is required")
	ErrUnsupportedMode         = errors.New("unsupported tunnel mode")
	ErrUnsupportedNetwork      = errors.New("unsupported endpoint network")
	ErrEmptyHost               = errors.New("host is required")
	ErrZeroPort                = errors.New("port must be greater than zero")
	ErrPublicBindRequiresOptIn = errors.New("public bind requires explicit opt-in")

	ErrEmptyP2PLocalPeerID        = errors.New("p2p local peer id is required")
	ErrEmptyP2PRendezvousKey      = errors.New("p2p rendezvous key is required")
	ErrEmptyP2PListenAddr         = errors.New("p2p udp listen address is required")
	ErrInvalidP2PDiscoveryWindow  = errors.New("p2p discovery window must be greater than zero")
	ErrInvalidP2PSignalTTL        = errors.New("p2p signal ttl must be greater than zero")
	ErrInvalidP2PSignalPoll       = errors.New("p2p signal poll interval must be greater than zero")
	ErrInvalidP2PSignalFetch      = errors.New("p2p signal fetch limit must be greater than zero")
	ErrDynamicP2PListenPort       = errors.New("p2p profile requires a fixed udp listen port")
	ErrInvalidP2PCandidateAddress = errors.New("p2p candidate address must be a valid udp host:port")
)

type Endpoint struct {
	Network string
	Host    string
	Port    uint16
}

func (e Endpoint) Validate() error {
	switch e.Network {
	case "tcp":
	default:
		return fmt.Errorf("%w: %s", ErrUnsupportedNetwork, e.Network)
	}
	if e.Host == "" {
		return ErrEmptyHost
	}
	if e.Port == 0 {
		return ErrZeroPort
	}
	return nil
}

func (e Endpoint) Address() string {
	return net.JoinHostPort(e.Host, strconv.Itoa(int(e.Port)))
}

type Exposure struct {
	BindHost string
	BindPort uint16
}

type P2PProfile struct {
	LocalPeerID        string
	RendezvousKey      string
	UDPListenAddr      string
	DiscoveryWindow    time.Duration
	SignalTTL          time.Duration
	SignalPollInterval time.Duration
	SignalFetchLimit   int
	LocalCandidates    []string
}

func (e Exposure) Address() string {
	return net.JoinHostPort(e.BindHost, strconv.Itoa(int(e.BindPort)))
}

type Spec struct {
	ID              string
	PeerID          string
	Mode            Mode
	Expose          Exposure
	Target          Endpoint
	P2P             P2PProfile
	AllowPublicBind bool
}

func (s Spec) Validate() error {
	if s.ID == "" {
		return ErrEmptyTunnelID
	}
	if s.PeerID == "" {
		return ErrEmptyPeerID
	}
	switch s.Mode {
	case ModeLocalForward, ModeReverseForward:
	default:
		return fmt.Errorf("%w: %s", ErrUnsupportedMode, s.Mode)
	}
	if s.Expose.BindHost == "" {
		return ErrEmptyHost
	}
	if s.Expose.BindPort == 0 {
		return ErrZeroPort
	}
	if !isSafeBindHost(s.Expose.BindHost) && !s.AllowPublicBind {
		return ErrPublicBindRequiresOptIn
	}
	return s.Target.Validate()
}

func isSafeBindHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (p P2PProfile) Validate() error {
	if p.LocalPeerID == "" {
		return ErrEmptyP2PLocalPeerID
	}
	if p.RendezvousKey == "" {
		return ErrEmptyP2PRendezvousKey
	}
	if p.UDPListenAddr == "" {
		return ErrEmptyP2PListenAddr
	}
	if p.ListenPort() == 0 {
		return ErrDynamicP2PListenPort
	}
	if p.DiscoveryWindow <= 0 {
		return ErrInvalidP2PDiscoveryWindow
	}
	if p.SignalTTL <= 0 {
		return ErrInvalidP2PSignalTTL
	}
	if p.SignalPollInterval <= 0 {
		return ErrInvalidP2PSignalPoll
	}
	if p.SignalFetchLimit <= 0 {
		return ErrInvalidP2PSignalFetch
	}
	for _, raw := range p.LocalCandidates {
		if _, err := net.ResolveUDPAddr("udp", raw); err != nil {
			return ErrInvalidP2PCandidateAddress
		}
	}
	return nil
}

func (p P2PProfile) ListenPort() int {
	_, rawPort, err := net.SplitHostPort(p.UDPListenAddr)
	if err != nil {
		return 0
	}
	port, err := net.LookupPort("udp", rawPort)
	if err != nil || port == 0 {
		return 0
	}
	return port
}

func (p P2PProfile) Copy() P2PProfile {
	p.LocalCandidates = append([]string(nil), p.LocalCandidates...)
	return p
}
