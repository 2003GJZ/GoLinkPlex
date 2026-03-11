package signaling

import (
	"context"

	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

type NullExchange struct{}

func NewNullExchange() NullExchange {
	return NullExchange{}
}

func (NullExchange) Publish(context.Context, domainsignaling.Message) error {
	return nil
}

func (NullExchange) Fetch(context.Context, domainsignaling.Query) ([]domainsignaling.Message, error) {
	return nil, nil
}
