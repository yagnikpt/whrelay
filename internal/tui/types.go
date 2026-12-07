package tui

import (
	"context"
	"time"
)

// TunnelStatus represents the current relay connection state.
type TunnelStatus int

const (
	StatusConnecting TunnelStatus = iota
	StatusOnline
	StatusDisconnected
	StatusError
)

// FocusPane indicates which pane currently holds keyboard focus.
type FocusPane int

const (
	FocusList FocusPane = iota
	FocusInspector
)

// InspectorTab selects which section of a webhook event is displayed.
type InspectorTab int

const (
	TabBody InspectorTab = iota
	TabHeaders
	TabResponse
	TabCurl
)

func (t InspectorTab) String() string {
	switch t {
	case TabBody:
		return "Body"
	case TabHeaders:
		return "Headers"
	case TabResponse:
		return "Response"
	case TabCurl:
		return "cURL"
	default:
		return ""
	}
}

// WebhookPayload holds the raw incoming webhook payload received from the relay server.
type WebhookPayload struct {
	Method  string
	Path    string
	Headers map[string]string
	Body    string
}

// WebhookEvent represents a captured and forwarded webhook exchange.
type WebhookEvent struct {
	Seq             int
	Timestamp       time.Time
	Method          string
	Path            string
	Headers         map[string]string
	Body            string
	StatusCode      int
	StatusText      string
	Duration        time.Duration
	ResponseHeaders map[string]string
	ResponseBody    string
	Err             string
	Replayed        bool
}

// TunnelSession encapsulates an active relay session and its message stream.
type TunnelSession struct {
	UserName      string
	ReceivingURL  string
	ForwardingURL string
	Next          func(ctx context.Context) (WebhookPayload, error)
	Close         func()
}

// ConnectFunc establishes a tunnel session asynchronously.
type ConnectFunc func(ctx context.Context) (*TunnelSession, error)

// ForwardFunc delivers an incoming webhook payload to the local target server.
type ForwardFunc func(ctx context.Context, forwardURL string, payload WebhookPayload, replayed bool) WebhookEvent

// Config configures the Bubble Tea TUI model.
type Config struct {
	Port        string
	ForwardPath string
	ForwardURL  string
	Connect     ConnectFunc
	Forward     ForwardFunc
	DemoMode    bool
}
