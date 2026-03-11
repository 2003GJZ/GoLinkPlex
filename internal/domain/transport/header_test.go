package transport

import "testing"

func TestLPLayerHeaderBinaryRoundTrip(t *testing.T) {
	t.Parallel()

	original := LPLayerHeader{
		Version:  1,
		StreamID: 7,
		Sequence: 128,
		Ack:      127,
		Window:   64,
	}

	data, err := original.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary() error = %v", err)
	}
	if len(data) != HeaderSize {
		t.Fatalf("MarshalBinary() length = %d, want %d", len(data), HeaderSize)
	}

	var decoded LPLayerHeader
	if err := decoded.UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary() error = %v", err)
	}

	if decoded != original {
		t.Fatalf("decoded header = %+v, want %+v", decoded, original)
	}
}

func TestLPLayerHeaderUnmarshalRejectsUnexpectedSize(t *testing.T) {
	t.Parallel()

	var decoded LPLayerHeader
	if err := decoded.UnmarshalBinary(make([]byte, HeaderSize-1)); err != ErrInvalidHeaderSize {
		t.Fatalf("UnmarshalBinary() error = %v, want %v", err, ErrInvalidHeaderSize)
	}
}
