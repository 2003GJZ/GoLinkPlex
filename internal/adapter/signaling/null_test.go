package signaling

import (
	"context"
	"testing"

	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

func TestNullExchangeIgnoresPublishAndFetch(t *testing.T) {
	t.Parallel()

	exchange := NewNullExchange()
	if err := exchange.Publish(context.Background(), domainsignaling.Message{}); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	messages, err := exchange.Fetch(context.Background(), domainsignaling.Query{RendezvousKey: "peer-a:peer-b"})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("Fetch() = %+v, want empty result", messages)
	}
}
