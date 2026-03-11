package signaling

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	domainsignaling "GoLinkPlex/internal/domain/signaling"
)

type FeishuCardPublisher struct {
	webhookURL string
	client     *http.Client
}

func NewFeishuCardPublisher(webhookURL string, client *http.Client) *FeishuCardPublisher {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &FeishuCardPublisher{
		webhookURL: webhookURL,
		client:     client,
	}
}

func (p *FeishuCardPublisher) Publish(ctx context.Context, message domainsignaling.Message) error {
	if err := message.Validate(); err != nil {
		return fmt.Errorf("validate feishu card message: %w", err)
	}

	payload, err := buildCardPayload(message)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.webhookURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build feishu card request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("send feishu card: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("send feishu card: unexpected status %s", resp.Status)
	}
	return nil
}

func (p *FeishuCardPublisher) Fetch(context.Context, domainsignaling.Query) ([]domainsignaling.Message, error) {
	return nil, fmt.Errorf("feishu card publisher does not support fetch")
}

func buildCardPayload(message domainsignaling.Message) ([]byte, error) {
	card := map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"config": map[string]any{
				"wide_screen_mode": true,
			},
			"header": map[string]any{
				"title": map[string]string{
					"tag":     "plain_text",
					"content": fmt.Sprintf("Go-LinkPlex %s", message.Kind),
				},
			},
			"elements": []map[string]any{
				{
					"tag": "markdown",
					"content": fmt.Sprintf(
						"**rendezvous**: `%s`\n**from**: `%s`\n**to**: `%s`\n**expires**: `%s`\n\n```text\n%s\n```",
						message.RendezvousKey,
						message.SenderID,
						message.ReceiverID,
						message.ExpiresAt.UTC().Format(time.RFC3339),
						message.Body,
					),
				},
			},
		},
	}
	raw, err := json.Marshal(card)
	if err != nil {
		return nil, fmt.Errorf("marshal feishu card payload: %w", err)
	}
	return raw, nil
}
