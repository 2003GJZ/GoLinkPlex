package proxy

import (
	"errors"
	"net"
	"strconv"

	"GoLinkPlex/internal/domain/tunnel"
)

var (
	ErrEmptyProxyID                 = errors.New("proxy id is required")
	ErrEmptyPeerID                  = errors.New("proxy peer id is required")
	ErrEmptyBindHost                = errors.New("proxy bind host is required")
	ErrZeroBindPort                 = errors.New("proxy bind port must be greater than zero")
	ErrPublicProxyBindRequiresOptIn = errors.New("public proxy bind requires explicit opt-in")
	ErrNoSupportedAuthMethod        = errors.New("at least one supported auth method must be enabled")
	ErrUserPassNotSupported         = errors.New("username/password auth is not supported in phase one")
	ErrUDPAssociateNotSupported     = errors.New("udp associate is not supported in phase one")
)

type Socks5Spec struct {
	ID                 string
	PeerID             string
	BindHost           string
	BindPort           uint16
	AllowPublicBind    bool
	EnableNoAuth       bool
	EnableUserPass     bool
	EnableUDPAssociate bool
	P2P                tunnel.P2PProfile
}

func (s Socks5Spec) Validate() error {
	if s.ID == "" {
		return ErrEmptyProxyID
	}
	if s.PeerID == "" {
		return ErrEmptyPeerID
	}
	if s.BindHost == "" {
		return ErrEmptyBindHost
	}
	if s.BindPort == 0 {
		return ErrZeroBindPort
	}
	if !isSafeProxyBindHost(s.BindHost) && !s.AllowPublicBind {
		return ErrPublicProxyBindRequiresOptIn
	}
	if !s.EnableNoAuth && !s.EnableUserPass {
		return ErrNoSupportedAuthMethod
	}
	if s.EnableUserPass {
		return ErrUserPassNotSupported
	}
	if s.EnableUDPAssociate {
		return ErrUDPAssociateNotSupported
	}
	return nil
}

func (s Socks5Spec) Address() string {
	return net.JoinHostPort(s.BindHost, strconv.Itoa(int(s.BindPort)))
}

func isSafeProxyBindHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
