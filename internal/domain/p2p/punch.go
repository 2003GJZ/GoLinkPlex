package p2p

import (
	"errors"
	"net"
	"time"
)

var (
	ErrNoCandidates       = errors.New("at least one remote candidate is required")
	ErrInvalidAttempts    = errors.New("attempts must be greater than zero")
	ErrInvalidProbeWindow = errors.New("probe interval must be greater than zero")
)

type PunchConfig struct {
	LocalListenAddr string
	Attempts        int
	ProbeInterval   time.Duration
	Payload         []byte
}

func (c PunchConfig) Validate() error {
	if c.Attempts <= 0 {
		return ErrInvalidAttempts
	}
	if c.ProbeInterval <= 0 {
		return ErrInvalidProbeWindow
	}
	return nil
}

type PunchResult struct {
	LocalAddr  string
	RemoteAddr string
	RTT        time.Duration
}

type Candidate struct {
	Addr *net.UDPAddr
}
