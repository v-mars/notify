package email

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
)

type fakeSMTPServer struct {
	host     string
	port     int
	mu       sync.Mutex
	messages []string
	listener net.Listener
}

func startFakeSMTPServer(t *testing.T) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().(*net.TCPAddr)
	server := &fakeSMTPServer{host: "127.0.0.1", port: address.Port, listener: listener}
	go server.serve()
	t.Cleanup(func() { _ = listener.Close() })
	return server
}

func (s *fakeSMTPServer) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *fakeSMTPServer) handle(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	_, _ = fmt.Fprint(conn, "220 localhost ESMTP\r\n")
	inData := false
	var data strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		if inData {
			if line == ".\r\n" || line == ".\n" {
				inData = false
				s.mu.Lock()
				s.messages = append(s.messages, data.String())
				s.mu.Unlock()
				data.Reset()
				_, _ = fmt.Fprint(conn, "250 OK\r\n")
				continue
			}
			data.WriteString(line)
			continue
		}
		upper := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			_, _ = fmt.Fprint(conn, "250-localhost\r\n250 OK\r\n")
		case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"), strings.HasPrefix(upper, "NOOP"):
			_, _ = fmt.Fprint(conn, "250 OK\r\n")
		case upper == "DATA":
			inData = true
			_, _ = fmt.Fprint(conn, "354 End data with <CR><LF>.<CR><LF>\r\n")
		case upper == "QUIT":
			_, _ = fmt.Fprint(conn, "221 Bye\r\n")
			return
		default:
			_, _ = fmt.Fprint(conn, "250 OK\r\n")
		}
	}
}

func (s *fakeSMTPServer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.messages)
}

func TestSMTPContextSend(t *testing.T) {
	server := startFakeSMTPServer(t)
	sender := NewSMTP(server.host, server.port, "", "", "from@example.com", false, true, false).(*SMTP)
	result, err := sender.SendContext(context.Background(), []string{"to@example.com"}, "告警标题", "告警正文")
	if err != nil || !result.Success || server.count() != 1 {
		t.Fatalf("legacy smtp send failed: result=%+v err=%v count=%d", result, err, server.count())
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := sender.SendContext(canceled, []string{"to@example.com"}, "标题", "正文"); err == nil || result.Success {
		t.Fatalf("canceled smtp send should fail: result=%+v err=%v", result, err)
	}
}

func TestMailboxContextSend(t *testing.T) {
	server := startFakeSMTPServer(t)
	mail := NewMail("", "", server.host, "from@example.com", server.port, false)
	result, err := mail.SendContext(context.Background(), []string{"to@example.com"}, "富文本标题", "<b>富文本正文</b>")
	if err != nil || !result.Success || server.count() != 1 {
		t.Fatalf("mailbox send failed: result=%+v err=%v count=%d", result, err, server.count())
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := mail.SendContext(canceled, []string{"to@example.com"}, "标题", "正文"); err == nil || result.Success {
		t.Fatalf("canceled mailbox send should fail: result=%+v err=%v", result, err)
	}
}
