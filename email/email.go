package email

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/v-mars/notify"
	"github.com/v-mars/notify/result"
)

// SMTP is email conf
type SMTP struct {
	SMTPHost   string
	Port       int
	Username   string
	Password   string
	From       string
	TLS        bool
	Anonymous  bool
	SkipVerify bool
}

// NewSMTP return a tls Smtp
func NewSMTP(smtphost string, port int, username, password, from string, tls, anonymous, skipVerify bool) notify.Sender {
	return &SMTP{
		SMTPHost:   smtphost,
		Username:   username,
		Password:   password,
		From:       from,
		TLS:        tls,
		Port:       port,
		Anonymous:  anonymous,
		SkipVerify: skipVerify,
	}
}

// Send send email to user
func (s *SMTP) Send(tos []string, title, content string) (*result.SendResult, error) {
	return s.SendContext(context.Background(), tos, title, content)
}

// SendContext 支持上下文取消与超时的邮件发送。
func (s *SMTP) SendContext(ctx context.Context, tos []string, title, content string) (sendResult *result.SendResult, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sendResult = &result.SendResult{
		ChannelType:  NotifyTypeEmail,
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
	if s == nil {
		err = fmt.Errorf("smtp sender is nil")
		return sendResult, err
	}
	if err = ctx.Err(); err != nil {
		return sendResult, err
	}
	if strings.TrimSpace(s.SMTPHost) == "" {
		err = fmt.Errorf("address is necessary")
		return sendResult, err
	}
	var safeTos []string
	for _, to := range tos {
		if validateFormat(to) != nil {
			continue
		}
		safeTos = append(safeTos, to)
	}
	if len(safeTos) == 0 {
		err = fmt.Errorf("没有有效的邮件接收人")
		return sendResult, err
	}

	toAddr := strings.Join(safeTos, ";")
	b64 := base64.StdEncoding
	fromAddr := strings.TrimSpace(s.From)
	if fromAddr == "" {
		fromAddr = s.Username
	}
	header := make(map[string]string)
	header["From"] = fromAddr
	header["To"] = toAddr
	header["Subject"] = fmt.Sprintf("=?UTF-8?B?%s?=", b64.EncodeToString([]byte(title)))
	header["MIME-Version"] = "1.0"
	header["Content-Type"] = "text/plain; charset=UTF-8"
	header["Content-Transfer-Encoding"] = "base64"
	message := ""
	for k, v := range header {
		message += fmt.Sprintf("%s: %s\r\n", k, v)
	}
	message += "\r\n" + b64.EncodeToString([]byte(content))

	var auth smtp.Auth = nil
	if !s.Anonymous {
		auth = smtp.PlainAuth("", s.Username, s.Password, s.SMTPHost)
	}
	return sendResult, s.sendMailContext(ctx, auth, safeTos, []byte(message))
}

// sendMailContext 建立 SMTP 连接并发送邮件，连接与读写受 ctx deadline 约束。
func (s *SMTP) sendMailContext(ctx context.Context, auth smtp.Auth, to []string, msg []byte) (err error) {
	if err := validateLine(s.From); err != nil {
		return err
	}
	for _, recp := range to {
		if err := validateLine(recp); err != nil {
			return err
		}
	}
	addr := net.JoinHostPort(s.SMTPHost, fmt.Sprintf("%d", s.Port))
	dialer := &net.Dialer{Timeout: notify.DefaultTimeout}
	if deadline, ok := ctx.Deadline(); ok {
		dialer.Deadline = deadline
	}
	var conn net.Conn
	tlsconfig := &tls.Config{InsecureSkipVerify: s.SkipVerify, ServerName: s.SMTPHost}
	if s.TLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsconfig)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(conn, s.SMTPHost)
	if err != nil {
		conn.Close()
		return err
	}
	defer client.Close()
	if !s.TLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err = client.StartTLS(tlsconfig); err != nil {
				return err
			}
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if auth != nil {
		if err = client.Auth(auth); err != nil {
			return err
		}
	}
	if err = client.Mail(s.From); err != nil {
		return err
	}
	for _, addr := range to {
		if err = client.Rcpt(addr); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write(msg); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return client.Quit()
}

const NotifyTypeEmail = "email"

func (s *SMTP) ChannelType() string {
	return NotifyTypeEmail
}

func validateLine(line string) error {
	if strings.ContainsAny(line, "\n\r") {
		return fmt.Errorf("smtp: A line must not contain CR or LF")
	}
	return nil
}
