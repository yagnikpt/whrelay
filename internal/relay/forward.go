package relay

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yagnikpt/whrelay/internal/tui"
)

const maxResponseBodyBytes = 256 * 1024

// ForwardWebhook sends an incoming webhook payload to the local forwarding URL
// and captures response metadata, body, and latency.
func ForwardWebhook(ctx context.Context, forwardURL string, payload tui.WebhookPayload, replayed bool) tui.WebhookEvent {
	method := payload.Method
	if method == "" {
		method = http.MethodPost
	}

	ev := tui.WebhookEvent{
		Timestamp: time.Now(),
		Method:    method,
		Path:      payload.Path,
		Headers:   payload.Headers,
		Body:      payload.Body,
		Replayed:  replayed,
	}

	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, forwardURL, bytes.NewBufferString(payload.Body))
	if err != nil {
		ev.Err = err.Error()
		return ev
	}

	for key, val := range payload.Headers {
		if strings.EqualFold(key, "Content-Length") || strings.EqualFold(key, "Host") {
			continue
		}
		req.Header.Set(key, val)
	}

	client := &http.Client{Timeout: 30 * time.Second}
	start := time.Now()
	resp, err := client.Do(req)
	ev.Duration = time.Since(start)
	if err != nil {
		ev.Err = err.Error()
		return ev
	}
	defer resp.Body.Close()

	ev.StatusCode = resp.StatusCode
	ev.StatusText = http.StatusText(resp.StatusCode)
	if ev.StatusText == "" && resp.Status != "" {
		ev.StatusText = resp.Status
	}

	respHeaders := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			respHeaders[k] = vals[0]
		}
	}
	ev.ResponseHeaders = respHeaders

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err == nil {
		ev.ResponseBody = string(bodyBytes)
	}

	return ev
}
