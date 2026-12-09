# Webhook Relay

A lightweight, self-hosted webhook relay server and interactive terminal inspector written in Go. Similar to ngrok or smee.io, it allows external services (like GitHub, Stripe, etc.) to send webhooks to your local development server securely.

![Demo GIF](./demo.gif)

## Features

- **Webhook Forwarding**: Receive webhooks from external services and forward them to connected clients over WebSocket.
- **Interactive Terminal UI**: Split-pane Bubble Tea v2 TUI with live request stream, session uptime, and telemetry (`req`, `ok`, `err`, `avg` latency), adapting natively to your terminal's ANSI color theme.
- **Request Inspector**: Inspect pretty-printed & syntax-highlighted JSON payloads, aligned request headers, local target responses (status, headers, body, latency), and generated `cURL` commands.
- **Replay, Filter & Copy**: Replay any captured webhook to your local server, filter requests live by status/header/body, and copy the receiving URL, payload body, or cURL command to the clipboard.
- **Non-TTY Fallback**: Automatically switches to structured single-line logs when output is piped or non-interactive.
- **Simple & Thread-safe**: Built with Go's standard library, `github.com/coder/websocket`, and `sync.Map` for concurrent connection management.

## Installation

### Using Homebrew

```bash
brew install yagnikpt/tap/whrelay
```

### Using Go

```bash
go install github.com/yagnikpt/whrelay/cmd/whrelay@latest
```

### From the source

1. Clone the repository:

   ```bash
   git clone https://github.com/yagnikpt/whrelay.git
   cd webhook-relay
   ```

2. Install dependencies:

   ```bash
   go mod tidy
   ```

3. Build the CLI binary:

   ```bash
   make build-cli
   ```

## Usage

1. Login with GitHub OAuth (device flow):

   ```bash
   whrelay login
   ```

   Saves your access token securely in the system keyring.

2. Start listening for webhooks:

   ```bash
   whrelay <local-port> <local-endpoint>
   ```

   Provisions a webhook endpoint, connects via WebSocket, and forwards incoming requests to `http://localhost:<local-port><local-endpoint>` (for example, `whrelay 3000 /webhooks/stripe`).

3. Send webhooks:

   External services can `POST` to your displayed `Receiving` URL (`https://whrelay.fly.dev/webhook/{id}`).

4. Preview the TUI without a live tunnel:

   ```bash
   whrelay demo
   ```

### TUI Keyboard Shortcuts

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection or scroll inspector |
| `Tab` | Switch focus between request list and inspector |
| `Enter` / `Esc` | Open inspector / return to list on narrow terminals |
| `1`–`4` or `[` / `]` | Switch inspector tab (`Body`, `Headers`, `Response`, `cURL`) |
| `r` | Replay selected webhook to the local server |
| `c` | Copy receiving webhook URL to clipboard |
| `y` / `C` | Copy request body / copy as `cURL` command |
| `/` | Filter requests by status, header, or body |
| `f` | Toggle live auto-follow on incoming requests |
| `x` | Clear captured request history |
| `R` | Reconnect tunnel (when disconnected) |
| `?` | Toggle keyboard shortcuts help overlay |
| `q` / `Ctrl+C` | Quit `whrelay` |

## API Endpoints

- `GET /`: Health check endpoint.
- `GET /webhook`: Create a new webhook endpoint and return its ID.
- `POST /webhook/{id}`: Receive and forward webhook payloads to the connected client.
- `GET /connect/{id}`: Establish a WebSocket connection for receiving relayed webhooks.

## Development

- Download dependencies: `make download`
- Tidy modules: `make tidy`
- Format code: `make fmt`
- Vet code: `make vet`
- Run tests: `make test`
- Build CLI: `make build-cli`
- Build server: `make build-server`
- Clean binaries: `make clean`

## Contributing

Contributions are welcome! Please open an issue or submit a pull request.

## License

MIT License
