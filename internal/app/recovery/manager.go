package recovery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"GoLinkPlex/internal/domain/session"
	"GoLinkPlex/internal/port"
)

type Manager struct {
	strategies []port.RecoveryStrategy
}

func NewManager(strategies ...port.RecoveryStrategy) *Manager {
	copied := make([]port.RecoveryStrategy, 0, len(strategies))
	for _, strategy := range strategies {
		if strategy != nil {
			copied = append(copied, strategy)
		}
	}
	return &Manager{strategies: copied}
}

func (m *Manager) Recover(ctx context.Context, state session.State) (session.RecoveryResult, error) {
	if len(m.strategies) == 0 {
		return session.RecoveryResult{}, errors.New("no recovery strategies configured")
	}

	var failures []string
	for _, strategy := range m.strategies {
		result, err := strategy.Recover(ctx, state)
		if err == nil {
			if result.Strategy == "" {
				result.Strategy = strategy.Name()
			}
			return result, nil
		}
		failures = append(failures, fmt.Sprintf("%s: %v", strategy.Name(), err))
	}

	return session.RecoveryResult{}, fmt.Errorf("all recovery strategies failed: %s", strings.Join(failures, "; "))
}
