package recovery

import (
	"context"
	"errors"

	"GoLinkPlex/internal/domain/session"
)

type StaticStrategy struct {
	name    string
	ok      bool
	route   session.Route
	detail  string
	errText string
}

func NewStaticStrategy(name string, ok bool, route session.Route, detail string) StaticStrategy {
	return StaticStrategy{
		name:    name,
		ok:      ok,
		route:   route,
		detail:  detail,
		errText: "strategy failed",
	}
}

func (s StaticStrategy) Name() string {
	return s.name
}

func (s StaticStrategy) Recover(_ context.Context, _ session.State) (session.RecoveryResult, error) {
	if !s.ok {
		return session.RecoveryResult{}, errors.New(s.errText)
	}
	return session.RecoveryResult{
		Strategy: s.name,
		Route:    s.route,
		Detail:   s.detail,
	}, nil
}
