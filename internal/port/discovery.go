package port

import (
	"context"

	domaindiscovery "GoLinkPlex/internal/domain/discovery"
)

type PeerDiscovery interface {
	Bootstrap(ctx context.Context) error
	Announce(ctx context.Context, rendezvousKey string, port int) (<-chan domaindiscovery.Peer, error)
	Close() error
}
