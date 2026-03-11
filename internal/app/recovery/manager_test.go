package recovery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"GoLinkPlex/internal/domain/session"
)

type fakeStrategy struct {
	name   string
	result session.RecoveryResult
	err    error
	calls  *[]string
}

func (f fakeStrategy) Name() string {
	return f.name
}

func (f fakeStrategy) Recover(_ context.Context, _ session.State) (session.RecoveryResult, error) {
	*f.calls = append(*f.calls, f.name)
	if f.err != nil {
		return session.RecoveryResult{}, f.err
	}
	if f.result.Strategy == "" {
		f.result.Strategy = f.name
	}
	return f.result, nil
}

func TestManagerStopsAtFirstSuccessfulStrategy(t *testing.T) {
	t.Parallel()

	var calls []string
	manager := NewManager(
		fakeStrategy{name: "dht-rebind", err: errors.New("not found"), calls: &calls},
		fakeStrategy{name: "gateway-fallback", result: session.RecoveryResult{Route: session.RouteGateway}, calls: &calls},
		fakeStrategy{name: "relay-fallback", result: session.RecoveryResult{Route: session.RouteRelay}, calls: &calls},
	)

	result, err := manager.Recover(context.Background(), session.State{
		SessionID: "sess-001",
		PeerID:    "peer-a",
		TimeoutAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("Recover() error = %v", err)
	}
	if result.Strategy != "gateway-fallback" || result.Route != session.RouteGateway {
		t.Fatalf("Recover() result = %+v, want gateway-fallback/%s", result, session.RouteGateway)
	}
	if got := strings.Join(calls, ","); got != "dht-rebind,gateway-fallback" {
		t.Fatalf("strategy order = %s, want dht-rebind,gateway-fallback", got)
	}
}

func TestManagerAggregatesFailures(t *testing.T) {
	t.Parallel()

	var calls []string
	manager := NewManager(
		fakeStrategy{name: "dht-rebind", err: errors.New("timeout"), calls: &calls},
		fakeStrategy{name: "gateway-fallback", err: errors.New("429"), calls: &calls},
	)

	_, err := manager.Recover(context.Background(), session.State{
		SessionID: "sess-002",
		PeerID:    "peer-b",
		TimeoutAt: time.Now(),
	})
	if err == nil {
		t.Fatal("Recover() error = nil, want aggregated failure")
	}
	if !strings.Contains(err.Error(), "dht-rebind: timeout") || !strings.Contains(err.Error(), "gateway-fallback: 429") {
		t.Fatalf("Recover() error = %v, want both failures", err)
	}
}
