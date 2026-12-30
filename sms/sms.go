package sms

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dysmsapi20170525 "github.com/alibabacloud-go/dysmsapi-20170525/v4/client"
	util "github.com/alibabacloud-go/tea-utils/v2/service"
	"github.com/alibabacloud-go/tea/tea"
	log "github.com/sirupsen/logrus"

	"github.com/v-mars/notify/result"
	"github.com/v-mars/notify/types"
)

func GenSign(secret string, timestamp int64) (string, error) {
	//timestamp + key 做sha256, 再进行base64 encode
	stringToSign := fmt.Sprintf("%v", timestamp) + "\n" + secret
	var data []byte
	h := hmac.New(sha256.New, []byte(stringToSign))
	_, err := h.Write(data)
	if err != nil {
		return "", err
	}
	signature := base64.StdEncoding.EncodeToString(h.Sum(nil))
	return signature, nil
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

// SmsConf alarm conf
type SmsConf struct {
	Gw string `json:"gw"`
	types.SmsConfig
	SendMsg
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
	PhoneNumbers  string `json:"PhoneNumbers"`  // 支持向不同的手机号码发送短信，手机号码之间以半角逗号（,）分隔。上限为 1000 个手机号码。批量发送相对于单条发送，及时性稍有延迟。验证码类型的短信，建议单条发送。
	SignName      string `json:"SignName"`      // 短信签名名称
	TemplateCode  string `json:"TemplateCode"`  // 短信模板 Code。
	TemplateParam string `json:"TemplateParam"` // 短信模板变量对应的实际值。支持传入多个参数。{"name":"张三","number":"1390000****"}
}

// NewSms init a sms send conf
func NewSms(host, accessKeyId, accessKeySecret, SignName, templateCode string) *SmsConf {
	d := SmsConf{
		SmsConfig: types.SmsConfig{
			Host:            host,
			AccessKeyId:     accessKeyId,
			AccessKeySecret: accessKeySecret,
			SignName:        SignName,
			TemplateCode:    templateCode,
		},
		SendMsg: SendMsg{
			SignName:     SignName,
			TemplateCode: templateCode,
		},
	}

	return &d
}

// Send to notify tos is phone number content: {"name":"张三","number":"1390000****"}
func (d *SmsConf) Send(tos []string, title string, content string) (*result.SendResult, error) {
	return d.SendContext(context.Background(), tos, title, content)
}

// SendContext 支持上下文取消与超时的短信发送。
func (d *SmsConf) SendContext(ctx context.Context, tos []string, title string, content string) (sendResult *result.SendResult, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeSms,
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
	if d == nil {
		err = fmt.Errorf("sms sender is nil")
		return sendResult, err
	}
	if err = ctx.Err(); err != nil {
		return sendResult, err
	}
	if len(tos) == 0 || strings.TrimSpace(tos[0]) == "" {
		err = fmt.Errorf("没有有效的短信接收人")
		return sendResult, err
	}
	if d.Gw == "tencent" {
		return sendResult, d.TencentSenderContext(ctx, tos, title, content)
	}
	return sendResult, d.AliYunSenderContext(ctx, tos, title, content)
}

// TencentSender 保留旧入口，内部使用阿里云兼容的短信 API 实现。
func (d *SmsConf) TencentSender(tos []string, title string, content string) error {
	return d.TencentSenderContext(context.Background(), tos, title, content)
}

// TencentSenderContext 支持上下文的短信发送。
func (d *SmsConf) TencentSenderContext(ctx context.Context, tos []string, title string, content string) error {
	return d.sendAliyun(ctx, tos, content)
}

func (d *SmsConf) AliYunSender(tos []string, title string, content string) error {
	return d.AliYunSenderContext(context.Background(), tos, title, content)
}

// AliYunSenderContext 支持上下文的短信发送。
func (d *SmsConf) AliYunSenderContext(ctx context.Context, tos []string, title string, content string) error {
	return d.sendAliyun(ctx, tos, content)
}

func (d *SmsConf) sendAliyun(ctx context.Context, tos []string, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	client, err := d.NewAliYunClient()
	if err != nil {
		return err
	}
	sendSmsRequest := &dysmsapi20170525.SendSmsRequest{
		SignName:      &d.SmsConfig.SignName,
		TemplateCode:  &d.SmsConfig.TemplateCode,
		PhoneNumbers:  tea.String(strings.Join(tos, ",")),
		TemplateParam: tea.String(content),
	}
	runtimeOptions := &util.RuntimeOptions{}
	if deadline, ok := ctx.Deadline(); ok {
		seconds := int(time.Until(deadline).Seconds())
		if seconds < 1 {
			seconds = 1
		}
		runtimeOptions.ConnectTimeout = &seconds
		runtimeOptions.ReadTimeout = &seconds
	}
	tryErr := func() (_e error) {
		defer func() {
			if r := tea.Recover(recover()); r != nil {
				_e = r
			}
		}()
		_, sendErr := client.SendSmsWithOptions(sendSmsRequest, runtimeOptions)
		return sendErr
	}()
	if tryErr != nil {
		var sdkErr = &tea.SDKError{}
		if typed, ok := tryErr.(*tea.SDKError); ok {
			sdkErr = typed
		} else {
			sdkErr.Message = tea.String(tryErr.Error())
		}
		var data interface{}
		decoder := json.NewDecoder(strings.NewReader(tea.StringValue(sdkErr.Data)))
		_ = decoder.Decode(&data)
		if m, ok := data.(map[string]interface{}); ok {
			if recommend, has := m["Recommend"]; has {
				log.Info(recommend)
			}
		}
		if message, assertErr := util.AssertAsString(sdkErr.Message); assertErr == nil && message != nil && *message != "" {
			return fmt.Errorf("%s", *message)
		}
		return tryErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

// Description:
//
// 使用AK&SK初始化账号Client
//
// @return Client
//
// @throws Exception
func (d *SmsConf) NewAliYunClient() (_result *dysmsapi20170525.Client, _err error) {
	config := &openapi.Config{
		AccessKeyId:     tea.String(d.AccessKeyId),
		AccessKeySecret: tea.String(d.AccessKeySecret),
	}
	host := strings.TrimSpace(d.Host)
	if strings.Contains(host, "://") {
		parsed, err := url.Parse(host)
		if err != nil || parsed.Host == "" {
			return nil, fmt.Errorf("invalid sms host: %s", d.Host)
		}
		config.Protocol = tea.String(parsed.Scheme)
		config.Endpoint = tea.String(parsed.Host)
	} else {
		config.Protocol = tea.String("https")
		config.Endpoint = tea.String(host)
	}
	_result = &dysmsapi20170525.Client{}
	_result, _err = dysmsapi20170525.NewClient(config)
	return _result, _err
}

const NotifyTypeSms = "sms"

func (d *SmsConf) ChannelType() string {
	return NotifyTypeSms
}
