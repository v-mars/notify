package dingding

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/v-mars/notify"
	"github.com/v-mars/notify/result"
	"github.com/v-mars/notify/types"
)

// getsign generate a sign when secure level is needsign
func getsign(secret string, now string) string {
	signstr := now + "\n" + secret
	h := hmac.New(sha256.New, []byte(secret))
	_, _ = h.Write([]byte(signstr))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// Secrue dingding secrue setting
// pls reading https://ding-doc.dingtalk.com/doc#/serverapi2/qf2nxq
type Secrue int

const (
	// CustomKey Custom keywords
	CustomKey Secrue = iota + 1
	// Sign need sign up
	Sign
	// IPCdir IP addres
	IPCdir
)

// Ding dingding alarm conf
type Ding struct {
	types.DingDing
	sl     Secrue
	Result *result.SendResult
	Data   any
	Client *http.Client
}

// Result post resp
type Result struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

type text struct {
	Content string `json:"content"`
}

type markdown struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type at struct {
	AtMobiles []string `json:"atMobiles,omitempty"`
	AtUserIds []string `json:"atUserIds,omitempty"`
	IsAtAll   bool     `json:"isAtAll,omitempty"`
}

// SendMsg post json data
type SendMsg struct {
	MsgType  string    `json:"msgtype"`
	Markdown *markdown `json:"markdown,omitempty"`
	Text     any       `json:"text,omitempty"`
	At       *at       `json:"at,omitempty"`
}

// NewDing init a Dingding send conf
func NewDing(webhookurl string, sl Secrue, secret string) *Ding {
	return &Ding{
		DingDing: types.DingDing{
			MsgType:    "text",
			WebhookUrl: webhookurl,
			Secret:     secret,
		},
		sl: sl,
	}
}

func (d *Ding) ChannelType() string { return NotifyTypeDingDing }

func (d *Ding) Send(tos []string, title string, content string) (*result.SendResult, error) {
	return d.SendContext(context.Background(), tos, title, content)
}

func (d *Ding) SendContext(ctx context.Context, tos []string, title string, content string) (sendResult *result.SendResult, err error) {
	if d == nil {
		err = fmt.Errorf("钉钉发送器未初始化")
		return &result.SendResult{ChannelType: NotifyTypeDingDing, Success: false, Error: result.PtrOf(err.Error())}, err
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeDingDing,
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
		if d != nil {
			d.Result = sendResult
		}
	}()
	if strings.TrimSpace(d.WebhookUrl) == "" {
		err = fmt.Errorf("钉钉 Webhook URL 不能为空")
		return sendResult, err
	}

	combined := types.Mention{AtUserIDs: d.Mentions.AtUserIDs, AtMobiles: mergeValues(tos, d.Mentions.AtMobiles), AtAll: d.Mentions.AtAll}
	if err = combined.Validate(); err != nil {
		return sendResult, err
	}
	mention := combined.Normalize()
	atMobiles := mention.AtMobiles
	mentionText := dingTalkMentionText(atMobiles, mention.AtUserIDs, mention.AtAll)
	body := content
	if mentionText != "" {
		if strings.TrimSpace(body) == "" {
			body = mentionText
		} else {
			body = strings.TrimSpace(body) + "\n" + mentionText
		}
	}
	msgType := strings.ToLower(strings.TrimSpace(d.MsgType))
	if msgType == "" {
		msgType = "text"
	}
	payload := SendMsg{MsgType: msgType}
	switch msgType {
	case "markdown":
		payload.Markdown = &markdown{Title: title, Text: body}
		if d.Data != nil {
			payload.Text = d.Data
		}
	case "text":
		if d.Data != nil {
			payload.Text = d.Data
		} else {
			payload.Text = text{Content: title + "\n" + body + "\n"}
		}
	default:
		err = fmt.Errorf("不支持的钉钉消息类型: %s", msgType)
		return sendResult, err
	}
	if len(atMobiles) > 0 || len(mention.AtUserIDs) > 0 || mention.AtAll {
		payload.At = &at{AtMobiles: atMobiles, AtUserIds: mention.AtUserIDs, IsAtAll: mention.AtAll}
	}

	reqUrl := d.WebhookUrl
	if d.sl == Sign && len(d.Secret) > 0 {
		now := strconv.FormatInt(time.Now().UnixNano()/1e6, 10)
		parsed, parseErr := url.Parse(reqUrl)
		if parseErr != nil {
			err = parseErr
			return sendResult, err
		}
		query := parsed.Query()
		query.Set("timestamp", now)
		query.Set("sign", getsign(d.Secret, now))
		parsed.RawQuery = query.Encode()
		reqUrl = parsed.String()
	}
	client := d.Client
	if client == nil {
		client = &http.Client{Timeout: notify.DefaultTimeout}
	}
	resp, err := notify.JSONPostContext(ctx, http.MethodPost, reqUrl, payload, client, nil)
	if err != nil {
		return sendResult, err
	}
	res := Result{}
	if err = json.Unmarshal(resp, &res); err != nil {
		return sendResult, err
	}
	if res.ErrCode != 0 {
		err = fmt.Errorf("钉钉发送失败: errcode=%d errmsg=%s", res.ErrCode, res.ErrMsg)
		return sendResult, err
	}
	return sendResult, nil
}

func dingTalkMentionText(mobiles, userIDs []string, atAll bool) string {
	tokens := make([]string, 0, len(mobiles)+len(userIDs)+1)
	for _, mobile := range mobiles {
		tokens = append(tokens, "@"+mobile)
	}
	for _, userID := range userIDs {
		tokens = append(tokens, "@"+userID)
	}
	if atAll {
		tokens = append(tokens, "@所有人")
	}
	return strings.Join(tokens, " ")
}

func mergeValues(primary, extra []string) []string {
	if len(primary) == 0 && len(extra) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(primary)+len(extra))
	values := make([]string, 0, len(primary)+len(extra))
	for _, list := range [][]string{primary, extra} {
		for _, value := range list {
			value = strings.TrimSpace(value)
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			values = append(values, value)
			if len(values) >= 20 {
				return values
			}
		}
	}
	return values
}

const NotifyTypeDingDing = "dingding"
