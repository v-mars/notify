package notify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJSONPost(t *testing.T) {
	seenHeader := ""
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.Header.Get("Content-Type") != "application/json;charset=utf-8" {
			t.Errorf("unexpected request: %s %s", request.Method, request.Header.Get("Content-Type"))
		}
		if value := request.Header.Get("X-Test"); value != "" {
			seenHeader = value
		}
		body, _ := io.ReadAll(request.Body)
		_, _ = writer.Write(append([]byte("echo:"), body...))
	}))
	defer server.Close()
	resp, err := JSONPost(http.MethodPost, server.URL, map[string]string{"hello": "world"}, server.Client(), map[string]string{"X-Test": "1"})
	if err != nil || string(resp) != `echo:{"hello":"world"}` || seenHeader != "1" {
		t.Fatalf("JSONPost response=%q header=%q err=%v", resp, seenHeader, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := JSONPostContext(ctx, http.MethodPost, server.URL, map[string]string{"hello": "ctx"}, nil, nil); err != nil {
		t.Fatalf("JSONPostContext failed: %v", err)
	}

	errorServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusBadGateway)
		_, _ = writer.Write([]byte("gateway error"))
	}))
	defer errorServer.Close()
	_, err = JSONPostContext(context.Background(), http.MethodPost, errorServer.URL, map[string]string{"hello": "error"}, errorServer.Client(), nil)
	statusErr, ok := err.(*HTTPStatusError)
	if !ok || statusErr.StatusCode != http.StatusBadGateway || !strings.Contains(statusErr.Error(), "502") {
		t.Fatalf("non-2xx response should return HTTPStatusError: %v", err)
	}
}
