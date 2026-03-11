package proxy

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"

	"GoLinkPlex/internal/domain/tunnel"
)

const (
	Version5 byte = 0x05

	MethodNoAuth       byte = 0x00
	MethodUserPass     byte = 0x02
	MethodNoAcceptable byte = 0xFF

	CommandConnect      byte = 0x01
	CommandBind         byte = 0x02
	CommandUDPAssociate byte = 0x03

	AddressIPv4   byte = 0x01
	AddressDomain byte = 0x03
	AddressIPv6   byte = 0x04

	ReplySucceeded           byte = 0x00
	ReplyGeneralFailure      byte = 0x01
	ReplyCommandNotSupported byte = 0x07
	ReplyAddressNotSupported byte = 0x08
)

var (
	ErrInvalidSocksVersion    = errors.New("invalid socks5 version")
	ErrNoAcceptableMethod     = errors.New("no acceptable socks5 auth method")
	ErrUnsupportedCommand     = errors.New("unsupported socks5 command")
	ErrUnsupportedAddressType = errors.New("unsupported socks5 address type")
)

type Request struct {
	Command byte
	Host    string
	Port    uint16
}

func ReadClientMethods(r io.Reader) ([]byte, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	if header[0] != Version5 {
		return nil, ErrInvalidSocksVersion
	}

	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(r, methods); err != nil {
		return nil, err
	}
	return methods, nil
}

func SelectAuthMethod(spec Socks5Spec, methods []byte) (byte, error) {
	if spec.EnableNoAuth {
		for _, method := range methods {
			if method == MethodNoAuth {
				return MethodNoAuth, nil
			}
		}
	}
	return MethodNoAcceptable, ErrNoAcceptableMethod
}

func WriteMethodSelection(w io.Writer, method byte) error {
	_, err := w.Write([]byte{Version5, method})
	return err
}

func ReadRequest(r io.Reader) (Request, error) {
	var req Request

	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return req, err
	}
	if header[0] != Version5 {
		return req, ErrInvalidSocksVersion
	}

	req.Command = header[1]
	if req.Command != CommandConnect {
		return req, ErrUnsupportedCommand
	}

	host, err := readAddress(r, header[3])
	if err != nil {
		return req, err
	}
	portBuf := make([]byte, 2)
	if _, err := io.ReadFull(r, portBuf); err != nil {
		return req, err
	}

	req.Host = host
	req.Port = binary.BigEndian.Uint16(portBuf)
	return req, nil
}

func WriteReply(w io.Writer, reply byte, bindAddr net.Addr) error {
	hostBytes := net.IPv4zero.To4()
	addressType := AddressIPv4
	port := 0

	if tcpAddr, ok := bindAddr.(*net.TCPAddr); ok {
		port = tcpAddr.Port
		if ip4 := tcpAddr.IP.To4(); ip4 != nil {
			hostBytes = ip4
			addressType = AddressIPv4
		} else if ip16 := tcpAddr.IP.To16(); ip16 != nil {
			hostBytes = ip16
			addressType = AddressIPv6
		}
	}

	payload := make([]byte, 0, 4+len(hostBytes)+2)
	payload = append(payload, Version5, reply, 0x00, addressType)
	payload = append(payload, hostBytes...)

	portBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(portBuf, uint16(port))
	payload = append(payload, portBuf...)

	_, err := w.Write(payload)
	return err
}

func BuildConnectTunnelSpec(spec Socks5Spec, req Request) tunnel.Spec {
	return tunnel.Spec{
		ID:     fmt.Sprintf("%s:%s:%d", spec.ID, req.Host, req.Port),
		PeerID: spec.PeerID,
		Mode:   tunnel.ModeLocalForward,
		Expose: tunnel.Exposure{
			BindHost: spec.BindHost,
			BindPort: spec.BindPort,
		},
		Target: tunnel.Endpoint{
			Network: "tcp",
			Host:    req.Host,
			Port:    req.Port,
		},
		P2P:             spec.P2P.Copy(),
		AllowPublicBind: spec.AllowPublicBind,
	}
}

func readAddress(r io.Reader, addressType byte) (string, error) {
	switch addressType {
	case AddressIPv4:
		buf := make([]byte, 4)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return net.IP(buf).String(), nil
	case AddressIPv6:
		buf := make([]byte, 16)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return net.IP(buf).String(), nil
	case AddressDomain:
		var size [1]byte
		if _, err := io.ReadFull(r, size[:]); err != nil {
			return "", err
		}
		buf := make([]byte, int(size[0]))
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return string(buf), nil
	default:
		return "", ErrUnsupportedAddressType
	}
}
