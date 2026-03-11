package p2p

import (
	"net"
	"sync"

	domainp2p "GoLinkPlex/internal/domain/p2p"
)

type EstablishedPath struct {
	conn      net.PacketConn
	remote    *net.UDPAddr
	result    domainp2p.ConnectResult
	closeOnce sync.Once
}

func NewEstablishedPath(conn net.PacketConn, remote *net.UDPAddr, result domainp2p.ConnectResult) *EstablishedPath {
	return &EstablishedPath{
		conn:   conn,
		remote: remote,
		result: result,
	}
}

func (p *EstablishedPath) Conn() net.PacketConn {
	return p.conn
}

func (p *EstablishedPath) RemoteAddr() *net.UDPAddr {
	return p.remote
}

func (p *EstablishedPath) Result() domainp2p.ConnectResult {
	return p.result
}

func (p *EstablishedPath) Close() error {
	if p == nil || p.conn == nil {
		return nil
	}
	var err error
	p.closeOnce.Do(func() {
		err = p.conn.Close()
	})
	return err
}
