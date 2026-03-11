package port

import (
	"context"
	"net"

	domainp2p "GoLinkPlex/internal/domain/p2p"
)

type HolePuncher interface {
	Punch(ctx context.Context, cfg domainp2p.PunchConfig, candidates []domainp2p.Candidate) (domainp2p.PunchResult, error)
}

type ReusableHolePuncher interface {
	PunchPath(ctx context.Context, cfg domainp2p.PunchConfig, candidates []domainp2p.Candidate) (net.PacketConn, *net.UDPAddr, domainp2p.PunchResult, error)
}
