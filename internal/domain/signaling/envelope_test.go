package signaling

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestSealRoundTrip(t *testing.T) {
	t.Parallel()

	original := Envelope{
		SessionID:      "sess-001",
		NodeID:         "peer-a",
		SDP:            "offer sdp payload",
		CandidateAddrs: []string{"203.0.113.10:43123", "10.0.0.8:43123"},
		IssuedAt:       time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC),
		ExpiresAt:      time.Date(2026, 3, 11, 8, 5, 0, 0, time.UTC),
		Metadata: map[string]string{
			"gateway": "dht",
		},
	}

	encoded, err := Seal(original, []byte("demo-secret"), SealOptions{MaxEncodedBytes: 1024})
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	if strings.Contains(encoded, original.SDP) {
		t.Fatalf("encoded payload leaked plaintext SDP")
	}

	decoded, err := Open(encoded, []byte("demo-secret"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if decoded.SessionID != original.SessionID || decoded.NodeID != original.NodeID || decoded.SDP != original.SDP {
		t.Fatalf("decoded envelope = %+v, want %+v", decoded, original)
	}
	if len(decoded.CandidateAddrs) != len(original.CandidateAddrs) {
		t.Fatalf("decoded candidate count = %d, want %d", len(decoded.CandidateAddrs), len(original.CandidateAddrs))
	}
}

func TestSealRejectsOversizedPayload(t *testing.T) {
	t.Parallel()

	env := Envelope{
		SessionID: "sess-002",
		NodeID:    "peer-b",
		SDP:       strings.Repeat("candidate-line;", 400),
		IssuedAt:  time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC),
		ExpiresAt: time.Date(2026, 3, 11, 8, 5, 0, 0, time.UTC),
	}

	_, err := Seal(env, []byte("demo-secret"), SealOptions{MaxEncodedBytes: 128})
	if err != ErrEnvelopeTooLarge {
		t.Fatalf("Seal() error = %v, want %v", err, ErrEnvelopeTooLarge)
	}
}

func TestSealRejectsInvalidLifetime(t *testing.T) {
	t.Parallel()

	env := Envelope{
		SessionID: "sess-003",
		NodeID:    "peer-c",
		SDP:       "noop",
		IssuedAt:  time.Date(2026, 3, 11, 8, 5, 0, 0, time.UTC),
		ExpiresAt: time.Date(2026, 3, 11, 8, 5, 0, 0, time.UTC),
	}

	if _, err := Seal(env, []byte("demo-secret"), SealOptions{}); err != ErrInvalidEnvelopeWindow {
		t.Fatalf("Seal() error = %v, want %v", err, ErrInvalidEnvelopeWindow)
	}
}

func TestSealRejectsEmptySecret(t *testing.T) {
	t.Parallel()

	env := Envelope{
		SessionID: "sess-004",
		NodeID:    "peer-d",
		SDP:       "noop",
		IssuedAt:  time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC),
		ExpiresAt: time.Date(2026, 3, 11, 8, 5, 0, 0, time.UTC),
	}

	if _, err := Seal(env, nil, SealOptions{}); err != ErrEmptySecret {
		t.Fatalf("Seal() error = %v, want %v", err, ErrEmptySecret)
	}
}

func TestOpenRejectsInvalidPayloadAndSecret(t *testing.T) {
	t.Parallel()

	if _, err := Open("invalid-***", []byte("demo-secret")); err == nil {
		t.Fatal("Open() error = nil, want decode failure")
	}

	if _, err := Open("", nil); err != ErrEmptySecret {
		t.Fatalf("Open() error = %v, want %v", err, ErrEmptySecret)
	}
}

func TestCompressAndDecryptHelpersRejectInvalidInput(t *testing.T) {
	t.Parallel()

	compressed, err := compress([]byte("hello"))
	if err != nil {
		t.Fatalf("compress() error = %v", err)
	}
	plain, err := decompress(compressed)
	if err != nil {
		t.Fatalf("decompress() error = %v", err)
	}
	if !bytes.Equal(plain, []byte("hello")) {
		t.Fatalf("decompress() = %q, want %q", plain, []byte("hello"))
	}

	if _, err := decrypt([]byte{sealedEnvelopeVersion}, []byte("demo-secret")); err == nil {
		t.Fatal("decrypt() error = nil, want short payload failure")
	}

	if _, err := decrypt([]byte{2, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, []byte("demo-secret")); err == nil {
		t.Fatal("decrypt() error = nil, want version failure")
	}
}
