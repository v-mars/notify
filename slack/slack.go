package slack

import (
	"context"
	"fmt"
	"github.com/v-mars/notify"
	"github.com/v-mars/notify/result"
	"net/http"
	"strings"
	"time"
)

// Slack send conf
type Slack struct {
	webhookurl string
	httpclient *http.Client
}

// SendMsg post json data
type SendMsg struct {
	Text string `json:"text"`
	// Channels string `json:"channel"`
	Username string `json:"username"`
	// PreText string `json:"pretext"`
}

// NewSlack init
func NewSlack(webhook string) *Slack {
	client := &http.Client{
		Timeout: time.Second * 30,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
		},
	}
	return &Slack{
		webhookurl: webhook,
		httpclient: client,
	}
}

// Send will send send msg to slack channel
func (s *Slack) Send(tos []string, title string, content string) (*result.SendResult, error) {
	return s.SendContext(context.Background(), tos, title, content)
}

// SendContext 支持上下文取消与超时的 Slack 发送。
func (s *Slack) SendContext(ctx context.Context, tos []string, title string, content string) (sendResult *result.SendResult, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeSlack,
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
	if strings.TrimSpace(s.webhookurl) == "" {
		err = fmt.Errorf("slack webhook url is empty")
		return sendResult, err
	}
	text := content
	if strings.TrimSpace(title) != "" {
		if strings.TrimSpace(text) != "" {
			text = title + "\n" + text
		} else {
			text = title
		}
	}
	if strings.TrimSpace(text) == "" {
		err = fmt.Errorf("slack message content is empty")
		return sendResult, err
	}
	sendmsg := SendMsg{
		Text: text,
	}
	resp, err := notify.JSONPostContext(ctx, http.MethodPost, s.webhookurl, sendmsg, s.httpclient, nil)
	if err != nil {
		return sendResult, err
	}
	if string(resp) != "ok" {
		err = fmt.Errorf("send data to slack failed error:%s", resp)
		return sendResult, err
	}
	return sendResult, nil
}

const NotifyTypeSlack = "slack"

func (s *Slack) ChannelType() string {
	return NotifyTypeSlack
}
