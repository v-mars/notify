package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/v-mars/notify"
	"github.com/v-mars/notify/result"
	"github.com/v-mars/notify/types"
)

// Webhook represents a webhook notification configuration
type Webhook struct {
	types.Webhook
}

// Message represents the message structure sent to webhook endpoint
type Message struct {
	To      []string `json:"to"`
	Title   string   `json:"title"`
	Content string   `json:"content"`
}

// Result represents the response from webhook endpoint
type Result struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

// NewWebhook creates a new webhook sender
func NewWebhook(url string, timeout time.Duration, headers map[string]string) *Webhook {
	if timeout <= 0 {
		timeout = notify.DefaultTimeout
	}
	copied := make(map[string]string, len(headers))
	for key, value := range headers {
		copied[key] = value
	}
	return &Webhook{
		Webhook: types.Webhook{
			URL:     url,
			Timeout: timeout,
			Headers: copied,
		},
	}
}

// Send sends notification via webhook
func (w *Webhook) Send(to []string, title string, content string) (*result.SendResult, error) {
	return w.SendContext(context.Background(), to, title, content)
}

// SendContext 支持上下文取消与超时的 Webhook 发送。
func (w *Webhook) SendContext(ctx context.Context, to []string, title string, content string) (sendResult *result.SendResult, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeWebhook,
		ChannelMsgID: nil,
		Success:      false,
		MessageID:    "",
		SendTime:     time.Now(),
		Error:        nil,
		CostMs:       0,
	}
	defer func() {
		sendResult.CostMs = time.Since(sendResult.SendTime).Milliseconds()
		sendResult.ChannelMsgID = result.PtrOf(fmt.Sprintf("%d", time.Now().UnixNano()))
		sendResult.Success = err == nil
		sendResult.MessageID = *sendResult.ChannelMsgID
		if err != nil {
			sendResult.Error = result.PtrOf(err.Error())
		}
	}()
	if err = ctx.Err(); err != nil {
		return sendResult, err
	}
	if strings.TrimSpace(w.URL) == "" {
		err = fmt.Errorf("webhook url is empty")
		return sendResult, err
	}
	message := Message{
		To:      to,
		Title:   title,
		Content: content,
	}

	client := &http.Client{
		Timeout: w.Timeout,
	}

	headers := make(map[string]string, len(w.Headers)+1)
	for key, value := range w.Headers {
		headers[key] = value
	}

	// Add default content type if not present
	if _, exists := headers["Content-Type"]; !exists {
		headers["Content-Type"] = "application/json"
	}

	respData, err := notify.JSONPostContext(ctx, http.MethodPost, w.URL, message, client, headers)
	if err != nil {
		return sendResult, fmt.Errorf("failed to send webhook notification: %w", err)
	}

	result := Result{}
	if err = json.Unmarshal(respData, &result); err != nil {
		// If we can't parse the response, we assume success if we got a response
		return sendResult, nil
	}

	if !result.Success {
		return sendResult, fmt.Errorf("webhook endpoint returned failure: %s", result.Message)
	}

	return sendResult, nil
}

const NotifyTypeWebhook = "webhook"

// ChannelType returns the channel type
func (w *Webhook) ChannelType() string {
	return NotifyTypeWebhook
}
