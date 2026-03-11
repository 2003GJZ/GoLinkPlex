package p2p

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	domainp2p "GoLinkPlex/internal/domain/p2p"
)

type UDPHolePuncher struct{}

func NewUDPHolePuncher() UDPHolePuncher {
	return UDPHolePuncher{}
}

func (UDPHolePuncher) Punch(ctx context.Context, cfg domainp2p.PunchConfig, candidates []domainp2p.Candidate) (domainp2p.PunchResult, error) {
	conn, _, result, err := UDPHolePuncher{}.PunchPath(ctx, cfg, candidates)
	if conn != nil {
		_ = conn.Close()
	}
	return result, err
}

func (UDPHolePuncher) PunchPath(ctx context.Context, cfg domainp2p.PunchConfig, candidates []domainp2p.Candidate) (net.PacketConn, *net.UDPAddr, domainp2p.PunchResult, error) {
	if err := cfg.Validate(); err != nil {
		return nil, nil, domainp2p.PunchResult{}, err
	}
	if len(candidates) == 0 {
		return nil, nil, domainp2p.PunchResult{}, domainp2p.ErrNoCandidates
	}

	conn, err := net.ListenPacket("udp", cfg.LocalListenAddr)
	if err != nil {
		return nil, nil, domainp2p.PunchResult{}, fmt.Errorf("listen udp punch socket: %w", err)
	}

	if len(cfg.Payload) == 0 {
		cfg.Payload = []byte("golinkplex-punch")
	}
	localAddr := conn.LocalAddr().String()

	start := time.Now()
	for attempt := 0; attempt < cfg.Attempts; attempt++ {
		for _, candidate := range candidates {
			if _, err := conn.WriteTo(cfg.Payload, candidate.Addr); err != nil {
				continue
			}
		}

		_ = conn.SetReadDeadline(time.Now().Add(cfg.ProbeInterval))
		buf := make([]byte, 2048)
		n, addr, err := conn.ReadFrom(buf)
		if err == nil && n > 0 {
			udpAddr, ok := addr.(*net.UDPAddr)
			if !ok {
				_ = conn.Close()
				return nil, nil, domainp2p.PunchResult{}, fmt.Errorf("punch response addr %T is not udp", addr)
			}
			return conn, udpAddr, domainp2p.PunchResult{
				LocalAddr:  localAddr,
				RemoteAddr: addr.String(),
				RTT:        time.Since(start),
			}, nil
		}
		if ctx.Err() != nil {
			_ = conn.Close()
			return nil, nil, domainp2p.PunchResult{}, ctx.Err()
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			continue
		}
	}

	_ = conn.Close()
	return nil, nil, domainp2p.PunchResult{}, context.DeadlineExceeded
}
