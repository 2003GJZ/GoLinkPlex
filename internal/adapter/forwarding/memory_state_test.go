package forwarding

import (
	"context"
	"errors"
	"testing"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/port"
)

func TestMemoryStateStoreSaveAndLoad(t *testing.T) {
	t.Parallel()

	store := NewMemoryStateStore()
	want := session.State{
		SessionID: "mysql-dev",
		PeerID:    "peer-db",
		LastRoute: session.RouteRelay,
	}

	if err := store.Save(context.Background(), want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := store.Load(context.Background(), "mysql-dev")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got != want {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}

func TestMemoryStateStoreReturnsNotFound(t *testing.T) {
	t.Parallel()

	store := NewMemoryStateStore()
	_, err := store.Load(context.Background(), "missing")
	if !errors.Is(err, port.ErrTunnelStateNotFound) {
		t.Fatalf("Load() error = %v, want %v", err, port.ErrTunnelStateNotFound)
	}
}
