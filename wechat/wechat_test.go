package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/v-mars/notify"
)

func TestNewWeChat(t *testing.T) {
	api := NewWeChat("corp", 100, "secret", nil, nil, nil)
	if api.CorpID != "corp" || api.AgentID != 100 || api.Secret != "secret" || api.MsgType != MsgTypeText {
		t.Fatalf("unexpected app sender: %+v", api)
	}
	api.SetMsgType(MsgTypeMarkdown)
	if api.MsgType != MsgTypeMarkdown || MsgTypeText != "text" {
		t.Fatalf("SetMsgType should only change current instance: %+v", api)
	}
}

func TestWecomAppSendContext(t *testing.T) {
	var tokenCalls int32
	var messages []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/cgi-bin/gettoken":
			if request.URL.Query().Get("corpid") != "corp" || request.URL.Query().Get("corpsecret") != "secret" {
				t.Errorf("unexpected token query: %v", request.URL.Query())
			}
			atomic.AddInt32(&tokenCalls, 1)
			_, _ = writer.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"token-1","expires_in":7200}`))
		case "/cgi-bin/message/send":
			if request.URL.Query().Get("access_token") != "token-1" {
				t.Errorf("unexpected access_token: %q", request.URL.Query().Get("access_token"))
			}
			var body map[string]any
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			messages = append(messages, body)
			_, _ = writer.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	app := NewWeChat("corp", 100, "secret", nil, nil, nil)
	app.APIBaseURL = server.URL
	app.Client = server.Client()

	result, err := app.SendContext(context.Background(), []string{"user1", "user2"}, "告警标题", "告警正文")
	if err != nil || !result.Success {
		t.Fatalf("wecom app send failed: result=%+v err=%v", result, err)
	}
	if atomic.LoadInt32(&tokenCalls) != 1 || len(messages) != 1 {
		t.Fatalf("unexpected call counts: token=%d messages=%d", tokenCalls, len(messages))
	}
	if messages[0]["touser"] != "user1|user2" || messages[0]["msgtype"] != "text" {
		t.Fatalf("unexpected message payload: %#v", messages[0])
	}
	if _, err := app.SendContext(context.Background(), []string{"user1"}, "标题", "正文"); err != nil {
		t.Fatalf("second send failed: %v", err)
	}
	if atomic.LoadInt32(&tokenCalls) != 1 {
		t.Fatalf("token should be reused, calls=%d", tokenCalls)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := app.SendContext(canceled, []string{"user1"}, "标题", "正文"); err == nil || result.Success {
		t.Fatalf("canceled context should fail: result=%+v err=%v", result, err)
	}
}

func TestWecomAppHTTPStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/cgi-bin/gettoken" {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"errcode":0,"access_token":"token-1","expires_in":7200}`))
			return
		}
		writer.WriteHeader(http.StatusInternalServerError)
		_, _ = writer.Write([]byte("wecom unavailable"))
	}))
	defer server.Close()
	app := NewWeChat("corp", 100, "secret", nil, nil, nil)
	app.APIBaseURL = server.URL
	app.Client = server.Client()
	result, err := app.SendContext(context.Background(), []string{"user1"}, "标题", "正文")
	if err == nil || result.Success || !strings.Contains(err.Error(), "500") {
		t.Fatalf("non-2xx wecom response should fail with status: result=%+v err=%v", result, err)
	}
	var statusErr *notify.HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("underlying HTTPStatusError missing: %v", err)
	}
}
