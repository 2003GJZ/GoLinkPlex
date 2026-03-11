package configui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuildCommandsUsesDefaultsAndDHTOnlyMode(t *testing.T) {
	t.Parallel()

	cfg := DefaultConfig()
	page := BuildPage(cfg)

	if page.SignalMode != "DHT-only" {
		t.Fatalf("SignalMode = %q, want DHT-only", page.SignalMode)
	}
	if !strings.Contains(page.ResponderCommand, "go run ./cmd/golinkplexd") {
		t.Fatalf("ResponderCommand = %q, want golinkplexd invocation", page.ResponderCommand)
	}
	if !strings.Contains(page.SocksCommand, "go run ./cmd/golinkplex-socksd") {
		t.Fatalf("SocksCommand = %q, want golinkplex-socksd invocation", page.SocksCommand)
	}
	if strings.Contains(page.ResponderCommand, "GOLINKPLEX_FEISHU_APP_ID") {
		t.Fatalf("ResponderCommand should not include Feishu env in DHT-only mode: %q", page.ResponderCommand)
	}
}

func TestBuildCommandsIncludesFeishuEnvWhenConfigured(t *testing.T) {
	t.Parallel()

	page := BuildPage(Config{
		ClientLocalPeer:    "peer-a",
		RemotePeer:         "peer-b",
		Rendezvous:         "peer-a:peer-b",
		SocksListen:        "127.0.0.1:1080",
		ClientUDPListen:    "0.0.0.0:43100",
		ResponderUDPListen: "0.0.0.0:43101",
		ClientDHTListen:    ":0",
		ResponderDHTListen: ":0",
		FeishuAppID:        "app-id",
		FeishuAppSecret:    "app-secret",
		FeishuAppToken:     "app-token",
		FeishuTableID:      "table-id",
	})

	if page.SignalMode != "Feishu Bitable + DHT" {
		t.Fatalf("SignalMode = %q, want Feishu Bitable + DHT", page.SignalMode)
	}
	if !strings.Contains(page.ResponderCommand, "$env:GOLINKPLEX_FEISHU_APP_ID=\"app-id\"") {
		t.Fatalf("ResponderCommand = %q, want Feishu env export", page.ResponderCommand)
	}
	if !strings.Contains(page.SocksCommand, "-peer peer-b") {
		t.Fatalf("SocksCommand = %q, want remote peer flag", page.SocksCommand)
	}
}

func TestHandlerRendersSubmittedValues(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/?client_local_peer=alice&remote_peer=bob&rendezvous=alice:bob&socks_listen=127.0.0.1:2080", nil)
	rec := httptest.NewRecorder()

	NewHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "alice:bob") {
		t.Fatalf("body = %q, want rendezvous value", body)
	}
	if !strings.Contains(body, "127.0.0.1:2080") {
		t.Fatalf("body = %q, want socks listen value", body)
	}
	if !strings.Contains(body, "Go-LinkPlex Quick Config") {
		t.Fatalf("body = %q, want page title", body)
	}
}
