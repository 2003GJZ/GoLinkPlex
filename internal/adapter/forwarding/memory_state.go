package forwarding

import (
	"context"
	"sync"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/port"
)

type MemoryStateStore struct {
	mu     sync.RWMutex
	states map[string]session.State
}

func NewMemoryStateStore() *MemoryStateStore {
	return &MemoryStateStore{
		states: make(map[string]session.State),
	}
}

func (s *MemoryStateStore) Load(_ context.Context, tunnelID string) (session.State, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	state, ok := s.states[tunnelID]
	if !ok {
		return session.State{}, port.ErrTunnelStateNotFound
	}
	return state, nil
}

func (s *MemoryStateStore) Save(_ context.Context, state session.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.states[state.SessionID] = state
	return nil
}
