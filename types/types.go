package types

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const KvNotifyName = "notify"

// NotifyConfig 通知系统配置结构体
type NotifyConfig struct {
	Channels []string     `json:"channels" yaml:"channels"`
	Email    *EmailConfig `json:"email" yaml:"email"`
	Lark     *Lark        `json:"lark" yaml:"lark"`
	Ding     *DingDing    `json:"dingding" yaml:"dingding"`
	Wecom    *WecomConfig `json:"wecom" yaml:"wecom"`
	Sms      *SmsConfig   `json:"sms" yaml:"sms"`
	Webhook  *Webhook     `json:"webhook" yaml:"webhook"`
}

// EmailConfig 邮件配置
type EmailConfig struct {
	// SMTP 服务器地址， QQ邮箱是smtp.qq.com
	SMTPServer string `json:"smtpServer" yaml:"smtpServer"`
	// SMTP端口 QQ邮箱是25
	SMTPPort int    `json:"smtpPort" yaml:"smtpPort"`
	From     string `json:"from" yaml:"from"`
	TLS      bool   `json:"tls" yaml:"tls"`
	// 发件人账号
	Username string `json:"username" yaml:"username"`
	// 发件人密码，QQ邮箱这里配置授权码
	Password string `json:"password" yaml:"password"`
}

// WecomConfig 企业微信配置
// Mention 群机器人 @ 成员配置：用户 ID、手机号与 @所有人。
type Mention struct {
	AtUserIDs []string `json:"at_user_ids,omitempty" yaml:"at_user_ids,omitempty"`
	AtMobiles []string `json:"at_mobiles,omitempty" yaml:"at_mobiles,omitempty"`
	AtAll     bool     `json:"at_all,omitempty" yaml:"at_all,omitempty"`
}

// Normalize 去除空白与重复值并限制数量，避免渠道协议字段超限。
func (m Mention) Normalize() Mention {
	return Mention{
		AtUserIDs: normalizeMentionValues(m.AtUserIDs),
		AtMobiles: normalizeMentionValues(m.AtMobiles),
		AtAll:     m.AtAll,
	}
}

func (m Mention) Empty() bool {
	return len(m.AtUserIDs) == 0 && len(m.AtMobiles) == 0 && !m.AtAll
}

var (
	mentionUserIDPattern = regexp.MustCompile(`^[A-Za-z0-9_@.:\-]{1,128}$`)
	mentionMobilePattern = regexp.MustCompile(`^[0-9+\-]{3,32}$`)
)

// Validate 校验 @ 成员配置的数量与格式，避免把非法标识写入渠道协议。
func (m Mention) Validate() error {
	if len(m.AtUserIDs) > 20 || len(m.AtMobiles) > 20 {
		return fmt.Errorf("mention list exceeds 20 entries")
	}
	for _, userID := range m.AtUserIDs {
		value := strings.TrimSpace(userID)
		if value == "" || !mentionUserIDPattern.MatchString(value) {
			return fmt.Errorf("invalid mention user id: %q", userID)
		}
	}
	for _, mobile := range m.AtMobiles {
		value := strings.TrimSpace(mobile)
		if value == "" || !mentionMobilePattern.MatchString(value) {
			return fmt.Errorf("invalid mention mobile: %q", mobile)
		}
	}
	return nil
}

func normalizeMentionValues(values []string) []string {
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

type WecomConfig struct {
	URL            string  `json:"url" yaml:"url"`
	APIBaseURL     string  `json:"api_base_url,omitempty" yaml:"api_base_url,omitempty"`
	CorpID         string  `json:"corp_id" yaml:"corp_id"`
	AgentID        int     `json:"agent_id" yaml:"agent_id"`
	Secret         string  `json:"secret" yaml:"secret"`
	AddrBookSecret string  `json:"addr_book_secret" yaml:"addr_book_secret"`
	Receivers      string  `json:"receivers" yaml:"receivers"`
	MsgType        string  `json:"msg_type" yaml:"msg_type"`
	Mentions       Mention `json:"mentions" yaml:"mentions"`
}

type Lark struct {
	MsgType    string  `json:"msg_type" yaml:"msg_type"`
	WebhookUrl string  `json:"webhook_url" yaml:"webhook_url"`
	Secret     string  `json:"secret" yaml:"secret"`
	Mentions   Mention `json:"mentions" yaml:"mentions"`
}

type DingDing struct {
	MsgType    string  `json:"msg_type" yaml:"msg_type"`
	WebhookUrl string  `json:"webhook_url" yaml:"webhook_url"`
	Secret     string  `json:"secret" yaml:"secret"`
	Mentions   Mention `json:"mentions" yaml:"mentions"`
}

// SmsConfig 短信配置
type SmsConfig struct {
	Type            string `json:"type,omitempty" yaml:"type"`
	Host            string `json:"host" yaml:"host"`
	AccessKeyId     string `json:"access_key_id" yaml:"access_key_id"`         // 访问密钥ID
	AccessKeySecret string `json:"access_key_secret" yaml:"access_key_secret"` // 访问密钥
	TemplateCode    string `json:"template_code" yaml:"template_code"`
	SignName        string `json:"sign_name" yaml:"sign_name"`
}

// Webhook represents a webhook notification configuration
type Webhook struct {
	URL     string            `json:"url" yaml:"url"`
	Timeout time.Duration     `json:"timeout" yaml:"timeout"`
	Headers map[string]string `json:"headers" yaml:"headers"`
}

type NotifyToId struct {
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Wecom   string `json:"wecom"`
	Ding    string `json:"ding"`
	Lark    string `json:"lark"`
	Webhook string `json:"webhook"`
}

type NotifyToIds []NotifyToId

func (s *NotifyToIds) GetToTagList(sender string) []string {
	var tags []string
	for _, n := range *s {
		tag := ""
		switch sender {
		case "email":
			tag = n.Email
		case "sms":
			tag = n.Phone
		case "wecom":
			tag = n.Wecom
		case "lark":
			tag = n.Lark
		case "dingding":
			tag = n.Ding
		case "webhook":
			tag = n.Webhook
		}
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}
