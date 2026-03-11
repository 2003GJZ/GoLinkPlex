package transport

import (
	"encoding/binary"
	"errors"
)

const HeaderSize = 17

var ErrInvalidHeaderSize = errors.New("invalid lp header size")

type LPLayerHeader struct {
	Version  uint8
	StreamID uint32
	Sequence uint32
	Ack      uint32
	Window   uint32
}

func (h LPLayerHeader) MarshalBinary() ([]byte, error) {
	buf := make([]byte, HeaderSize)
	buf[0] = h.Version
	binary.BigEndian.PutUint32(buf[1:5], h.StreamID)
	binary.BigEndian.PutUint32(buf[5:9], h.Sequence)
	binary.BigEndian.PutUint32(buf[9:13], h.Ack)
	binary.BigEndian.PutUint32(buf[13:17], h.Window)
	return buf, nil
}

func (h *LPLayerHeader) UnmarshalBinary(data []byte) error {
	if len(data) != HeaderSize {
		return ErrInvalidHeaderSize
	}

	h.Version = data[0]
	h.StreamID = binary.BigEndian.Uint32(data[1:5])
	h.Sequence = binary.BigEndian.Uint32(data[5:9])
	h.Ack = binary.BigEndian.Uint32(data[9:13])
	h.Window = binary.BigEndian.Uint32(data[13:17])
	return nil
}
