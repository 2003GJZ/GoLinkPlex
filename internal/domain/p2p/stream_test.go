package p2p

import (
	"testing"

	"GoLinkPlex/internal/domain/transport"
)

func TestMarshalAndParseControlFrameRoundTrip(t *testing.T) {
	t.Parallel()

	frame, err := MarshalControlFrame(ControlFrame{
		Opcode: OpcodeOpen,
		Body: OpenPayload{
			Network: "tcp",
			Host:    "127.0.0.1",
			Port:    3306,
		},
	})
	if err != nil {
		t.Fatalf("MarshalControlFrame() error = %v", err)
	}

	decoded, err := ParseControlFrame(frame)
	if err != nil {
		t.Fatalf("ParseControlFrame() error = %v", err)
	}
	if decoded.Opcode != OpcodeOpen {
		t.Fatalf("Opcode = %d, want %d", decoded.Opcode, OpcodeOpen)
	}

	var payload OpenPayload
	if err := decoded.DecodeBody(&payload); err != nil {
		t.Fatalf("DecodeBody() error = %v", err)
	}
	if payload.Host != "127.0.0.1" || payload.Port != 3306 || payload.Network != "tcp" {
		t.Fatalf("decoded payload = %+v", payload)
	}
}

func TestParseControlFrameRejectsInvalidPayload(t *testing.T) {
	t.Parallel()

	if _, err := ParseControlFrame(nil); err != ErrEmptyControlFrame {
		t.Fatalf("ParseControlFrame() error = %v, want %v", err, ErrEmptyControlFrame)
	}

	if _, err := ParseControlFrame([]byte{OpcodeOpen, '{'}); err == nil {
		t.Fatal("ParseControlFrame() error = nil, want decode failure")
	}
}

func TestMarshalAndParseDatagramRoundTrip(t *testing.T) {
	t.Parallel()

	packet, err := MarshalDatagram(transport.LPLayerHeader{
		Version:  1,
		StreamID: StreamIDData,
		Sequence: 7,
		Ack:      6,
		Window:   3,
	}, []byte("payload"))
	if err != nil {
		t.Fatalf("MarshalDatagram() error = %v", err)
	}

	header, payload, err := ParseDatagram(packet)
	if err != nil {
		t.Fatalf("ParseDatagram() error = %v", err)
	}
	if header.Sequence != 7 || header.Ack != 6 || header.StreamID != StreamIDData {
		t.Fatalf("header = %+v", header)
	}
	if string(payload) != "payload" {
		t.Fatalf("payload = %q, want payload", payload)
	}
}

func TestParseDatagramRejectsShortPacket(t *testing.T) {
	t.Parallel()

	if _, _, err := ParseDatagram(make([]byte, transport.HeaderSize-1)); err != transport.ErrInvalidHeaderSize {
		t.Fatalf("ParseDatagram() error = %v, want %v", err, transport.ErrInvalidHeaderSize)
	}
}
