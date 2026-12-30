package sender

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/v-mars/notify"
	"github.com/v-mars/notify/dingding"
	"github.com/v-mars/notify/email"
	"github.com/v-mars/notify/lark"
	"github.com/v-mars/notify/result"
	"github.com/v-mars/notify/sms"
	"github.com/v-mars/notify/types"
	"github.com/v-mars/notify/webhook"
	"github.com/v-mars/notify/wechat"
)

func NewNotifySender(conf *types.NotifyConfig, maxConcurrency int) *Manager {
	if conf == nil {
		conf = &types.NotifyConfig{}
	}
	return &Manager{
		Conf:           conf,
		MaxConcurrency: maxConcurrency,
	}
}

// Manager 通知管理器，负责管理通知配置和发送消息
type Manager struct {
	Conf           *types.NotifyConfig
	MsgType        string `json:"msg_type" yaml:"msg_type"`
	ToParty, ToTag []string
	MaxConcurrency int // 最大并发数，默认为0表示无限制
}

// SendOptions 发送选项
type SendOptions struct {
	Channels []string // 指定发送渠道，为空时使用默认渠道
}

type Msg struct {
	Title     string
	EmailBody string
	ImBody    string
}

// Send 发送通知消息到指定的渠道，使用 background context。
func (m *Manager) Send(to types.NotifyToIds, msg Msg, opts SendOptions) (result.SendResults, error) {
	return m.SendContext(context.Background(), to, msg, opts)
}

// SendContext 并行发送通知消息到指定渠道，支持整条链路超时与取消。
func (m *Manager) SendContext(ctx context.Context, to types.NotifyToIds, msg Msg, opts SendOptions) (result.SendResults, error) {
	if m == nil {
		return nil, fmt.Errorf("notify manager is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if m.Conf == nil {
		return nil, fmt.Errorf("notify manager config is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	channels := opts.Channels
	if len(channels) == 0 {
		channels = m.Conf.Channels
	}
	if len(channels) == 0 {
		return nil, fmt.Errorf("没有指定发送渠道")
	}

	results := make([]*result.SendResult, 0, len(channels))
	resultChan := make(chan *result.SendResult, len(channels))
	var wg sync.WaitGroup

	maxConcurrency := m.MaxConcurrency
	if maxConcurrency <= 0 {
		maxConcurrency = len(channels)
	}
	semaphore := make(chan struct{}, maxConcurrency)

	for _, channel := range channels {
		wg.Add(1)
		go func(ch string) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				resultChan <- &result.SendResult{
					ChannelType: ch,
					Success:     false,
					Error:       result.PtrOf(ctx.Err().Error()),
					SendTime:    time.Now(),
				}
				return
			}
			body := msg.ImBody
			if ch == email.NotifyTypeEmail {
				body = msg.EmailBody
			}
			resultChan <- m.SendToChannelContext(ctx, ch, to.GetToTagList(ch), msg.Title, body)
		}(channel)
	}

	wg.Wait()
	close(resultChan)
	for r := range resultChan {
		results = append(results, r)
	}
	return results, nil
}

func (m *Manager) broadcastChannel(channel string) bool {
	if m == nil || m.Conf == nil {
		return false
	}
	switch channel {
	case lark.NotifyTypeLark:
		return m.Conf.Lark != nil && m.Conf.Lark.WebhookUrl != ""
	case dingding.NotifyTypeDingDing:
		return m.Conf.Ding != nil && m.Conf.Ding.WebhookUrl != ""
	case wechat.NotifyTypeWecom:
		return m.Conf.Wecom != nil && m.Conf.Wecom.URL != ""
	}
	return false
}

// SendToChannel 向指定渠道发送消息，使用 background context。
func (m *Manager) SendToChannel(channel string, to []string, title, content string) *result.SendResult {
	return m.SendToChannelContext(context.Background(), channel, to, title, content)
}

// SendToChannelContext 向指定渠道发送消息，支持上下文取消与超时。
func (m *Manager) SendToChannelContext(ctx context.Context, channel string, to []string, title, content string) (r *result.SendResult) {
	startTime := time.Now()
	r = &result.SendResult{
		ChannelType: channel,
		Success:     false,
		MessageID:   fmt.Sprintf("%d", startTime.UnixNano()),
		SendTime:    startTime,
		CostMs:      0,
	}
	defer func() {
		if rec := recover(); rec != nil {
			message := fmt.Sprintf("notify sender panic: %v", rec)
			log.Println(message)
			r.Success = false
			r.Error = result.PtrOf(message)
			r.CostMs = time.Since(startTime).Milliseconds()
		}
	}()
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		r.Error = result.PtrOf(err.Error())
		return r
	}
	var tmp []string
	for _, item := range to {
		if len(item) > 0 {
			tmp = append(tmp, item)
		}
	}
	to = tmp
	if len(to) == 0 && !m.broadcastChannel(channel) {
		r.Error = result.PtrOf(fmt.Sprintf("发送渠道[%s]没有指定接收人", channel))
		return r
	}
	if m == nil {
		r.Error = result.PtrOf(fmt.Errorf("notify manager is nil").Error())
		return r
	}
	if m.Conf == nil {
		r.Error = result.PtrOf(fmt.Errorf("notify manager config is nil").Error())
		return r
	}

	var sender notify.Sender
	var err error
	switch channel {
	case email.NotifyTypeEmail:
		if m.Conf.Email != nil {
			from := m.Conf.Email.From
			if from == "" {
				from = m.Conf.Email.Username
			}
			sender = email.NewMail(
				m.Conf.Email.Username,
				m.Conf.Email.Password,
				m.Conf.Email.SMTPServer,
				from,
				m.Conf.Email.SMTPPort,
				m.Conf.Email.TLS,
			)
		}
	case sms.NotifyTypeSms:
		if m.Conf.Sms != nil {
			sender = sms.NewSms(
				m.Conf.Sms.Host,
				m.Conf.Sms.AccessKeyId,
				m.Conf.Sms.AccessKeySecret,
				m.Conf.Sms.SignName,
				m.Conf.Sms.TemplateCode,
			)
		}
	case dingding.NotifyTypeDingDing:
		if m.Conf.Ding != nil {
			d := dingding.NewDing(
				m.Conf.Ding.WebhookUrl,
				dingding.Sign,
				m.Conf.Ding.Secret,
			)
			if m.Conf.Ding.MsgType != "" {
				d.MsgType = m.Conf.Ding.MsgType
			}
			d.Mentions = m.Conf.Ding.Mentions
			sender = d
		}
	case lark.NotifyTypeLark:
		if m.Conf.Lark != nil {
			l := lark.NewLark(
				m.Conf.Lark.WebhookUrl,
				lark.Sign,
				m.Conf.Lark.Secret,
			)
			if m.Conf.Lark.MsgType != "" {
				l.MsgType = m.Conf.Lark.MsgType
			}
			l.Mentions = m.Conf.Lark.Mentions
			sender = l
		}
	case wechat.NotifyTypeWecom:
		if m.Conf.Wecom != nil {
			if m.Conf.Wecom.URL != "" {
				robot := wechat.NewGroupRobot(m.Conf.Wecom.URL)
				if m.Conf.Wecom.MsgType != "" {
					robot.SetMsgType(m.Conf.Wecom.MsgType)
				}
				robot.Mentions = m.Conf.Wecom.Mentions
				sender = robot
			} else {
				app := wechat.NewWeChat(
					m.Conf.Wecom.CorpID,
					m.Conf.Wecom.AgentID,
					m.Conf.Wecom.Secret,
					nil,
					nil, nil,
				)
				app.APIBaseURL = m.Conf.Wecom.APIBaseURL
				if m.Conf.Wecom.MsgType != "" {
					app.SetMsgType(m.Conf.Wecom.MsgType)
				}
				sender = app
			}
		}
	case webhook.NotifyTypeWebhook:
		if m.Conf.Webhook != nil {
			sender = webhook.NewWebhook(
				m.Conf.Webhook.URL,
				m.Conf.Webhook.Timeout,
				m.Conf.Webhook.Headers,
			)
		}
	default:
		err = fmt.Errorf("不支持的通知渠道: %s", channel)
	}
	if sender == nil && err == nil {
		err = fmt.Errorf("渠道 %s 配置不存在或无效", channel)
	}
	if err != nil {
		r.Error = result.PtrOf(err.Error())
		r.CostMs = time.Since(startTime).Milliseconds()
		return r
	}

	var sendResult *result.SendResult
	if contextSender, ok := sender.(notify.ContextSender); ok {
		sendResult, err = contextSender.SendContext(ctx, to, title, content)
	} else {
		sendResult, err = sender.Send(to, title, content)
	}
	if err != nil {
		r.Error = result.PtrOf(err.Error())
		r.CostMs = time.Since(startTime).Milliseconds()
		return r
	}
	if sendResult == nil {
		r.Error = result.PtrOf("empty send result")
		r.CostMs = time.Since(startTime).Milliseconds()
		return r
	}
	sendResult.CostMs = time.Since(startTime).Milliseconds()
	return sendResult
}
