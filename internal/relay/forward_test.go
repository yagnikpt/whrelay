package relay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yagnikpt/whrelay/internal/tui"
)

func TestForwardWebhook(t *testing.T) {
	var gotHeader string
	var gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Test-Header")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("X-Ack", "yes")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"status":"accepted"}`))
	}))
	defer srv.Close()

	ev := ForwardWebhook(context.Background(), srv.URL, tui.WebhookPayload{
		Method:  http.MethodPost,
		Path:    "/hook",
		Headers: map[string]string{"X-Test-Header": "whrelay-test"},
		Body:    `{"hello":"world"}`,
	}, true)

	if ev.Err != "" {
		t.Fatalf("unexpected error: %s", ev.Err)
	}
	if ev.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", ev.StatusCode)
	}
	if gotHeader != "whrelay-test" || gotBody != `{"hello":"world"}` {
		t.Fatalf("unexpected forwarded request: header=%q body=%q", gotHeader, gotBody)
	}
	if ev.ResponseBody != `{"status":"accepted"}` {
		t.Fatalf("unexpected response body: %q", ev.ResponseBody)
	}
	if ev.ResponseHeaders["X-Ack"] != "yes" {
		t.Fatalf("unexpected response headers: %+v", ev.ResponseHeaders)
	}
	if !ev.Replayed {
		t.Fatalf("expected Replayed=true")
	}
}

func TestForwardWebhookConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.NewServeMux())
	url := srv.URL
	srv.Close()

	ev := ForwardWebhook(context.Background(), url, tui.WebhookPayload{
		Method: http.MethodPost,
		Path:   "/hook",
		Body:   "{}",
	}, false)

	if ev.Err == "" {
		t.Fatalf("expected connection error when server is closed")
	}
	if ev.StatusCode != 0 {
		t.Fatalf("expected status 0 on error, got %d", ev.StatusCode)
	}
}
