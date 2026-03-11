package port

import (
	"context"

	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

type SignalExchange interface {
	Publish(ctx context.Context, message domainsignaling.Message) error
	Fetch(ctx context.Context, query domainsignaling.Query) ([]domainsignaling.Message, error)
}
