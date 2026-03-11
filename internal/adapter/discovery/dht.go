package discovery

import (
	"context"
	"fmt"
	"net"

	"github.com/anacrolix/dht"

	domaindiscovery "GoLinkPlex/internal/domain/discovery"
)

type DHTConfig struct {
	ListenAddr    string
	StartingNodes dht.StartingNodesGetter
	NoSecurity    bool
	PublicIP      net.IP
}

type DHTPeerDiscovery struct {
	server *dht.Server
	conn   net.PacketConn
}

func NewDHTPeerDiscovery(cfg DHTConfig) (*DHTPeerDiscovery, error) {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":0"
	}

	conn, err := net.ListenPacket("udp", cfg.ListenAddr)
	if err != nil {
		return nil, fmt.Errorf("listen dht udp socket: %w", err)
	}

	server, err := dht.NewServer(&dht.ServerConfig{
		Conn:          conn,
		StartingNodes: cfg.StartingNodes,
		NoSecurity:    cfg.NoSecurity,
		PublicIP:      cfg.PublicIP,
	})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("create dht server: %w", err)
	}

	return &DHTPeerDiscovery{
		server: server,
		conn:   conn,
	}, nil
}

func (d *DHTPeerDiscovery) Bootstrap(ctx context.Context) error {
	return awaitBootstrap(ctx, func() error {
		_, err := d.server.Bootstrap()
		return err
	})
}

func (d *DHTPeerDiscovery) Announce(ctx context.Context, rendezvousKey string, port int) (<-chan domaindiscovery.Peer, error) {
	infoHash := domaindiscovery.RendezvousInfoHash(rendezvousKey)
	announce, err := d.server.Announce(infoHash, port, true)
	if err != nil {
		return nil, fmt.Errorf("announce dht rendezvous %s: %w", domaindiscovery.RendezvousID(rendezvousKey), err)
	}
	return streamPeerValues(ctx, announce.Peers, announce.Close), nil
}

func (d *DHTPeerDiscovery) Close() error {
	d.server.Close()
	return d.conn.Close()
}

func flattenPeers(values dht.PeersValues) []domaindiscovery.Peer {
	peers := make([]domaindiscovery.Peer, 0, len(values.Peers))
	for _, peer := range values.Peers {
		peers = append(peers, domaindiscovery.Peer{
			IP:     peer.IP,
			Port:   peer.Port,
			Source: values.Addr.String(),
		})
	}
	return peers
}

func awaitBootstrap(ctx context.Context, bootstrap func() error) error {
	done := make(chan error, 1)
	go func() {
		done <- bootstrap()
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		if err != nil {
			return fmt.Errorf("bootstrap dht discovery: %w", err)
		}
		return nil
	}
}

func streamPeerValues(ctx context.Context, in <-chan dht.PeersValues, closeFn func()) <-chan domaindiscovery.Peer {
	out := make(chan domaindiscovery.Peer, 32)
	go func() {
		defer close(out)
		defer closeFn()

		for {
			select {
			case <-ctx.Done():
				return
			case values, ok := <-in:
				if !ok {
					return
				}
				for _, peer := range flattenPeers(values) {
					select {
					case out <- peer:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
	return out
}
