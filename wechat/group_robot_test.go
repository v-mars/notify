package wechat

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v-mars/notify/types"
)

func TestGroupRobotMentions(t *testing.T) {
	var payloads []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		payloads = append(payloads, body)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer server.Close()

	robot := NewGroupRobot(server.URL)
	robot.Client = server.Client()
	robot.SetMsgType(MsgTypeText)
	robot.Mentions = types.Mention{AtUserIDs: []string{"zhangsan"}, AtMobiles: []string{"13800000000"}, AtAll: true}
	result, err := robot.Send([]string{"lisi"}, "告警标题", "告警正文")
	if err != nil || !result.Success {
		t.Fatalf("group robot text send failed: %+v err=%v", result, err)
	}
	first := payloads[0]
	if first["msgtype"] != "text" {
		t.Fatalf("unexpected group robot msgtype: %#v", first)
	}
	content := first["text"].(map[string]any)["content"].(string)
	if !strings.Contains(content, "告警标题") || !strings.Contains(content, "告警正文") {
		t.Fatalf("unexpected text content: %q", content)
	}
	mentioned := first["mentioned_list"].([]any)
	if len(mentioned) != 3 || mentioned[0] != "lisi" || mentioned[1] != "zhangsan" || mentioned[2] != "@all" {
		t.Fatalf("mentioned_list mismatch: %#v", mentioned)
	}
	mobiles := first["mentioned_mobile_list"].([]any)
	if len(mobiles) != 1 || mobiles[0] != "13800000000" {
		t.Fatalf("mentioned_mobile_list mismatch: %#v", mobiles)
	}

	robot.SetMsgType(MsgTypeMarkdown)
	robot.Mentions = types.Mention{AtUserIDs: []string{"zhangsan"}, AtAll: true}
	if _, err := robot.Send(nil, "告警标题", "告警正文"); err != nil {
		t.Fatalf("group robot markdown send failed: %v", err)
	}
	second := payloads[1]
	markdown := second["markdown"].(map[string]any)["content"].(string)
	if !strings.Contains(markdown, "**告警标题**") || !strings.Contains(markdown, "<@zhangsan>") || !strings.Contains(markdown, "<@all>") {
		t.Fatalf("unexpected markdown content: %q", markdown)
	}
}

func TestGroupRobotRejectsPlatformError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"errcode":93000,"errmsg":"invalid webhook url"}`))
	}))
	defer server.Close()
	robot := NewGroupRobot(server.URL)
	robot.Client = server.Client()
	result, err := robot.Send(nil, "标题", "正文")
	if err == nil || result.Success || !strings.Contains(err.Error(), "93000") {
		t.Fatalf("group robot platform error not returned: result=%+v err=%v", result, err)
	}
}
