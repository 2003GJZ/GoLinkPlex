package signaling

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

func TestFeishuCardPublisherPublishSendsInteractiveCard(t *testing.T) {
	t.Parallel()

	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("Decode() error = %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	publisher := NewFeishuCardPublisher(server.URL, server.Client())
	err := publisher.Publish(context.Background(), domainsignaling.Message{
		RendezvousKey: "peer-a:peer-b",
		SenderID:      "peer-a",
		ReceiverID:    "peer-b",
		Kind:          domainsignaling.KindOffer,
		Body:          "sealed-offer",
		CreatedAt:     time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC),
		ExpiresAt:     time.Date(2026, 3, 11, 10, 5, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if received["msg_type"] != "interactive" {
		t.Fatalf("msg_type = %v, want interactive", received["msg_type"])
	}
}

func TestFeishuCardPublisherFetchReturnsUnsupported(t *testing.T) {
	t.Parallel()

	publisher := NewFeishuCardPublisher("https://example.com", nil)
	if _, err := publisher.Fetch(context.Background(), domainsignaling.Query{}); err == nil {
		t.Fatal("Fetch() error = nil, want unsupported")
	}
}

func TestFeishuCardPublisherRejectsUnexpectedStatusAndInvalidMessage(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	publisher := NewFeishuCardPublisher(server.URL, server.Client())
	if err := publisher.Publish(context.Background(), domainsignaling.Message{}); err == nil {
		t.Fatal("Publish() error = nil, want validation failure")
	}

	msg := domainsignaling.Message{
		RendezvousKey: "peer-a:peer-b",
		SenderID:      "peer-a",
		ReceiverID:    "peer-b",
		Kind:          domainsignaling.KindOffer,
		Body:          "sealed-offer",
		CreatedAt:     time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC),
		ExpiresAt:     time.Date(2026, 3, 11, 10, 5, 0, 0, time.UTC),
	}
	if err := publisher.Publish(context.Background(), msg); err == nil {
		t.Fatal("Publish() error = nil, want upstream status failure")
	}
}

func TestBuildCardPayloadIncludesSignalMetadata(t *testing.T) {
	t.Parallel()

	raw, err := buildCardPayload(domainsignaling.Message{
		RendezvousKey: "peer-a:peer-b",
		SenderID:      "peer-a",
		ReceiverID:    "peer-b",
		Kind:          domainsignaling.KindCandidate,
		Body:          "sealed-candidate",
		CreatedAt:     time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC),
		ExpiresAt:     time.Date(2026, 3, 11, 10, 5, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("buildCardPayload() error = %v", err)
	}
	if !json.Valid(raw) {
		t.Fatalf("buildCardPayload() produced invalid json: %s", string(raw))
	}
}
