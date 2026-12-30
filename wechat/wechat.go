package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/v-mars/notify"
	"github.com/v-mars/notify/result"
	"github.com/v-mars/notify/types"
)

const defaultWecomAPIBaseURL = "https://qyapi.weixin.qq.com"

var (
	MsgTypeText     = "text"
	MsgTypeTextCard = "textcard"
	MsgTypeMarkdown = "markdown"
)

//"textcard": map[string]interface{}{
//"title":       title,
//"description": description,
//"url":         url,
//"btntext":     btntxt,
//},

// Err 微信返回错误
type Err struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

// AccessToken 微信企业号请求Token
type accessToken struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	Err
	ExpiresInTime time.Time
}

// Wecom 微信企业号应用配置信息
type Wecom struct {
	types.WecomConfig
	TextCard       map[string]interface{} `json:"textcard"`
	Token          accessToken
	toParty, toTag []string
	MsgType        string
	mu             sync.Mutex
	Client         *http.Client
}

// Result 发送消息返回结果
type Result struct {
	Err
	InvalidUser  string `json:"invaliduser"`
	InvalidParty string `json:"infvalidparty"`
	InvalidTag   string `json:"invalidtag"`
}

// Content 文本消息内容
type Content struct {
	Content string `json:"content"`
}

// Message 消息主体参数
type Message struct {
	ToUser   string                 `json:"touser"`
	ToParty  string                 `json:"toparty"`
	ToTag    string                 `json:"totag"`
	MsgType  string                 `json:"msgtype"`
	AgentID  int                    `json:"agentid"`
	Text     Content                `json:"text"`
	Markdown Content                `json:"markdown"`
	TextCard map[string]interface{} `json:"textcard"`
}

// NewWeChat init wechat notidy
func NewWeChat(cropID string, agentID int, agentSecret string,
	msgTextCard map[string]interface{}, toParty, toTag []string) *Wecom {
	return &Wecom{
		WecomConfig: types.WecomConfig{
			CorpID:  cropID,
			AgentID: agentID,
			Secret:  agentSecret,
		},
		TextCard: msgTextCard,
		toParty:  toParty,
		toTag:    toTag,
		MsgType:  MsgTypeText,
	}
}

// Send format send msg to Message
func (c *Wecom) Send(tos []string, title, content string) (*result.SendResult, error) {
	return c.SendContext(context.Background(), tos, title, content)
}

// SendContext 支持上下文取消与超时的应用消息发送。
func (c *Wecom) SendContext(ctx context.Context, tos []string, title, content string) (sendResult *result.SendResult, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeWecom,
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
	if c == nil {
		err = fmt.Errorf("企业微信发送器未初始化")
		return sendResult, err
	}
	msg := Message{
		ToUser:  strings.Join(tos, "|"),
		ToParty: strings.Join(c.toParty, "|"),
		ToTag:   strings.Join(c.toTag, "|"),
		MsgType: c.MsgType,
		Markdown: Content{
			Content: title + "\n" + content,
		},
		TextCard: c.TextCard,
		Text: Content{
			Content: title + "\n" + content,
		},
		AgentID: c.AgentID,
	}
	if err = c.sendContext(ctx, msg); err != nil {
		return sendResult, err
	}
	return sendResult, nil
}

func (c *Wecom) SendV2(tos, toParty, toTag []string, title, content string, msgTextCard map[string]interface{}) (*result.SendResult, error) {
	return c.SendV2Context(context.Background(), tos, toParty, toTag, title, content, msgTextCard)
}

// SendV2Context 支持上下文的 SendV2。
func (c *Wecom) SendV2Context(ctx context.Context, tos, toParty, toTag []string, title, content string, msgTextCard map[string]interface{}) (sendResult *result.SendResult, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeWecom,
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
	if c == nil {
		err = fmt.Errorf("企业微信发送器未初始化")
		return sendResult, err
	}
	msg := Message{
		ToUser:  strings.Join(tos, "|"),
		ToParty: strings.Join(toParty, "|"),
		ToTag:   strings.Join(toTag, "|"),
		MsgType: c.MsgType,
		Markdown: Content{
			Content: title + "\n" + content,
		},
		TextCard: msgTextCard,
		Text: Content{
			Content: title + "\n" + content,
		},
		AgentID: c.AgentID,
	}
	if err = c.sendContext(ctx, msg); err != nil {
		return sendResult, err
	}
	return sendResult, nil
}

// sendContext 发送信息
func (c *Wecom) sendContext(ctx context.Context, msg Message) error {
	if err := c.ensureAccessToken(ctx); err != nil {
		return err
	}

	endpoint := c.apiBaseURL() + "/cgi-bin/message/send?access_token=" + url.QueryEscape(c.Token.AccessToken)
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: notify.DefaultTimeout}
	}
	resultByte, err := notify.JSONPostContext(ctx, http.MethodPost, endpoint, msg, client, nil)
	if err != nil {
		return fmt.Errorf("请求微信接口失败: %w", err)
	}
	r := Result{}
	err = json.Unmarshal(resultByte, &r)
	if err != nil {
		err = errors.New("解析微信接口返回数据失败: " + err.Error())
		return err
	}

	if r.ErrCode != 0 {
		err = errors.New("发送消息失败: " + r.ErrMsg)
		return err

	}

	if r.InvalidUser != "" || r.InvalidTag != "" || r.InvalidParty != "" {
		err = fmt.Errorf("消息发送成功, 但是有部分目标无法送达: %s %s %s", r.InvalidUser, r.InvalidParty, r.InvalidTag)
		return err
	}
	return nil
}

func (c *Wecom) SetMsgType(msgType string) {
	c.MsgType = msgType
}

func (c *Wecom) apiBaseURL() string {
	base := strings.TrimSpace(c.WecomConfig.APIBaseURL)
	if base == "" {
		base = defaultWecomAPIBaseURL
	}
	return strings.TrimRight(base, "/")
}

// ensureAccessToken 生成或复用会话 token；并发调用时串行刷新，避免重复请求。
func (c *Wecom) ensureAccessToken(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Token.AccessToken != "" && time.Now().Before(c.Token.ExpiresInTime) {
		return nil
	}
	token, err := c.fetchAccessToken(ctx)
	if err != nil {
		return err
	}
	c.Token = token
	expiresIn := token.ExpiresIn - 1000
	if expiresIn <= 0 {
		expiresIn = 60
	}
	c.Token.ExpiresInTime = time.Now().Add(time.Duration(expiresIn) * time.Second)
	return nil
}

func (c *Wecom) fetchAccessToken(ctx context.Context) (TokenSession accessToken, err error) {
	values := url.Values{}
	values.Set("corpid", c.CorpID)
	values.Set("corpsecret", c.Secret)
	accessURL := c.apiBaseURL() + "/cgi-bin/gettoken?" + values.Encode()
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: notify.DefaultTimeout}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, accessURL, nil)
	if err != nil {
		return
	}
	response, err := client.Do(request)
	if err != nil {
		return
	}
	defer response.Body.Close()
	res, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return TokenSession, &notify.HTTPStatusError{StatusCode: response.StatusCode, Body: string(res)}
	}
	if err = json.Unmarshal(res, &TokenSession); err != nil {
		return
	}
	if TokenSession.ExpiresIn == 0 || TokenSession.AccessToken == "" {
		err = fmt.Errorf("获取微信token失败: errcode=%v errmsg=%v", TokenSession.ErrCode, TokenSession.ErrMsg)
		return
	}
	return TokenSession, nil
}

const NotifyTypeWecom = "wecom"

func (c *Wecom) ChannelType() string {
	return NotifyTypeWecom
}
