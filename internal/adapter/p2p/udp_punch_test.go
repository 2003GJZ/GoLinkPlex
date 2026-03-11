package p2p

import (
	"context"
	"net"
	"testing"
	"time"

	domainp2p "GoLinkPlex/internal/domain/p2p"
)

func TestUDPHolePuncherPunchReceivesProbeResponse(t *testing.T) {
	t.Parallel()

	remote, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket() error = %v", err)
	}
	defer remote.Close()

	go func() {
		buf := make([]byte, 1024)
		n, addr, err := remote.ReadFrom(buf)
		if err != nil {
			return
		}
		_, _ = remote.WriteTo(buf[:n], addr)
	}()

	puncher := NewUDPHolePuncher()
	result, err := puncher.Punch(context.Background(), domainp2p.PunchConfig{
		LocalListenAddr: "127.0.0.1:0",
		Attempts:        3,
		ProbeInterval:   100 * time.Millisecond,
		Payload:         []byte("probe"),
	}, []domainp2p.Candidate{{Addr: remote.LocalAddr().(*net.UDPAddr)}})
	if err != nil {
		t.Fatalf("Punch() error = %v", err)
	}
	if result.RemoteAddr == "" || result.LocalAddr == "" {
		t.Fatalf("Punch() result = %+v", result)
	}
}

func TestUDPHolePuncherRejectsEmptyCandidates(t *testing.T) {
	t.Parallel()

	puncher := NewUDPHolePuncher()
	_, err := puncher.Punch(context.Background(), domainp2p.PunchConfig{
		LocalListenAddr: "127.0.0.1:0",
		Attempts:        1,
		ProbeInterval:   10 * time.Millisecond,
	}, nil)
	if err != domainp2p.ErrNoCandidates {
		t.Fatalf("Punch() error = %v, want %v", err, domainp2p.ErrNoCandidates)
	}
}

func TestUDPHolePuncherRejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	puncher := NewUDPHolePuncher()
	_, err := puncher.Punch(context.Background(), domainp2p.PunchConfig{}, []domainp2p.Candidate{
		{Addr: &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345}},
	})
	if err != domainp2p.ErrInvalidAttempts {
		t.Fatalf("Punch() error = %v, want %v", err, domainp2p.ErrInvalidAttempts)
	}
}

func TestUDPHolePuncherReturnsContextDeadlineWhenNoResponse(t *testing.T) {
	t.Parallel()

	addr, err := net.ResolveUDPAddr("udp", "127.0.0.1:6553")
	if err != nil {
		t.Fatalf("ResolveUDPAddr() error = %v", err)
	}

	puncher := NewUDPHolePuncher()
	_, err = puncher.Punch(context.Background(), domainp2p.PunchConfig{
		LocalListenAddr: "127.0.0.1:0",
		Attempts:        1,
		ProbeInterval:   20 * time.Millisecond,
	}, []domainp2p.Candidate{{Addr: addr}})
	if err != context.DeadlineExceeded {
		t.Fatalf("Punch() error = %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestUDPHolePuncherPunchPathKeepsPacketConnOpen(t *testing.T) {
	t.Parallel()

	remote, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket() error = %v", err)
	}
	defer remote.Close()

	go func() {
		buf := make([]byte, 1024)
		n, addr, err := remote.ReadFrom(buf)
		if err != nil {
			return
		}
		_, _ = remote.WriteTo(buf[:n], addr)
	}()

	puncher := NewUDPHolePuncher()
	conn, addr, result, err := puncher.PunchPath(context.Background(), domainp2p.PunchConfig{
		LocalListenAddr: "127.0.0.1:0",
		Attempts:        3,
		ProbeInterval:   100 * time.Millisecond,
		Payload:         []byte("probe"),
	}, []domainp2p.Candidate{{Addr: remote.LocalAddr().(*net.UDPAddr)}})
	if err != nil {
		t.Fatalf("PunchPath() error = %v", err)
	}
	defer conn.Close()

	if addr.String() != remote.LocalAddr().String() {
		t.Fatalf("remote addr = %s, want %s", addr, remote.LocalAddr())
	}
	if result.LocalAddr == "" || result.RemoteAddr == "" {
		t.Fatalf("PunchPath() result = %+v", result)
	}
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("SetDeadline() error = %v", err)
	}
}
