package p2p

import (
	"testing"
	"time"
)

func TestPunchConfigValidateAcceptsPositiveSettings(t *testing.T) {
	t.Parallel()

	cfg := PunchConfig{
		LocalListenAddr: ":0",
		Attempts:        3,
		ProbeInterval:   50 * time.Millisecond,
		Payload:         []byte("golinkplex"),
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestPunchConfigValidateRejectsInvalidSettings(t *testing.T) {
	t.Parallel()

	if err := (PunchConfig{}).Validate(); err != ErrInvalidAttempts {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidAttempts)
	}
	if err := (PunchConfig{Attempts: 1}).Validate(); err != ErrInvalidProbeWindow {
		t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidProbeWindow)
	}
}
