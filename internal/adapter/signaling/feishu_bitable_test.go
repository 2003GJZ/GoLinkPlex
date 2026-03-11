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

func TestFeishuBitableExchangePublishAndFetch(t *testing.T) {
	t.Parallel()

	var createCalled bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{"tenant_access_token": "tenant-token"})
		case "/open-apis/bitable/v1/apps/app-token/tables/table-id/records":
			if r.Method == http.MethodPost {
				createCalled = true
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"code":0}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"items": []map[string]any{
						{
							"fields": map[string]any{
								"RendezvousKey": "peer-a:peer-b",
								"SenderID":      "peer-a",
								"ReceiverID":    "peer-b",
								"Kind":          "offer",
								"Body":          "sealed-offer",
								"CreatedAt":     "2026-03-11T10:00:00Z",
								"ExpiresAt":     "2026-03-11T10:05:00Z",
							},
						},
					},
				},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	exchange := NewFeishuBitableExchange(FeishuBitableConfig{
		BaseURL:   server.URL,
		AppID:     "app-id",
		AppSecret: "app-secret",
		AppToken:  "app-token",
		TableID:   "table-id",
	}, server.Client())

	msg := domainsignaling.Message{
		RendezvousKey: "peer-a:peer-b",
		SenderID:      "peer-a",
		ReceiverID:    "peer-b",
		Kind:          domainsignaling.KindOffer,
		Body:          "sealed-offer",
		CreatedAt:     time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC),
		ExpiresAt:     time.Date(2026, 3, 11, 10, 5, 0, 0, time.UTC),
	}

	if err := exchange.Publish(context.Background(), msg); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if !createCalled {
		t.Fatal("Publish() did not create a record")
	}

	messages, err := exchange.Fetch(context.Background(), domainsignaling.Query{
		RendezvousKey: "peer-a:peer-b",
		ReceiverID:    "peer-b",
		Limit:         10,
	})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(messages) != 1 || messages[0].Body != "sealed-offer" {
		t.Fatalf("Fetch() = %+v", messages)
	}
}

func TestDecodeRecordRejectsInvalidTimes(t *testing.T) {
	t.Parallel()

	if _, ok := decodeRecord(map[string]any{"CreatedAt": "x", "ExpiresAt": "y"}); ok {
		t.Fatal("decodeRecord() should reject invalid times")
	}
}

func TestFeishuBitableExchangeHandlesTokenFailureAndFiltering(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			w.WriteHeader(http.StatusBadGateway)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	exchange := NewFeishuBitableExchange(FeishuBitableConfig{
		BaseURL:   server.URL,
		AppID:     "app-id",
		AppSecret: "app-secret",
		AppToken:  "app-token",
		TableID:   "table-id",
	}, server.Client())

	if err := exchange.Publish(context.Background(), domainsignaling.Message{
		RendezvousKey: "peer-a:peer-b",
		SenderID:      "peer-a",
		ReceiverID:    "peer-b",
		Kind:          domainsignaling.KindOffer,
		Body:          "sealed-offer",
		CreatedAt:     time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC),
		ExpiresAt:     time.Date(2026, 3, 11, 10, 5, 0, 0, time.UTC),
	}); err == nil {
		t.Fatal("Publish() error = nil, want token failure")
	}
}

func TestFeishuBitableExchangeFetchFiltersRecords(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{"tenant_access_token": "tenant-token"})
		case "/open-apis/bitable/v1/apps/app-token/tables/table-id/records":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"items": []map[string]any{
						{"fields": map[string]any{
							"RendezvousKey": "peer-a:peer-b",
							"SenderID":      "peer-a",
							"ReceiverID":    "peer-b",
							"Kind":          "offer",
							"Body":          "sealed-offer",
							"CreatedAt":     "2026-03-11T10:00:00Z",
							"ExpiresAt":     "2026-03-11T10:05:00Z",
						}},
						{"fields": map[string]any{
							"RendezvousKey": "peer-a:peer-c",
							"SenderID":      "peer-a",
							"ReceiverID":    "peer-c",
							"Kind":          "answer",
							"Body":          "sealed-answer",
							"CreatedAt":     "2026-03-11T10:00:00Z",
							"ExpiresAt":     "2026-03-11T10:05:00Z",
						}},
					},
				},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	exchange := NewFeishuBitableExchange(FeishuBitableConfig{
		BaseURL:   server.URL,
		AppID:     "app-id",
		AppSecret: "app-secret",
		AppToken:  "app-token",
		TableID:   "table-id",
	}, server.Client())
	messages, err := exchange.Fetch(context.Background(), domainsignaling.Query{
		RendezvousKey: "peer-a:peer-b",
		ReceiverID:    "peer-b",
		Limit:         1,
	})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if len(messages) != 1 || messages[0].ReceiverID != "peer-b" {
		t.Fatalf("Fetch() = %+v", messages)
	}
}

func TestStringValueHandlesScalarAndList(t *testing.T) {
	t.Parallel()

	if got := stringValue("hello"); got != "hello" {
		t.Fatalf("stringValue() = %q, want hello", got)
	}
	if got := stringValue([]any{"world"}); got != "world" {
		t.Fatalf("stringValue() = %q, want world", got)
	}
	if got := stringValue(123); got != "" {
		t.Fatalf("stringValue() = %q, want empty", got)
	}
}

func TestFeishuBitableExchangeRejectsEmptyTenantToken(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	exchange := NewFeishuBitableExchange(FeishuBitableConfig{
		BaseURL:   server.URL,
		AppID:     "app-id",
		AppSecret: "app-secret",
		AppToken:  "app-token",
		TableID:   "table-id",
	}, server.Client())

	if _, err := exchange.Fetch(context.Background(), domainsignaling.Query{}); err == nil {
		t.Fatal("Fetch() error = nil, want empty token failure")
	}
}
