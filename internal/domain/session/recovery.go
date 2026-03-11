package session

import "time"

type Route string

const (
	RouteP2P     Route = "p2p"
	RouteGateway Route = "gateway"
	RouteRelay   Route = "relay"
)

type State struct {
	SessionID     string
	PeerID        string
	LastRoute     Route
	LastKnownAddr string
	TimeoutAt     time.Time
}

type RecoveryResult struct {
	Strategy string
	Route    Route
	Detail   string
}
