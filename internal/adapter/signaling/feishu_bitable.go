package signaling

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

type FeishuBitableConfig struct {
	BaseURL   string
	AppID     string
	AppSecret string
	AppToken  string
	TableID   string
}

type FeishuBitableExchange struct {
	cfg    FeishuBitableConfig
	client *http.Client
}

func NewFeishuBitableExchange(cfg FeishuBitableConfig, client *http.Client) *FeishuBitableExchange {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://open.feishu.cn"
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &FeishuBitableExchange{cfg: cfg, client: client}
}

func (e *FeishuBitableExchange) Publish(ctx context.Context, message domainsignaling.Message) error {
	if err := message.Validate(); err != nil {
		return fmt.Errorf("validate bitable message: %w", err)
	}
	token, err := e.tenantToken(ctx)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"fields": map[string]any{
			"RendezvousKey": message.RendezvousKey,
			"SenderID":      message.SenderID,
			"ReceiverID":    message.ReceiverID,
			"Kind":          string(message.Kind),
			"Body":          message.Body,
			"CreatedAt":     message.CreatedAt.UTC().Format(time.RFC3339),
			"ExpiresAt":     message.ExpiresAt.UTC().Format(time.RFC3339),
		},
	}
	body, _ := json.Marshal(payload)

	endpoint := fmt.Sprintf("%s/open-apis/bitable/v1/apps/%s/tables/%s/records", strings.TrimRight(e.cfg.BaseURL, "/"), e.cfg.AppToken, e.cfg.TableID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build feishu bitable create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := e.client.Do(req)
	if err != nil {
		return fmt.Errorf("create feishu bitable record: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("create feishu bitable record: unexpected status %s", resp.Status)
	}
	return nil
}

func (e *FeishuBitableExchange) Fetch(ctx context.Context, query domainsignaling.Query) ([]domainsignaling.Message, error) {
	token, err := e.tenantToken(ctx)
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/open-apis/bitable/v1/apps/%s/tables/%s/records", strings.TrimRight(e.cfg.BaseURL, "/"), e.cfg.AppToken, e.cfg.TableID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build feishu bitable list request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	q := req.URL.Query()
	if query.Limit > 0 {
		q.Set("page_size", fmt.Sprintf("%d", query.Limit))
	}
	req.URL.RawQuery = q.Encode()

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list feishu bitable records: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("list feishu bitable records: unexpected status %s", resp.Status)
	}

	var data struct {
		Data struct {
			Items []struct {
				Fields map[string]any `json:"fields"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("decode feishu bitable records: %w", err)
	}

	var messages []domainsignaling.Message
	for _, item := range data.Data.Items {
		msg, ok := decodeRecord(item.Fields)
		if !ok {
			continue
		}
		if query.RendezvousKey != "" && msg.RendezvousKey != query.RendezvousKey {
			continue
		}
		if query.ReceiverID != "" && msg.ReceiverID != query.ReceiverID {
			continue
		}
		messages = append(messages, msg)
		if query.Limit > 0 && len(messages) >= query.Limit {
			break
		}
	}
	return messages, nil
}

func (e *FeishuBitableExchange) tenantToken(ctx context.Context) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"app_id":     e.cfg.AppID,
		"app_secret": e.cfg.AppSecret,
	})
	endpoint := strings.TrimRight(e.cfg.BaseURL, "/") + "/open-apis/auth/v3/tenant_access_token/internal"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build feishu tenant token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch feishu tenant token: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("fetch feishu tenant token: unexpected status %s", resp.Status)
	}

	var payload struct {
		TenantAccessToken string `json:"tenant_access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("decode feishu tenant token: %w", err)
	}
	if payload.TenantAccessToken == "" {
		return "", fmt.Errorf("decode feishu tenant token: empty token")
	}
	return payload.TenantAccessToken, nil
}

func decodeRecord(fields map[string]any) (domainsignaling.Message, bool) {
	createdAt, err1 := time.Parse(time.RFC3339, stringValue(fields["CreatedAt"]))
	expiresAt, err2 := time.Parse(time.RFC3339, stringValue(fields["ExpiresAt"]))
	if err1 != nil || err2 != nil {
		return domainsignaling.Message{}, false
	}
	return domainsignaling.Message{
		RendezvousKey: stringValue(fields["RendezvousKey"]),
		SenderID:      stringValue(fields["SenderID"]),
		ReceiverID:    stringValue(fields["ReceiverID"]),
		Kind:          domainsignaling.Kind(stringValue(fields["Kind"])),
		Body:          stringValue(fields["Body"]),
		CreatedAt:     createdAt,
		ExpiresAt:     expiresAt,
	}, true
}

func stringValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case []any:
		if len(value) == 0 {
			return ""
		}
		if s, ok := value[0].(string); ok {
			return s
		}
	}
	return ""
}
