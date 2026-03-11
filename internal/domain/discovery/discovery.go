package discovery

import (
	"crypto/sha1"
	"encoding/hex"
	"net"
	"strconv"
)

type Peer struct {
	IP     net.IP
	Port   int
	Source string
}

func (p Peer) Address() string {
	return net.JoinHostPort(p.IP.String(), strconv.Itoa(p.Port))
}

func RendezvousInfoHash(key string) [20]byte {
	return sha1.Sum([]byte("golinkplex:" + key))
}

func RendezvousID(key string) string {
	sum := RendezvousInfoHash(key)
	return hex.EncodeToString(sum[:])
}
