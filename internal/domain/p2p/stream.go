package p2p

import (
	"encoding/json"
	"errors"
	"fmt"

	"GoLinkPlex/internal/domain/transport"
)

const (
	StreamIDControl uint32 = 0
	StreamIDData    uint32 = 1
)

const (
	OpcodeOpen byte = iota + 1
	OpcodeOpenAck
	OpcodeClose
	OpcodeCloseAck
	OpcodePing
)

var ErrEmptyControlFrame = errors.New("control frame payload is required")

type ControlFrame struct {
	Opcode byte
	Body   any
}

type ParsedControlFrame struct {
	Opcode byte
	Body   json.RawMessage
}

type OpenPayload struct {
	Network string `json:"network"`
	Host    string `json:"host"`
	Port    uint16 `json:"port"`
}

type OpenAckPayload struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type ClosePayload struct {
	Reason string `json:"reason,omitempty"`
}

func MarshalControlFrame(frame ControlFrame) ([]byte, error) {
	payload := []byte{frame.Opcode}
	if frame.Body == nil {
		return payload, nil
	}
	body, err := json.Marshal(frame.Body)
	if err != nil {
		return nil, fmt.Errorf("marshal control frame: %w", err)
	}
	payload = append(payload, body...)
	return payload, nil
}

func ParseControlFrame(payload []byte) (ParsedControlFrame, error) {
	if len(payload) == 0 {
		return ParsedControlFrame{}, ErrEmptyControlFrame
	}
	frame := ParsedControlFrame{Opcode: payload[0]}
	if len(payload) == 1 {
		return frame, nil
	}
	if !json.Valid(payload[1:]) {
		return ParsedControlFrame{}, fmt.Errorf("decode control frame: invalid json payload")
	}
	frame.Body = append(frame.Body, payload[1:]...)
	return frame, nil
}

func (f ParsedControlFrame) DecodeBody(target any) error {
	if len(f.Body) == 0 {
		return nil
	}
	if err := json.Unmarshal(f.Body, target); err != nil {
		return fmt.Errorf("decode control body: %w", err)
	}
	return nil
}

func MarshalDatagram(header transport.LPLayerHeader, payload []byte) ([]byte, error) {
	head, err := header.MarshalBinary()
	if err != nil {
		return nil, err
	}
	packet := make([]byte, 0, len(head)+len(payload))
	packet = append(packet, head...)
	packet = append(packet, payload...)
	return packet, nil
}

func ParseDatagram(packet []byte) (transport.LPLayerHeader, []byte, error) {
	var header transport.LPLayerHeader
	if err := header.UnmarshalBinary(packet[:minInt(len(packet), transport.HeaderSize)]); err != nil {
		return transport.LPLayerHeader{}, nil, err
	}
	return header, append([]byte(nil), packet[transport.HeaderSize:]...), nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
