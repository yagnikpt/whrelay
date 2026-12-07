package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

// FormatBody formats and highlights a request or response body.
func FormatBody(body string, theme Theme) string {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return theme.Subtle.Render("(empty body)")
	}

	if json.Valid([]byte(trimmed)) {
		var indented bytes.Buffer
		if err := json.Indent(&indented, []byte(trimmed), "", "  "); err == nil {
			return HighlightJSON(indented.String(), theme)
		}
	}

	if isBinaryPayload(body) {
		return theme.Subtle.Render(fmt.Sprintf("(binary payload · %s)", FormatBytes(len(body))))
	}

	return lipgloss.NewStyle().Foreground(theme.Text).Render(body)
}

// HighlightJSON applies syntax highlighting to formatted JSON text.
func HighlightJSON(src string, theme Theme) string {
	keyStyle := lipgloss.NewStyle().Foreground(theme.JSONKey).Bold(true)
	strStyle := lipgloss.NewStyle().Foreground(theme.JSONString)
	numStyle := lipgloss.NewStyle().Foreground(theme.JSONNumber)
	boolStyle := lipgloss.NewStyle().Foreground(theme.JSONBool).Bold(true)
	nullStyle := lipgloss.NewStyle().Foreground(theme.JSONNull).Italic(true)
	punctStyle := lipgloss.NewStyle().Faint(true)

	var out strings.Builder
	n := len(src)
	i := 0

	for i < n {
		c := src[i]

		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			out.WriteByte(c)
			i++

		case c == '{' || c == '}' || c == '[' || c == ']' || c == ',' || c == ':':
			out.WriteString(punctStyle.Render(string(c)))
			i++

		case c == '"':
			end := scanJSONString(src, i)
			token := src[i:end]
			if isJSONObjectKey(src, end) {
				out.WriteString(keyStyle.Render(token))
			} else {
				out.WriteString(strStyle.Render(token))
			}
			i = end

		case c == '-' || (c >= '0' && c <= '9'):
			end := scanJSONNumber(src, i)
			out.WriteString(numStyle.Render(src[i:end]))
			i = end

		case strings.HasPrefix(src[i:], "true"):
			out.WriteString(boolStyle.Render("true"))
			i += 4

		case strings.HasPrefix(src[i:], "false"):
			out.WriteString(boolStyle.Render("false"))
			i += 5

		case strings.HasPrefix(src[i:], "null"):
			out.WriteString(nullStyle.Render("null"))
			i += 4

		default:
			_, size := utf8.DecodeRuneInString(src[i:])
			out.WriteString(src[i : i+size])
			i += size
		}
	}

	return out.String()
}

func scanJSONString(src string, start int) int {
	i := start + 1
	for i < len(src) {
		if src[i] == '\\' {
			i += 2
			continue
		}
		if src[i] == '"' {
			return i + 1
		}
		i++
	}
	return len(src)
}

func isJSONObjectKey(src string, afterQuote int) bool {
	for i := afterQuote; i < len(src); i++ {
		switch src[i] {
		case ' ', '\t', '\n', '\r':
			continue
		case ':':
			return true
		default:
			return false
		}
	}
	return false
}

func scanJSONNumber(src string, start int) int {
	i := start
	for i < len(src) {
		c := src[i]
		if (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E' {
			i++
		} else {
			break
		}
	}
	return i
}

func isBinaryPayload(s string) bool {
	if !utf8.ValidString(s) {
		return true
	}
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// FormatHeaders renders sorted HTTP headers as a clean aligned key/value list.
func FormatHeaders(headers map[string]string, theme Theme, maxWidth int) string {
	if len(headers) == 0 {
		return theme.Subtle.Render("(no headers)")
	}

	keys := make([]string, 0, len(headers))
	maxKeyLen := 0
	for k := range headers {
		keys = append(keys, k)
		if len(k) > maxKeyLen {
			maxKeyLen = len(k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		return strings.ToLower(keys[i]) < strings.ToLower(keys[j])
	})

	if maxKeyLen > 28 {
		maxKeyLen = 28
	}

	keyStyle := lipgloss.NewStyle().Foreground(theme.JSONKey).Bold(true)
	valStyle := lipgloss.NewStyle().Foreground(theme.Text)
	sepStyle := theme.Subtle

	var lines []string
	for _, k := range keys {
		pad := ""
		if len(k) < maxKeyLen {
			pad = strings.Repeat(" ", maxKeyLen-len(k))
		}
		val := headers[k]
		if maxWidth > maxKeyLen+6 && len(val) > maxWidth-maxKeyLen-4 {
			// Wrap long header values cleanly onto indented continuation lines
			avail := maxWidth - maxKeyLen - 4
			first := val[:avail]
			rest := val[avail:]
			lines = append(lines, fmt.Sprintf("%s%s %s %s", keyStyle.Render(k), pad, sepStyle.Render("│"), valStyle.Render(first)))
			indent := strings.Repeat(" ", maxKeyLen)
			for len(rest) > 0 {
				chunkLen := min(avail, len(rest))
				lines = append(lines, fmt.Sprintf("%s %s %s", indent, sepStyle.Render("│"), valStyle.Render(rest[:chunkLen])))
				rest = rest[chunkLen:]
			}
		} else {
			lines = append(lines, fmt.Sprintf("%s%s %s %s", keyStyle.Render(k), pad, sepStyle.Render("│"), valStyle.Render(val)))
		}
	}
	return strings.Join(lines, "\n")
}

// FormatCurl builds a reproducible POSIX cURL command for a WebhookEvent.
func FormatCurl(ev WebhookEvent, forwardURL string) string {
	method := ev.Method
	if method == "" {
		method = "POST"
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("curl -X %s %s", method, shellQuote(forwardURL)))

	keys := make([]string, 0, len(ev.Headers))
	for k := range ev.Headers {
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Host") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return strings.ToLower(keys[i]) < strings.ToLower(keys[j])
	})

	for _, k := range keys {
		b.WriteString(fmt.Sprintf(" \\\n  -H %s", shellQuote(fmt.Sprintf("%s: %s", k, ev.Headers[k]))))
	}

	if ev.Body != "" {
		b.WriteString(fmt.Sprintf(" \\\n  --data-raw %s", shellQuote(ev.Body)))
	}

	return b.String()
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// FormatDuration formats sub-second latencies cleanly.
func FormatDuration(d time.Duration) string {
	if d <= 0 {
		return "0ms"
	}
	if d < time.Millisecond {
		return fmt.Sprintf("%dµs", d.Microseconds())
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

// FormatBytes formats byte counts cleanly.
func FormatBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

// TruncateMiddle truncates a string with a middle ellipsis to fit maxWidth runes.
func TruncateMiddle(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxWidth {
		return s
	}
	if maxWidth <= 3 {
		return string(runes[:maxWidth])
	}
	left := (maxWidth - 1) / 2
	right := maxWidth - 1 - left
	return string(runes[:left]) + "…" + string(runes[len(runes)-right:])
}

// TruncateEnd truncates a string at the end with an ellipsis to fit maxWidth runes.
func TruncateEnd(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	return string(runes[:maxWidth-1]) + "…"
}
