package lark

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v-mars/notify/types"
)

func TestLarkTextAndCardMentions(t *testing.T) {
	var payloads []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		payloads = append(payloads, body)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":0,"msg":"ok"}`))
	}))
	defer server.Close()

	sender := NewLark(server.URL, Sign, "secret")
	sender.Client = server.Client()
	sender.MsgType = "text"
	sender.Mentions = types.Mention{AtUserIDs: []string{"ou_123", "ou_123"}, AtAll: true}
	result, err := sender.Send(nil, "告警标题", "告警正文")
	if err != nil || !result.Success {
		t.Fatalf("lark text send failed: %+v err=%v", result, err)
	}
	first := payloads[0]
	if first["msg_type"] != "text" || first["timestamp"] == "" || first["sign"] == "" {
		t.Fatalf("unexpected lark text envelope: %#v", first)
	}
	text := first["content"].(map[string]any)["text"].(string)
	if !strings.Contains(text, `<at user_id="ou_123"></at>`) || !strings.Contains(text, `<at user_id="all">所有人</at>`) {
		t.Fatalf("lark text mention missing: %q", text)
	}

	sender.MsgType = "interactive"
	sender.CardTemplate = "red"
	if _, err := sender.Send(nil, "告警标题", "告警正文"); err != nil {
		t.Fatalf("lark card send failed: %v", err)
	}
	second := payloads[1]
	if second["msg_type"] != "interactive" {
		t.Fatalf("unexpected lark card type: %#v", second)
	}
	card := second["card"].(map[string]any)
	header := card["header"].(map[string]any)
	if header["template"] != "red" {
		t.Fatalf("card template mismatch: %#v", header)
	}
	elements := card["elements"].([]any)
	content := elements[0].(map[string]any)["text"].(map[string]any)["content"].(string)
	if !strings.Contains(content, "<at id=ou_123></at>") || !strings.Contains(content, "<at id=all></at>") {
		t.Fatalf("lark card mention missing: %q", content)
	}
}

func TestLarkRejectsPlatformError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":19021,"msg":"sign match fail"}`))
	}))
	defer server.Close()
	sender := NewLark(server.URL, Sign, "wrong")
	sender.Client = server.Client()
	result, err := sender.Send(nil, "标题", "正文")
	if err == nil || result.Success || !strings.Contains(err.Error(), "19021") {
		t.Fatalf("lark platform error not returned: result=%+v err=%v", result, err)
	}
}
