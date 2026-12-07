package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/coder/websocket"
	"github.com/joho/godotenv"
	"github.com/yagnikpt/whrelay/internal/auth"
	"github.com/yagnikpt/whrelay/internal/relay"
	"github.com/yagnikpt/whrelay/internal/tui"
)

var BASE_URL string
var WS_PROTOCOL string
var HTTP_PROTOCOL string
var PORT string = "3000"
var FORWARD_ENDPOINT string = "/"

func getEndpoint(ctx context.Context, token string) (string, error) {
	url := fmt.Sprintf("%s%s/webhook", HTTP_PROTOCOL, BASE_URL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("create endpoint request: %w", err)
	}
	req.Header.Add("Authorization", "Bearer "+token)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request endpoint: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to create webhook endpoint (HTTP %d)", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read endpoint response: %w", err)
	}
	id := strings.TrimSpace(string(bodyBytes))
	if id == "" {
		return "", errors.New("server returned empty webhook endpoint ID")
	}
	return id, nil
}

func establishTunnel(ctx context.Context, forwardEndpoint string) (*tui.TunnelSession, error) {
	token, err := auth.GetTokenFromKeyring()
	if err != nil {
		return nil, fmt.Errorf("retrieve keyring token: %w", err)
	}

	userName, err := auth.GetUserName()
	if err != nil {
		return nil, fmt.Errorf("retrieve GitHub username: %w", err)
	}

	id, err := getEndpoint(ctx, token)
	if err != nil {
		return nil, err
	}

	wsURL := fmt.Sprintf("%s%s/connect/%s", WS_PROTOCOL, BASE_URL, id)
	headers := http.Header{}
	headers.Add("Authorization", "Bearer "+token)

	dialCtx, cancelDial := context.WithTimeout(ctx, 30*time.Second)
	defer cancelDial()

	conn, _, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
		HTTPHeader: headers,
	})
	if err != nil {
		return nil, fmt.Errorf("connect WebSocket: %w", err)
	}

	receiveURL := fmt.Sprintf("%s%s/webhook/%s", HTTP_PROTOCOL, BASE_URL, id)

	return &tui.TunnelSession{
		UserName:      userName,
		ReceivingURL:  receiveURL,
		ForwardingURL: forwardEndpoint,
		Next: func(readCtx context.Context) (tui.WebhookPayload, error) {
			for {
				msgType, msg, err := conn.Read(readCtx)
				if err != nil {
					return tui.WebhookPayload{}, err
				}
				if msgType != websocket.MessageText {
					continue
				}

				var data map[string]any
				if err := json.Unmarshal(msg, &data); err != nil {
					continue
				}

				rawHeaders, ok := data["headers"].(map[string]any)
				if !ok {
					continue
				}
				body, ok := data["body"].(string)
				if !ok {
					continue
				}

				parsedHeaders := make(map[string]string, len(rawHeaders))
				for k, v := range rawHeaders {
					if sv, ok := v.(string); ok {
						parsedHeaders[k] = sv
					}
				}

				return tui.WebhookPayload{
					Method:  http.MethodPost,
					Path:    FORWARD_ENDPOINT,
					Headers: parsedHeaders,
					Body:    body,
				}, nil
			}
		},
		Close: func() {
			conn.Close(websocket.StatusNormalClosure, "")
		},
	}, nil
}

func runPlainStream(ctx context.Context, forwardURL string) {
	session, err := establishTunnel(ctx, forwardURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Connection error:", err)
		os.Exit(1)
	}
	defer session.Close()

	fmt.Printf("whrelay by @yagnikpt\nAccount:    %s\nReceiving:  %s\nForwarding: %s\n\n",
		session.UserName, session.ReceivingURL, session.ForwardingURL)

	for {
		payload, err := session.Next(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Disconnected:", err)
			return
		}
		ev := relay.ForwardWebhook(ctx, forwardURL, payload, false)
		if ev.Err != "" {
			fmt.Printf("[%s] ERROR %s (%s)\n", ev.Timestamp.Format("15:04:05"), ev.Err, tui.FormatDuration(ev.Duration))
		} else {
			fmt.Printf("[%s] %s %s -> %d %s (%s)\n",
				ev.Timestamp.Format("15:04:05"), ev.Method, ev.Path, ev.StatusCode, ev.StatusText, tui.FormatDuration(ev.Duration))
		}
	}
}

func runDemo() {
	port := "3000"
	endpoint := "/webhooks/demo"
	if len(os.Args) >= 3 {
		port = os.Args[2]
	}
	if len(os.Args) >= 4 {
		endpoint = os.Args[3]
	}
	forwardURL := "http://localhost:" + port + endpoint

	cfg := tui.Config{
		Port:        port,
		ForwardPath: endpoint,
		ForwardURL:  forwardURL,
		DemoMode:    true,
		Connect: func(ctx context.Context) (*tui.TunnelSession, error) {
			return &tui.TunnelSession{
				UserName:      "yagnikpt",
				ReceivingURL:  "https://webhook-relay-yay.fly.dev/webhook/demo-74972526",
				ForwardingURL: forwardURL,
			}, nil
		},
		Forward: func(ctx context.Context, url string, payload tui.WebhookPayload, replayed bool) tui.WebhookEvent {
			return tui.WebhookEvent{
				Timestamp:       time.Now(),
				Method:          payload.Method,
				Path:            payload.Path,
				Headers:         payload.Headers,
				Body:            payload.Body,
				StatusCode:      200,
				StatusText:      "OK",
				Duration:        7 * time.Millisecond,
				ResponseHeaders: map[string]string{"Content-Type": "application/json"},
				ResponseBody:    `{"replayed":true,"status":"ok"}`,
				Replayed:        replayed,
			}
		},
	}

	p := tea.NewProgram(tui.NewModel(cfg))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "TUI error:", err)
		os.Exit(1)
	}
}

func isInteractiveTerminal() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func printUsage() {
	badge := lipgloss.NewStyle().
		Foreground(lipgloss.Magenta).
		Bold(true).
		Render("◆ whrelay")
	muted := lipgloss.NewStyle().Faint(true)
	cmd := lipgloss.NewStyle().Foreground(lipgloss.Cyan).Bold(true)

	fmt.Printf("%s %s\n\n", badge, muted.Render("by @yagnikpt"))
	fmt.Printf("  %s   Authenticate with GitHub\n", cmd.Render("whrelay login"))
	fmt.Printf("  %s  Start forwarding webhooks\n", cmd.Render("whrelay <local-port> <local-endpoint>"))
	fmt.Printf("  %s    Preview the interactive TUI with sample events\n", cmd.Render("whrelay demo"))
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}
	godotenv.Load()
	dev := os.Getenv("ENVIRONMENT") == "development"
	if dev {
		BASE_URL = "localhost:8080"
		WS_PROTOCOL = "ws://"
		HTTP_PROTOCOL = "http://"
	} else {
		BASE_URL = "whrelay.fly.dev"
		WS_PROTOCOL = "wss://"
		HTTP_PROTOCOL = "https://"
	}

	switch os.Args[1] {
	case "login":
		if err := auth.InitAuth(HTTP_PROTOCOL + BASE_URL); err != nil {
			fmt.Println("Login failed:", err)
		} else {
			printUsage()
		}
		return
	case "demo":
		runDemo()
		return
	case "-h", "--help", "help":
		printUsage()
		return
	}

	if err := auth.AuthGuard(); err != nil {
		return
	}
	if len(os.Args) < 3 {
		printUsage()
		return
	}
	PORT = os.Args[1]
	if _, err := strconv.Atoi(PORT); err != nil {
		fmt.Println("Invalid port number")
		return
	}
	FORWARD_ENDPOINT = os.Args[2]
	if !strings.HasPrefix(FORWARD_ENDPOINT, "/") {
		fmt.Println("Endpoint should start with '/'")
		return
	}

	forwardURL := "http://localhost:" + PORT + FORWARD_ENDPOINT

	if !isInteractiveTerminal() {
		runPlainStream(context.Background(), forwardURL)
		return
	}

	cfg := tui.Config{
		Port:        PORT,
		ForwardPath: FORWARD_ENDPOINT,
		ForwardURL:  forwardURL,
		Connect: func(ctx context.Context) (*tui.TunnelSession, error) {
			return establishTunnel(ctx, forwardURL)
		},
		Forward: relay.ForwardWebhook,
	}

	p := tea.NewProgram(tui.NewModel(cfg))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "TUI error:", err)
		os.Exit(1)
	}
}
