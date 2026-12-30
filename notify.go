package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/v-mars/notify/result"
)

// Sender it send notify to user
type Sender interface {
	Send(to []string, title string, content string) (*result.SendResult, error)
	ChannelType() string // 返回渠道类型（如"email"、"sms"）
}

// ContextSender 可选接口：需要超时与上下文取消的调用方优先使用。
type ContextSender interface {
	SendContext(ctx context.Context, to []string, title string, content string) (*result.SendResult, error)
}

// DefaultTimeout 是渠道内建 HTTP 客户端的默认超时时间。
const DefaultTimeout = 10 * time.Second

// HTTPStatusError 表示下游接口返回了非 2xx HTTP 状态码。
type HTTPStatusError struct {
	StatusCode int
	Body       string
}

func (e *HTTPStatusError) Error() string {
	body := strings.TrimSpace(e.Body)
	if len(body) > 512 {
		body = body[:512] + "..."
	}
	if body == "" {
		return fmt.Sprintf("http status %d", e.StatusCode)
	}
	return fmt.Sprintf("http status %d: %s", e.StatusCode, body)
}

// alarm notify
// mail
// chat
// dingding
// slack
// telegram
// server jiang
// lark

// JSONPost Post req json data to url
func JSONPost(method, url string, data interface{}, client *http.Client, headers map[string]string) ([]byte, error) {
	return JSONPostContext(context.Background(), method, url, data, client, headers)
}

// JSONPostContext 发送 JSON 请求并读取响应；统一关闭响应体并支持上下文取消。
func JSONPostContext(ctx context.Context, method, url string, data interface{}, client *http.Client, headers map[string]string) ([]byte, error) {
	jsonBody, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	if headers != nil {
		for k, v := range headers {
			req.Header.Set(k, v)
		}
	}
	if client == nil {
		client = &http.Client{Timeout: DefaultTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode, Body: string(body)}
	}
	return body, nil
}
