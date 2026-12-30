package sender

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/v-mars/notify/types"
	"github.com/v-mars/notify/wechat"
)

func TestNewNotifySender(t *testing.T) {
	// 创建测试用的NotifyConfig
	testConfig := &types.NotifyConfig{
		Channels: []string{"email", "sms"},
		Email: &types.EmailConfig{
			SMTPServer: "smtp.test.com",
			SMTPPort:   587,
			Username:   "test@test.com",
			Password:   "password",
		},
		Sms: &types.SmsConfig{
			Host:            "sms.test.com",
			AccessKeyId:     "test-key-id",
			AccessKeySecret: "test-key-secret",
			SignName:        "TestSign",
			TemplateCode:    "TestTemplate",
		},
	}

	tests := []struct {
		name            string
		conf            *types.NotifyConfig
		maxConcurrency  int
		expectedManager *Manager
	}{
		{
			name:           "Test with valid config and concurrency",
			conf:           testConfig,
			maxConcurrency: 5,
			expectedManager: &Manager{
				Conf:           testConfig,
				MaxConcurrency: 5,
			},
		},
		{
			name:           "Test with zero concurrency",
			conf:           testConfig,
			maxConcurrency: 0,
			expectedManager: &Manager{
				Conf:           testConfig,
				MaxConcurrency: 0,
			},
		},
		{
			name:           "Test with negative concurrency",
			conf:           testConfig,
			maxConcurrency: -1,
			expectedManager: &Manager{
				Conf:           testConfig,
				MaxConcurrency: -1,
			},
		},
		{
			name:           "Test with nil config",
			conf:           nil,
			maxConcurrency: 3,
			expectedManager: &Manager{
				Conf:           &types.NotifyConfig{},
				MaxConcurrency: 3,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewNotifySender(tt.conf, tt.maxConcurrency)

			// 检查返回的Manager是否正确
			if !reflect.DeepEqual(got.Conf, tt.expectedManager.Conf) {
				t.Errorf("NewNotifySender().Conf = %v, want %v", got.Conf, tt.expectedManager.Conf)
			}

			if got.MaxConcurrency != tt.expectedManager.MaxConcurrency {
				t.Errorf("NewNotifySender().MaxConcurrency = %v, want %v", got.MaxConcurrency, tt.expectedManager.MaxConcurrency)
			}
		})
	}
}
func TestManagerGroupRobotBroadcastWithoutRecipients(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["msgtype"] != "text" {
			t.Errorf("unexpected msgtype: %#v", body)
		}
		text := body["text"].(map[string]any)["content"].(string)
		if !strings.Contains(text, "@zhangsan") && !strings.Contains(text, "告警") {
			t.Errorf("unexpected content: %q", text)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer server.Close()
	manager := NewNotifySender(&types.NotifyConfig{
		Channels: []string{wechat.NotifyTypeWecom},
		Wecom: &types.WecomConfig{
			URL:      server.URL,
			MsgType:  "text",
			Mentions: types.Mention{AtUserIDs: []string{"zhangsan"}},
		},
	}, 1)
	results, err := manager.SendContext(context.Background(), types.NotifyToIds{}, Msg{Title: "告警标题", ImBody: "告警正文"}, SendOptions{})
	if err != nil || len(results) != 1 || !results[0].Success {
		t.Fatalf("group robot broadcast failed: results=%+v err=%v", results, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if results, err := manager.SendContext(canceled, types.NotifyToIds{}, Msg{Title: "告警标题", ImBody: "告警正文"}, SendOptions{}); !errors.Is(err, context.Canceled) || len(results) != 0 {
		t.Fatalf("canceled manager context should fail: results=%+v err=%v", results, err)
	}
}
