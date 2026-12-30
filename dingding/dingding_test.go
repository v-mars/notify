package dingding

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/v-mars/notify/types"
)

func TestDingTalkMentionsAndSign(t *testing.T) {
	var payloads []map[string]any
	var queries []url.Values
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		queries = append(queries, request.URL.Query())
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		payloads = append(payloads, body)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer server.Close()

	sender := NewDing(server.URL+"/robot?access_token=abc", Sign, "secret")
	sender.Client = server.Client()
	sender.MsgType = "markdown"
	sender.Mentions = types.Mention{AtUserIDs: []string{"user1"}, AtMobiles: []string{"13800000000"}, AtAll: true}
	result, err := sender.Send([]string{"13900000000", "13800000000"}, "告警标题", "告警正文")
	if err != nil || !result.Success {
		t.Fatalf("dingtalk send failed: %+v err=%v", result, err)
	}
	first := payloads[0]
	if first["msgtype"] != "markdown" {
		t.Fatalf("unexpected dingtalk msgtype: %#v", first)
	}
	markdown := first["markdown"].(map[string]any)
	if markdown["title"] != "告警标题" {
		t.Fatalf("unexpected markdown title: %#v", markdown)
	}
	text := markdown["text"].(string)
	for _, want := range []string{"@13800000000", "@13900000000", "@user1", "@所有人"} {
		if !strings.Contains(text, want) {
			t.Fatalf("dingtalk mention %q missing: %q", want, text)
		}
	}
	at := first["at"].(map[string]any)
	if mobiles := at["atMobiles"].([]any); len(mobiles) != 2 {
		t.Fatalf("atMobiles mismatch: %#v", at)
	}
	if userIds := at["atUserIds"].([]any); len(userIds) != 1 || userIds[0] != "user1" {
		t.Fatalf("atUserIds mismatch: %#v", at)
	}
	if at["isAtAll"] != true {
		t.Fatalf("isAtAll missing: %#v", at)
	}
	query := queries[0]
	if query.Get("access_token") != "abc" || query.Get("timestamp") == "" || query.Get("sign") == "" {
		t.Fatalf("signed query mismatch: %v", query)
	}

	sender.MsgType = "text"
	sender.Mentions = types.Mention{}
	if _, err := sender.Send(nil, "告警标题", "告警正文"); err != nil {
		t.Fatalf("dingtalk text send failed: %v", err)
	}
	second := payloads[1]
	if second["msgtype"] != "text" || second["at"] != nil {
		t.Fatalf("unexpected plain text payload: %#v", second)
	}
	content := second["text"].(map[string]any)["content"].(string)
	if !strings.Contains(content, "告警标题") || !strings.Contains(content, "告警正文") {
		t.Fatalf("unexpected text content: %q", content)
	}
}
