package lark

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/v-mars/notify"
	"github.com/v-mars/notify/result"
	"github.com/v-mars/notify/types"
)

func GenSign(secret string, timestamp int64) (string, error) {
	// 飞书加签：以 timestamp + "\n" + secret 为密钥，对空消息做 HmacSHA256。
	stringToSign := fmt.Sprintf("%v", timestamp) + "\n" + secret
	h := hmac.New(sha256.New, []byte(stringToSign))
	if _, err := h.Write(nil); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(h.Sum(nil)), nil
}

type Secure uint

const (
	// CustomKey Custom keywords
	CustomKey Secure = iota + 1
	// Sign need sign up
	Sign
	// IPCdir IP addres
	IPCdir
)

// Lark alarm conf
type Lark struct {
	types.Lark
	Sl           Secure `json:"sl"`
	Result       *result.SendResult
	TitleTag     string
	Subtitle     string
	CardTemplate string // 卡片颜色主题：red, blue, green, orange 等
	ElementsTag  string
	Client       *http.Client
}

// Result post resp
type Result struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

type Content struct {
	Text string `json:"text"`
}

// SendMsg post json data
type SendMsg struct {
	Timestamp string         `json:"timestamp,omitempty"`
	Sign      string         `json:"sign,omitempty"`
	MsgType   string         `json:"msg_type"`
	Content   *Content       `json:"content,omitempty"`
	Card      map[string]any `json:"card,omitempty"`
}

// NewLark init a Lark send conf
func NewLark(webHookUrl string, sl Secure, secret string) *Lark {
	return &Lark{
		Lark: types.Lark{
			MsgType:    "text",
			Secret:     secret,
			WebhookUrl: webHookUrl,
		},
		Sl:           sl,
		TitleTag:     "plain_text",
		CardTemplate: "blue",
		ElementsTag:  "lark_md",
	}
}

func (d *Lark) ChannelType() string { return NotifyTypeLark }

func (d *Lark) Send(to []string, title string, content string) (*result.SendResult, error) {
	return d.SendContext(context.Background(), to, title, content)
}

func (d *Lark) SendContext(ctx context.Context, to []string, title string, content string) (sendResult *result.SendResult, err error) {
	if d == nil {
		err = fmt.Errorf("飞书发送器未初始化")
		return &result.SendResult{ChannelType: NotifyTypeLark, Success: false, Error: result.PtrOf(err.Error())}, err
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeLark,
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
		d.Result = sendResult
	}()
	if strings.TrimSpace(d.WebhookUrl) == "" {
		err = fmt.Errorf("飞书 Webhook URL 不能为空")
		return sendResult, err
	}

	if err = d.Mentions.Validate(); err != nil {
		return sendResult, err
	}
	mention := d.Mentions.Normalize()
	msgType := strings.ToLower(strings.TrimSpace(d.MsgType))
	if msgType == "" {
		msgType = "text"
	}
	payload := SendMsg{MsgType: msgType}
	if len(d.Secret) > 0 {
		timestamp := time.Now().Unix()
		if payload.Sign, err = GenSign(d.Secret, timestamp); err != nil {
			return sendResult, err
		}
		payload.Timestamp = strconv.FormatInt(timestamp, 10)
	}

	switch msgType {
	case "interactive", "card":
		payload.MsgType = "interactive"
		cardContent := content
		if mentions := cardMentions(mention); mentions != "" {
			cardContent = strings.TrimSpace(mentions + "\n" + cardContent)
		}
		titleTag := d.TitleTag
		if titleTag == "" {
			titleTag = "plain_text"
		}
		elementsTag := d.ElementsTag
		if elementsTag == "" {
			elementsTag = "lark_md"
		}
		header := map[string]any{
			"title": map[string]any{
				"tag":     titleTag,
				"content": title,
			},
			"template": d.CardTemplate,
		}
		if strings.TrimSpace(d.Subtitle) != "" {
			header["subtitle"] = map[string]any{
				"tag":     titleTag,
				"content": d.Subtitle,
			}
		}
		payload.Card = map[string]any{
			"header": header,
			"elements": []any{
				map[string]any{
					"tag": "div",
					"text": map[string]any{
						"tag":     elementsTag,
						"content": cardContent,
					},
				},
			},
		}
	case "text", "":
		payload.MsgType = "text"
		text := title + "\n" + content
		if mentions := textMentions(mention); mentions != "" {
			text = strings.TrimSpace(text) + "\n" + mentions
		}
		payload.Content = &Content{Text: text}
	default:
		err = fmt.Errorf("不支持的飞书消息类型: %s", msgType)
		return sendResult, err
	}

	client := d.Client
	if client == nil {
		client = &http.Client{Timeout: notify.DefaultTimeout}
	}
	resp, err := notify.JSONPostContext(ctx, http.MethodPost, d.WebhookUrl, payload, client, nil)
	if err != nil {
		return sendResult, err
	}
	res := Result{}
	if err = json.Unmarshal(resp, &res); err != nil {
		return sendResult, err
	}
	if res.Code != 0 {
		err = fmt.Errorf("飞书发送失败: errcode=%d errmsg=%s", res.Code, res.Msg)
		return sendResult, err
	}
	return sendResult, nil
}

func textMentions(mention types.Mention) string {
	tokens := make([]string, 0, len(mention.AtUserIDs)+1)
	for _, userID := range mention.AtUserIDs {
		tokens = append(tokens, `<at user_id="`+userID+`"></at>`)
	}
	if mention.AtAll {
		tokens = append(tokens, `<at user_id="all">所有人</at>`)
	}
	return strings.Join(tokens, " ")
}

func cardMentions(mention types.Mention) string {
	tokens := make([]string, 0, len(mention.AtUserIDs)+1)
	for _, userID := range mention.AtUserIDs {
		tokens = append(tokens, "<at id="+userID+"></at>")
	}
	if mention.AtAll {
		tokens = append(tokens, "<at id=all></at>")
	}
	return strings.Join(tokens, " ")
}

const NotifyTypeLark = "lark"
