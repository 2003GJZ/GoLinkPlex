package signaling

import (
	"errors"
	"time"
)

type Kind string

const (
	KindOffer     Kind = "offer"
	KindAnswer    Kind = "answer"
	KindCandidate Kind = "candidate"
	KindHeartbeat Kind = "heartbeat"
)

var (
	ErrEmptyRendezvousKey = errors.New("signaling rendezvous key is required")
	ErrEmptySenderID      = errors.New("signaling sender id is required")
	ErrEmptyReceiverID    = errors.New("signaling receiver id is required")
	ErrEmptyKind          = errors.New("signaling kind is required")
	ErrEmptyBody          = errors.New("signaling body is required")
	ErrInvalidExpiry      = errors.New("signaling expires_at must be later than created_at")
)

type Message struct {
	RendezvousKey string            `json:"rendezvous_key"`
	SenderID      string            `json:"sender_id"`
	ReceiverID    string            `json:"receiver_id"`
	Kind          Kind              `json:"kind"`
	Body          string            `json:"body"`
	CreatedAt     time.Time         `json:"created_at"`
	ExpiresAt     time.Time         `json:"expires_at"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

func (m Message) Validate() error {
	if m.RendezvousKey == "" {
		return ErrEmptyRendezvousKey
	}
	if m.SenderID == "" {
		return ErrEmptySenderID
	}
	if m.ReceiverID == "" {
		return ErrEmptyReceiverID
	}
	if m.Kind == "" {
		return ErrEmptyKind
	}
	if m.Body == "" {
		return ErrEmptyBody
	}
	if !m.ExpiresAt.After(m.CreatedAt) {
		return ErrInvalidExpiry
	}
	return nil
}

type Query struct {
	RendezvousKey string
	ReceiverID    string
	Limit         int
}
