package proxy

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"

	"GoLinkPlex/internal/domain/tunnel"
)

func TestReadClientMethodsAndSelectNoAuth(t *testing.T) {
	t.Parallel()

	methods, err := ReadClientMethods(bytes.NewReader([]byte{Version5, 2, MethodUserPass, MethodNoAuth}))
	if err != nil {
		t.Fatalf("ReadClientMethods() error = %v", err)
	}

	method, err := SelectAuthMethod(Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-a",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}, methods)
	if err != nil {
		t.Fatalf("SelectAuthMethod() error = %v", err)
	}
	if method != MethodNoAuth {
		t.Fatalf("SelectAuthMethod() = %d, want %d", method, MethodNoAuth)
	}
}

func TestReadRequestParsesDomainConnect(t *testing.T) {
	t.Parallel()

	payload := []byte{
		Version5, CommandConnect, 0x00, AddressDomain,
		0x0b,
		'e', 'x', 'a', 'm', 'p', 'l', 'e', '.', 'c', 'o', 'm',
		0x01, 0xbb,
	}

	req, err := ReadRequest(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("ReadRequest() error = %v", err)
	}
	if req.Host != "example.com" || req.Port != 443 {
		t.Fatalf("ReadRequest() = %+v, want example.com:443", req)
	}
}

func TestReadRequestRejectsUnsupportedCommand(t *testing.T) {
	t.Parallel()

	_, err := ReadRequest(bytes.NewReader([]byte{Version5, CommandBind, 0x00, AddressIPv4}))
	if err != ErrUnsupportedCommand {
		t.Fatalf("ReadRequest() error = %v, want %v", err, ErrUnsupportedCommand)
	}
}

func TestReadClientMethodsRejectsInvalidVersion(t *testing.T) {
	t.Parallel()

	_, err := ReadClientMethods(bytes.NewReader([]byte{0x04, 1, MethodNoAuth}))
	if err != ErrInvalidSocksVersion {
		t.Fatalf("ReadClientMethods() error = %v, want %v", err, ErrInvalidSocksVersion)
	}
}

func TestSelectAuthMethodRejectsUnsupportedMethods(t *testing.T) {
	t.Parallel()

	_, err := SelectAuthMethod(Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-a",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}, []byte{MethodUserPass})
	if err != ErrNoAcceptableMethod {
		t.Fatalf("SelectAuthMethod() error = %v, want %v", err, ErrNoAcceptableMethod)
	}
}

func TestWriteMethodSelectionWritesVersionAndMethod(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := WriteMethodSelection(&buf, MethodNoAuth); err != nil {
		t.Fatalf("WriteMethodSelection() error = %v", err)
	}
	if got := buf.Bytes(); !bytes.Equal(got, []byte{Version5, MethodNoAuth}) {
		t.Fatalf("WriteMethodSelection() = %v, want [5 0]", got)
	}
}

func TestReadRequestRejectsUnsupportedAddressType(t *testing.T) {
	t.Parallel()

	_, err := ReadRequest(bytes.NewReader([]byte{Version5, CommandConnect, 0x00, 0x09}))
	if err != ErrUnsupportedAddressType {
		t.Fatalf("ReadRequest() error = %v, want %v", err, ErrUnsupportedAddressType)
	}
}

func TestReadRequestParsesIPv4AndIPv6(t *testing.T) {
	t.Parallel()

	ipv4Req, err := ReadRequest(bytes.NewReader([]byte{
		Version5, CommandConnect, 0x00, AddressIPv4,
		127, 0, 0, 1,
		0x00, 0x50,
	}))
	if err != nil {
		t.Fatalf("ReadRequest(ipv4) error = %v", err)
	}
	if ipv4Req.Host != "127.0.0.1" || ipv4Req.Port != 80 {
		t.Fatalf("ReadRequest(ipv4) = %+v", ipv4Req)
	}

	ipv6Req, err := ReadRequest(bytes.NewReader(append(
		[]byte{Version5, CommandConnect, 0x00, AddressIPv6},
		append(net.ParseIP("2001:db8::1").To16(), 0x01, 0xbb)...,
	)))
	if err != nil {
		t.Fatalf("ReadRequest(ipv6) error = %v", err)
	}
	if ipv6Req.Port != 443 {
		t.Fatalf("ReadRequest(ipv6) port = %d, want 443", ipv6Req.Port)
	}
}

func TestWriteReplyWritesFallbackIPv4ZeroAddress(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := WriteReply(&buf, ReplySucceeded, nil); err != nil {
		t.Fatalf("WriteReply() error = %v", err)
	}
	if got := buf.Bytes(); len(got) != 10 || got[0] != Version5 || got[1] != ReplySucceeded || got[3] != AddressIPv4 {
		t.Fatalf("WriteReply() = %v, want SOCKS5 IPv4 fallback reply", got)
	}
}

func TestWriteReplyWritesIPv6BindAddress(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	addr := &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 8443}
	if err := WriteReply(&buf, ReplySucceeded, addr); err != nil {
		t.Fatalf("WriteReply() error = %v", err)
	}
	got := buf.Bytes()
	if len(got) != 22 || got[3] != AddressIPv6 {
		t.Fatalf("WriteReply() = %v, want IPv6 reply", got)
	}
}

func TestReadRequestPropagatesShortRead(t *testing.T) {
	t.Parallel()

	_, err := ReadRequest(bytes.NewReader([]byte{Version5}))
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("ReadRequest() error = %v, want %v", err, io.ErrUnexpectedEOF)
	}
}

func TestBuildConnectTunnelSpecMapsProxyRequest(t *testing.T) {
	t.Parallel()

	spec := Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
		P2P: tunnel.P2PProfile{
			LocalPeerID:        "peer-a",
			RendezvousKey:      "peer-a:peer-db",
			UDPListenAddr:      "0.0.0.0:43100",
			DiscoveryWindow:    2,
			SignalTTL:          3,
			SignalPollInterval: 4,
			SignalFetchLimit:   5,
			LocalCandidates:    []string{"10.0.0.12:43100"},
		},
	}
	tunnelSpec := BuildConnectTunnelSpec(spec, Request{
		Command: CommandConnect,
		Host:    "db.internal",
		Port:    3306,
	})

	if tunnelSpec.PeerID != "peer-db" || tunnelSpec.Target.Host != "db.internal" || tunnelSpec.Target.Port != 3306 {
		t.Fatalf("BuildConnectTunnelSpec() = %+v", tunnelSpec)
	}
	if tunnelSpec.P2P.LocalPeerID != "peer-a" || tunnelSpec.P2P.RendezvousKey != "peer-a:peer-db" {
		t.Fatalf("BuildConnectTunnelSpec() p2p = %+v", tunnelSpec.P2P)
	}
	tunnelSpec.P2P.LocalCandidates[0] = "127.0.0.1:9999"
	if spec.P2P.LocalCandidates[0] != "10.0.0.12:43100" {
		t.Fatalf("BuildConnectTunnelSpec() should copy p2p candidates, got %+v", spec.P2P.LocalCandidates)
	}
}
