package wechat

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

// GroupRobot 企业微信群机器人 Webhook 发送器。
type GroupRobot struct {
	WebhookURL string
	MsgType    string // text 或 markdown，默认 markdown
	Mentions   types.Mention
	Client     *http.Client
}

func NewGroupRobot(webhookURL string) *GroupRobot {
	return &GroupRobot{WebhookURL: webhookURL, MsgType: MsgTypeMarkdown}
}

func (g *GroupRobot) ChannelType() string { return NotifyTypeWecom }

func (g *GroupRobot) SetMsgType(msgType string) { g.MsgType = msgType }

func (g *GroupRobot) Send(to []string, title string, content string) (*result.SendResult, error) {
	return g.SendContext(context.Background(), to, title, content)
}

func (g *GroupRobot) SendContext(ctx context.Context, to []string, title string, content string) (sendResult *result.SendResult, err error) {
	if g == nil {
		err = fmt.Errorf("企业微信机器人发送器未初始化")
		return &result.SendResult{ChannelType: NotifyTypeWecom, Success: false, Error: result.PtrOf(err.Error())}, err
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
	if strings.TrimSpace(g.WebhookURL) == "" {
		err = fmt.Errorf("企业微信机器人 Webhook URL 不能为空")
		return sendResult, err
	}

	combined := types.Mention{
		AtUserIDs: mergeMentionValues(to, g.Mentions.AtUserIDs),
		AtMobiles: g.Mentions.AtMobiles,
		AtAll:     g.Mentions.AtAll,
	}
	if err = combined.Validate(); err != nil {
		return sendResult, err
	}
	mention := combined.Normalize()
	msgType := strings.ToLower(strings.TrimSpace(g.MsgType))
	if msgType == "" {
		msgType = MsgTypeMarkdown
	}
	payload := map[string]any{}
	switch msgType {
	case MsgTypeText:
		payload["msgtype"] = MsgTypeText
		payload["text"] = map[string]string{"content": joinTitleContent(title, content)}
		if mentioned := groupRobotMentionedList(mention); len(mentioned) > 0 {
			payload["mentioned_list"] = mentioned
		}
		if mobiles := normalizedValues(mention.AtMobiles); len(mobiles) > 0 {
			payload["mentioned_mobile_list"] = mobiles
		}
	case MsgTypeMarkdown:
		markdownContent := content
		if strings.TrimSpace(title) != "" {
			markdownContent = "**" + title + "**\n" + content
		}
		if mentions := groupRobotMarkdownMentions(mention); mentions != "" {
			markdownContent = strings.TrimSpace(markdownContent + "\n" + mentions)
		}
		payload["msgtype"] = MsgTypeMarkdown
		payload["markdown"] = map[string]string{"content": markdownContent}
	default:
		err = fmt.Errorf("不支持的企业微信消息类型: %s", msgType)
		return sendResult, err
	}

	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: notify.DefaultTimeout}
	}
	resp, err := notify.JSONPostContext(ctx, http.MethodPost, g.WebhookURL, payload, client, nil)
	if err != nil {
		return sendResult, err
	}
	res := Err{}
	if err = json.Unmarshal(resp, &res); err != nil {
		return sendResult, err
	}
	if res.ErrCode != 0 {
		err = fmt.Errorf("企业微信发送失败: errcode=%d errmsg=%s", res.ErrCode, res.ErrMsg)
		return sendResult, err
	}
	return sendResult, nil
}

func joinTitleContent(title, content string) string {
	if strings.TrimSpace(title) == "" {
		return content
	}
	if content == "" {
		return title
	}
	return title + "\n" + content
}

func groupRobotMentionedList(mention types.Mention) []string {
	items := normalizedValues(mention.AtUserIDs)
	if mention.AtAll {
		items = append(items, "@all")
	}
	return items
}

func groupRobotMarkdownMentions(mention types.Mention) string {
	tokens := make([]string, 0, len(mention.AtUserIDs)+1)
	for _, userID := range normalizedValues(mention.AtUserIDs) {
		tokens = append(tokens, "<@"+userID+">")
	}
	if mention.AtAll {
		tokens = append(tokens, "<@all>")
	}
	return strings.Join(tokens, " ")
}

func normalizedValues(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(values))
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		cleaned = append(cleaned, value)
		if len(cleaned) >= 20 {
			break
		}
	}
	return cleaned
}

func mergeMentionValues(primary, extra []string) []string {
	return normalizedValues(append(append([]string{}, primary...), extra...))
}
