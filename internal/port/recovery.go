package port

import (
	"context"

	"GoLinkPlex/internal/domain/session"
)

type RecoveryStrategy interface {
	Name() string
	Recover(ctx context.Context, state session.State) (session.RecoveryResult, error)
}
