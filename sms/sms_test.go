package sms

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSmsSendContextWithHTTPServer(t *testing.T) {
	var calls int
	var lastBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls++
		lastBody, _ = io.ReadAll(request.Body)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"Code":"OK","Message":"OK","RequestId":"req-1","BizId":"biz-1","OrderId":"order-1"}`))
	}))
	defer server.Close()
	sender := NewSms(server.URL, "ak", "sk", "星迹", "SMS_1")
	result, err := sender.SendContext(context.Background(), []string{"13800000000"}, "告警", `{"code":"123456"}`)
	if err != nil || !result.Success || calls != 1 {
		t.Fatalf("sms send failed: result=%+v err=%v calls=%d body=%s", result, err, calls, lastBody)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := sender.SendContext(canceled, []string{"13800000000"}, "告警", `{"code":"123456"}`); err == nil || result.Success {
		t.Fatalf("canceled sms send should fail: result=%+v err=%v", result, err)
	}
}
