package signaling

import (
	"testing"
	"time"
)

func TestMessageValidateAcceptsOffer(t *testing.T) {
	t.Parallel()

	msg := Message{
		RendezvousKey: "peer-a:peer-b",
		SenderID:      "peer-a",
		ReceiverID:    "peer-b",
		Kind:          KindOffer,
		Body:          "sealed-offer",
		CreatedAt:     time.Date(2026, 3, 11, 9, 0, 0, 0, time.UTC),
		ExpiresAt:     time.Date(2026, 3, 11, 9, 5, 0, 0, time.UTC),
	}

	if err := msg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestMessageValidateRejectsMissingFields(t *testing.T) {
	t.Parallel()

	msg := Message{}
	if err := msg.Validate(); err != ErrEmptyRendezvousKey {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyRendezvousKey)
	}

	msg.RendezvousKey = "peer-a:peer-b"
	if err := msg.Validate(); err != ErrEmptySenderID {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptySenderID)
	}

	msg.SenderID = "peer-a"
	if err := msg.Validate(); err != ErrEmptyReceiverID {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyReceiverID)
	}

	msg.ReceiverID = "peer-b"
	if err := msg.Validate(); err != ErrEmptyKind {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyKind)
	}

	msg.Kind = KindOffer
	if err := msg.Validate(); err != ErrEmptyBody {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyBody)
	}
}

func TestMessageValidateRejectsInvalidExpiry(t *testing.T) {
	t.Parallel()

	msg := Message{
		RendezvousKey: "peer-a:peer-b",
		SenderID:      "peer-a",
		ReceiverID:    "peer-b",
		Kind:          KindAnswer,
		Body:          "sealed-answer",
		CreatedAt:     time.Date(2026, 3, 11, 9, 5, 0, 0, time.UTC),
		ExpiresAt:     time.Date(2026, 3, 11, 9, 5, 0, 0, time.UTC),
	}

	if err := msg.Validate(); err != ErrInvalidExpiry {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidExpiry)
	}
}
