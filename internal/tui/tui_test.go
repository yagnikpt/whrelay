package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestFormatBodyAndHelpers(t *testing.T) {
	theme := NewTheme(true)

	t.Run("empty body", func(t *testing.T) {
		out := ansi.Strip(FormatBody("   ", theme))
		if out != "(empty body)" {
			t.Fatalf("expected (empty body), got %q", out)
		}
	})

	t.Run("json formatting and highlighting", func(t *testing.T) {
		raw := `{"event":"payment.succeeded","amount":4200,"active":true,"note":null}`
		out := ansi.Strip(FormatBody(raw, theme))
		if !strings.Contains(out, "\"event\": \"payment.succeeded\"") {
			t.Fatalf("expected pretty-printed json, got %q", out)
		}
		if !strings.Contains(out, "\n") {
			t.Fatalf("expected multiline indented json, got %q", out)
		}
	})

	t.Run("binary payload", func(t *testing.T) {
		out := ansi.Strip(FormatBody("\x00\x01\x02\xff", theme))
		if !strings.Contains(out, "binary payload") {
			t.Fatalf("expected binary payload indicator, got %q", out)
		}
	})

	t.Run("curl escaping", func(t *testing.T) {
		ev := WebhookEvent{
			Method: "POST",
			Headers: map[string]string{
				"Content-Type":   "application/json",
				"Content-Length": "10",
			},
			Body: `{"msg":"it's ok"}`,
		}
		curl := FormatCurl(ev, "http://localhost:3000/hook")
		if strings.Contains(curl, "Content-Length") {
			t.Fatalf("expected Content-Length to be omitted, got %s", curl)
		}
		if !strings.Contains(curl, `it'\''s ok`) {
			t.Fatalf("expected escaped single quote, got %s", curl)
		}
	})

	t.Run("durations and bytes", func(t *testing.T) {
		if got := FormatDuration(500 * time.Microsecond); got != "500µs" {
			t.Fatalf("got %q", got)
		}
		if got := FormatDuration(18 * time.Millisecond); got != "18ms" {
			t.Fatalf("got %q", got)
		}
		if got := FormatBytes(1536); got != "1.5 KB" {
			t.Fatalf("got %q", got)
		}
	})
}

func TestModelLifecycleAndRendering(t *testing.T) {
	replayedCount := 0
	cfg := Config{
		Port:        "3000",
		ForwardPath: "/codes/go/",
		ForwardURL:  "http://localhost:3000/codes/go/",
		Forward: func(ctx context.Context, forwardURL string, payload WebhookPayload, replayed bool) WebhookEvent {
			if replayed {
				replayedCount++
			}
			return WebhookEvent{
				Timestamp:    time.Now(),
				Method:       payload.Method,
				Path:         payload.Path,
				Headers:      payload.Headers,
				Body:         payload.Body,
				StatusCode:   200,
				StatusText:   "OK",
				Duration:     9 * time.Millisecond,
				ResponseBody: `{"ok":true}`,
				Replayed:     replayed,
			}
		},
	}

	m := NewModel(cfg)

	// Connect tunnel
	updated, _ := m.Update(tunnelConnectedMsg{
		session: &TunnelSession{
			UserName:      "yagnikpt",
			ReceivingURL:  "https://webhook-relay-yay.fly.dev/webhook/74972526",
			ForwardingURL: "http://localhost:3000/codes/go/",
		},
	})
	m = updated.(Model)

	// Resize to standard terminal
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 112, Height: 30})
	m = updated.(Model)

	// Render empty waiting state
	emptyView := ansi.Strip(m.View().Content)
	if !strings.Contains(emptyView, "whrelay") || !strings.Contains(emptyView, "ONLINE") || !strings.Contains(emptyView, "Waiting for incoming webhooks") {
		t.Fatalf("unexpected empty view:\n%s", emptyView)
	}

	// Add two events
	updated, _ = m.Update(webhookProcessedMsg{
		event: WebhookEvent{
			Method:     "POST",
			Path:       "/codes/go/",
			StatusCode: 200,
			StatusText: "OK",
			Duration:   12 * time.Millisecond,
			Headers:    map[string]string{"Content-Type": "application/json", "X-GitHub-Event": "push"},
			Body:       `{"ref":"refs/heads/main","pusher":"yagnikpt"}`,
		},
	})
	m = updated.(Model)

	updated, _ = m.Update(webhookProcessedMsg{
		event: WebhookEvent{
			Method:     "POST",
			Path:       "/codes/go/",
			StatusCode: 500,
			StatusText: "Internal Server Error",
			Duration:   31 * time.Millisecond,
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       `{"error":"boom"}`,
		},
	})
	m = updated.(Model)

	viewStr := ansi.Strip(m.View().Content)
	if !strings.Contains(viewStr, "HTTP Requests (2)") {
		t.Fatalf("expected 2 requests in header, got:\n%s", viewStr)
	}
	if !strings.Contains(viewStr, "boom") {
		t.Fatalf("expected selected latest event body in inspector, got:\n%s", viewStr)
	}

	// Switch to Headers tab ('2')
	updated, _ = m.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	m = updated.(Model)
	if m.activeTab != TabHeaders {
		t.Fatalf("expected TabHeaders, got %v", m.activeTab)
	}

	// Filter by "push"
	m.filterInput.SetValue("push")
	filtered := m.filteredEvents()
	if len(filtered) != 1 || filtered[0].StatusCode != 200 {
		t.Fatalf("expected 1 filtered 200 event, got %+v", filtered)
	}
	m.filterInput.SetValue("")

	// Replay selected ('r')
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("expected replay command")
	}
	replayMsg := cmd()
	updated, _ = m.Update(replayMsg)
	m = updated.(Model)
	if replayedCount != 1 {
		t.Fatalf("expected replayedCount=1, got %d", replayedCount)
	}

	// Test narrow layout rendering
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 74, Height: 22})
	m = updated.(Model)
	narrowView := ansi.Strip(m.View().Content)
	if !strings.Contains(narrowView, "HTTP Requests") {
		t.Fatalf("expected narrow list view, got:\n%s", narrowView)
	}

	// Toggle to inspector on narrow layout via Enter
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	narrowInsp := ansi.Strip(m.View().Content)
	if !strings.Contains(narrowInsp, "1 Body") {
		t.Fatalf("expected narrow inspector view, got:\n%s", narrowInsp)
	}

	// Open & close help modal
	updated, _ = m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	m = updated.(Model)
	helpView := ansi.Strip(m.View().Content)
	if !strings.Contains(helpView, "Keyboard Shortcuts") {
		t.Fatalf("expected help modal, got:\n%s", helpView)
	}
}

func TestRenderVisualLayout(t *testing.T) {
	m := NewModel(Config{
		Port:        "3000",
		ForwardPath: "/codes/go/",
		ForwardURL:  "http://localhost:3000/codes/go/",
		DemoMode:    true,
	})
	updated, _ := m.Update(tunnelConnectedMsg{
		session: &TunnelSession{
			UserName:      "yagnikpt",
			ReceivingURL:  "https://webhook-relay-yay.fly.dev/webhook/74972526",
			ForwardingURL: "http://localhost:3000/codes/go/",
		},
	})
	m = updated.(Model)
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 112, Height: 30})
	m = updated.(Model)
	for _, ev := range demoWebhooks() {
		updated, _ = m.Update(webhookProcessedMsg{event: ev})
		m = updated.(Model)
	}
	rendered := ansi.Strip(m.View().Content)
	t.Logf("\n%s", rendered)
	lines := strings.Split(rendered, "\n")
	if len(lines) > 30 {
		t.Fatalf("rendered height %d exceeds terminal height 30", len(lines))
	}
	for i, line := range lines {
		if w := ansi.StringWidth(line); w > 112 {
			t.Fatalf("line %d exceeds terminal width 112 (got %d): %q", i, w, line)
		}
	}

	// Also verify narrow empty state (similar to 78x32 window)
	mEmpty := NewModel(Config{
		Port:        "3000",
		ForwardPath: "/api",
		ForwardURL:  "http://localhost:3000/api",
	})
	u, _ := mEmpty.Update(tunnelConnectedMsg{
		session: &TunnelSession{
			UserName:      "yagnikpt",
			ReceivingURL:  "https://webhook-relay-yay.fly.dev/webhook/74972526",
			ForwardingURL: "http://localhost:3000/api",
		},
	})
	mEmpty = u.(Model)
	u, _ = mEmpty.Update(tea.WindowSizeMsg{Width: 78, Height: 26})
	mEmpty = u.(Model)
	narrowEmpty := ansi.Strip(mEmpty.View().Content)
	t.Logf("\n%s", narrowEmpty)
	if !strings.Contains(narrowEmpty, "https://webhook-relay-yay.fly.dev/webhook/74972526") {
		t.Fatalf("expected full receiving URL in narrow empty view, got:\n%s", narrowEmpty)
	}
}
