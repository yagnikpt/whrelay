package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func (m Model) View() tea.View {
	content := m.renderRoot()
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = fmt.Sprintf("whrelay · %s", m.forwardingURL)
	return v
}

func (m Model) renderRoot() string {
	if m.width < 32 || m.height < 12 {
		return lipgloss.Place(
			max(1, m.width),
			max(1, m.height),
			lipgloss.Center,
			lipgloss.Center,
			m.theme.Muted.Render("Terminal too small — resize to inspect webhooks"),
		)
	}

	header := m.renderHeader()
	tunnel := m.renderTunnelSummary()
	body := m.renderBody()
	footer := m.renderFooter()

	screen := lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		tunnel,
		body,
		footer,
	)

	if m.showHelp {
		return m.renderHelpModal()
	}

	return lipgloss.NewStyle().
		Padding(0, 1).
		Width(m.width).
		Height(m.height).
		Render(screen)
}

func (m Model) renderHeader() string {
	innerW := m.width - 2

	brand := m.theme.BrandBadge.Render("◆ whrelay") + " " + m.theme.Subtitle.Render("by @yagnikpt")

	var statusText string
	switch m.status {
	case StatusConnecting:
		statusText = m.theme.StatusWarn.Render(m.spinner.View() + " CONNECTING")
	case StatusOnline:
		statusText = m.theme.StatusOnline.Render("● ONLINE")
	case StatusDisconnected:
		statusText = m.theme.StatusError.Render("◌ DISCONNECTED")
	case StatusError:
		statusText = m.theme.StatusError.Render("✕ ERROR")
	}

	var metaParts []string
	if m.userName != "" {
		metaParts = append(metaParts, m.theme.Muted.Render("@"+m.userName))
	}
	if m.status == StatusOnline && !m.connectedAt.IsZero() {
		elapsed := m.now.Sub(m.connectedAt).Truncate(time.Second)
		elapsed = max(elapsed, 0)
		metaParts = append(metaParts, m.theme.Subtle.Render(formatClockDuration(elapsed)))
	}
	metaParts = append(metaParts, statusText)
	right := strings.Join(metaParts, m.theme.Subtle.Render(" · "))

	gap := innerW - lipgloss.Width(brand) - lipgloss.Width(right)
	gap = max(gap, 1)
	return brand + strings.Repeat(" ", gap) + right
}

func (m Model) renderTunnelSummary() string {
	innerW := m.width - 2

	var recvVal string
	if m.receivingURL == "" {
		if m.status == StatusError || m.status == StatusDisconnected {
			recvVal = m.theme.ToastError.Render(TruncateEnd(m.statusErr, max(16, innerW-14)))
		} else {
			recvVal = m.theme.Subtle.Render("provisioning relay endpoint…")
		}
	} else {
		copyHint := m.theme.Subtle.Render("[c] copy")
		maxURL := max(20, innerW-12-lipgloss.Width(copyHint)-2)
		recvVal = m.theme.ValueAccent.Render(TruncateMiddle(m.receivingURL, maxURL)) + "  " + copyHint
	}

	fwdVal := m.theme.Value.Render(TruncateMiddle(m.forwardingURL, max(16, innerW-14)))

	avgLatency := "—"
	if m.totalCount > 0 {
		avgLatency = FormatDuration(m.totalLatency / time.Duration(m.totalCount))
	}
	stats := strings.Join([]string{
		m.theme.Value.Bold(true).Render(fmt.Sprintf("%d", m.totalCount)) + " " + m.theme.Subtle.Render("req"),
		lipgloss.NewStyle().Foreground(m.theme.Success).Bold(true).Render(fmt.Sprintf("%d", m.okCount)) + " " + m.theme.Subtle.Render("ok"),
		lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render(fmt.Sprintf("%d", m.errCount)) + " " + m.theme.Subtle.Render("err"),
		m.theme.Value.Render(avgLatency) + " " + m.theme.Subtle.Render("avg"),
	}, m.theme.Subtle.Render(" · "))

	lblRecv := m.theme.Label.Width(12).Render("Receiving")
	lblFwd := m.theme.Label.Width(12).Render("Forwarding")
	lblStats := m.theme.Label.Width(12).Render("Activity")

	row1 := lblRecv + recvVal
	row2Left := lblFwd + fwdVal
	rule := m.theme.Hairline.Render(strings.Repeat("─", innerW))

	if m.width < 78 {
		return strings.Join([]string{"", row1, row2Left, lblStats + stats, rule}, "\n")
	}

	gap := innerW - lipgloss.Width(row2Left) - lipgloss.Width(stats)
	var row2 string
	if gap >= 2 {
		row2 = row2Left + strings.Repeat(" ", gap) + stats
	} else {
		row2 = row2Left
	}
	return strings.Join([]string{"", row1, row2, rule}, "\n")
}

func (m Model) renderBody() string {
	leftW, rightW := m.paneWidths()
	bodyH := m.bodyHeight()

	if m.isNarrow() {
		if m.narrowView {
			return m.renderInspectorPane(rightW, bodyH)
		}
		return m.renderListPane(leftW, bodyH)
	}

	left := m.renderListPane(leftW, bodyH)
	right := m.renderInspectorPane(rightW, bodyH)

	sepLine := m.theme.Hairline.Render(" │ ")
	sepLines := make([]string, bodyH)
	for i := range sepLines {
		sepLines[i] = sepLine
	}
	sep := strings.Join(sepLines, "\n")

	return lipgloss.JoinHorizontal(lipgloss.Top, left, sep, right)
}

func (m Model) renderListPane(width, height int) string {
	titleStyle := m.theme.PaneTitle
	if m.focus == FocusList {
		titleStyle = m.theme.PaneTitleFocus
	}

	filtered := m.filteredEvents()

	titleLeft := titleStyle.Render("HTTP Requests") + " " + m.theme.Subtle.Render(fmt.Sprintf("(%d)", len(filtered)))
	var rightTag string
	if m.follow {
		rightTag = lipgloss.NewStyle().Foreground(m.theme.Success).Bold(true).Render("● LIVE")
	} else {
		rightTag = lipgloss.NewStyle().Foreground(m.theme.Warning).Render("⏸ PAUSED")
	}
	if m.isNarrow() && len(filtered) > 0 {
		rightTag = m.theme.Subtle.Render("[enter] inspect  ") + rightTag
	}

	gap := width - lipgloss.Width(titleLeft) - lipgloss.Width(rightTag)
	if gap < 1 {
		gap = 1
	}
	titleRow := titleLeft + strings.Repeat(" ", gap) + rightTag
	divider := m.theme.Hairline.Render(strings.Repeat("─", width))

	var lines []string
	lines = append(lines, titleRow, divider)

	if m.filtering || m.filterInput.Value() != "" {
		filterLine := m.filterInput.View()
		if !m.filtering {
			filterLine = m.theme.Muted.Render("/ "+m.filterInput.Value()) + " " + m.theme.Subtle.Render("[esc] clear")
		}
		lines = append(lines, filterLine, divider)
	}

	visibleRows := m.listVisibleRows()
	if len(filtered) == 0 {
		emptyH := max(3, height-len(lines))
		lines = append(lines, m.renderEmptyList(width, emptyH))
	} else {
		end := min(len(filtered), m.listOffset+visibleRows)
		selIdx := m.selectedIndex()
		for i := m.listOffset; i < end; i++ {
			lines = append(lines, m.renderRequestRow(filtered[i], i == selIdx, width))
		}
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		Render(strings.Join(lines, "\n"))
}

func (m Model) renderEmptyList(width, height int) string {
	var title, hint string
	if m.status == StatusError || m.status == StatusDisconnected {
		title = lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render("Relay disconnected")
		hint = m.theme.Muted.Render(TruncateEnd(m.statusErr, max(20, width-4))) + "\n\n" +
			m.theme.Subtle.Render("Press ") + m.theme.KeyHint.Render("R") + m.theme.Subtle.Render(" to reconnect")
	} else if m.filterInput.Value() != "" {
		title = m.theme.Muted.Render("No matching requests")
		hint = m.theme.Subtle.Render("Press ") + m.theme.KeyHint.Render("esc") + m.theme.Subtle.Render(" to clear filter")
	} else {
		title = m.spinner.View() + " " + m.theme.Muted.Render("Waiting for incoming webhooks…")
		if m.receivingURL != "" {
			var sample string
			if width >= len(m.receivingURL)+18 {
				sample = fmt.Sprintf("curl -X POST %s \\\n  -H 'Content-Type: application/json' \\\n  -d '{\"event\":\"ping\"}'", m.receivingURL)
			} else {
				sample = fmt.Sprintf("curl -X POST \\\n  %s \\\n  -H 'Content-Type: application/json' \\\n  -d '{\"event\":\"ping\"}'", m.receivingURL)
			}
			hint = m.theme.Subtle.Render("Send a test request:") + "\n\n" +
				lipgloss.NewStyle().Foreground(m.theme.Info).Render(sample)
		} else {
			hint = m.theme.Subtle.Render("Establishing tunnel connection…")
		}
	}

	block := title + "\n\n" + hint
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, block)
}

func (m Model) renderRequestRow(ev WebhookEvent, selected bool, width int) string {
	pointer := "  "
	if selected {
		pointer = lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render("▌ ")
	}

	ts := m.theme.Subtle.Render(ev.Timestamp.Format("15:04:05"))

	methodStyle := lipgloss.NewStyle().Foreground(m.theme.Info).Bold(true)
	method := methodStyle.Render(fmt.Sprintf("%-4s", TruncateEnd(ev.Method, 4)))

	statusStr := m.renderStatusCode(ev)
	durStr := m.theme.Subtle.Render(fmt.Sprintf("%5s", FormatDuration(ev.Duration)))

	replayTag := ""
	if ev.Replayed {
		replayTag = lipgloss.NewStyle().Foreground(m.theme.Accent).Render("↻ ")
	}

	fixedW := lipgloss.Width(pointer) + lipgloss.Width(ts) + 1 + lipgloss.Width(method) + 1 + lipgloss.Width(statusStr) + 1 + lipgloss.Width(durStr) + lipgloss.Width(replayTag)
	pathW := width - fixedW - 1
	var pathPart string
	if pathW >= 6 {
		pathPart = " " + m.theme.Muted.Render(TruncateMiddle(ev.Path, pathW))
	}

	line := fmt.Sprintf("%s%s %s %s%s %s%s", pointer, ts, method, replayTag, statusStr, durStr, pathPart)
	if selected {
		return m.theme.RowSelected.Width(width).Render(line)
	}
	return m.theme.RowNormal.Width(width).Render(line)
}

func (m Model) renderStatusCode(ev WebhookEvent) string {
	if ev.Err != "" || ev.StatusCode == 0 {
		return lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render("ERR")
	}
	codeStr := fmt.Sprintf("%-3d", ev.StatusCode)
	switch {
	case ev.StatusCode >= 200 && ev.StatusCode < 300:
		return lipgloss.NewStyle().Foreground(m.theme.Success).Bold(true).Render(codeStr)
	case ev.StatusCode >= 300 && ev.StatusCode < 400:
		return lipgloss.NewStyle().Foreground(m.theme.Info).Bold(true).Render(codeStr)
	case ev.StatusCode >= 400 && ev.StatusCode < 500:
		return lipgloss.NewStyle().Foreground(m.theme.Warning).Bold(true).Render(codeStr)
	default:
		return lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render(codeStr)
	}
}

func (m Model) renderInspectorPane(width, height int) string {
	titleStyle := m.theme.PaneTitle
	if m.focus == FocusInspector {
		titleStyle = m.theme.PaneTitleFocus
	}

	ev, ok := m.selectedEvent()
	if !ok {
		header := titleStyle.Render("Inspector")
		divider := m.theme.Hairline.Render(strings.Repeat("─", width))
		empty := lipgloss.Place(
			width,
			max(4, height-2),
			lipgloss.Center,
			lipgloss.Center,
			m.theme.Subtle.Render("Select a webhook request to inspect headers, JSON payload, and response"),
		)
		return lipgloss.NewStyle().Width(width).Height(height).Render(header + "\n" + divider + "\n" + empty)
	}

	meta := m.theme.Subtle.Render(fmt.Sprintf("%s · %s · %s",
		FormatDuration(ev.Duration),
		FormatBytes(len(ev.Body)),
		ev.Timestamp.Format("15:04:05"),
	))

	var outcome string
	if ev.Err != "" {
		outcome = m.theme.StatusError.Render("ERR")
	} else {
		shortText := ev.StatusText
		if len(shortText) > 12 {
			shortText = ""
		}
		outcome = m.renderStatusText(ev.StatusCode, shortText)
	}

	methodStyle := lipgloss.NewStyle().Foreground(m.theme.Info).Bold(true)
	if m.focus == FocusInspector {
		methodStyle = methodStyle.Underline(true)
	}
	methodBadge := methodStyle.Render(ev.Method)
	maxPathW := max(8, width-lipgloss.Width(methodBadge)-lipgloss.Width(outcome)-lipgloss.Width(meta)-5)
	pathText := m.theme.Value.Bold(true).Render(TruncateMiddle(ev.Path, maxPathW))

	summaryLeft := methodBadge + " " + pathText + "  " + outcome
	gap := width - lipgloss.Width(summaryLeft) - lipgloss.Width(meta)
	var summaryLine string
	if gap >= 1 {
		summaryLine = summaryLeft + strings.Repeat(" ", gap) + meta
	} else {
		summaryLine = summaryLeft
	}

	tabs := []InspectorTab{TabBody, TabHeaders, TabResponse, TabCurl}
	var tabParts []string
	for i, t := range tabs {
		label := fmt.Sprintf("%d %s", i+1, t.String())
		if t == TabHeaders && len(ev.Headers) > 0 {
			label = fmt.Sprintf("%d %s (%d)", i+1, t.String(), len(ev.Headers))
		}
		if t == m.activeTab {
			tabParts = append(tabParts, m.theme.TabActive.Render(label))
		} else {
			tabParts = append(tabParts, m.theme.TabInactive.Render(label))
		}
	}
	tabRowLeft := strings.Join(tabParts, "   ")
	rightHint := fmt.Sprintf("%3.0f%%", m.viewport.ScrollPercent()*100)
	if m.isNarrow() {
		rightHint = "[esc] list  " + rightHint
	}
	scrollPct := m.theme.Subtle.Render(rightHint)
	tabGap := width - lipgloss.Width(tabRowLeft) - lipgloss.Width(scrollPct)
	tabGap = max(tabGap, 1)
	tabRow := tabRowLeft + strings.Repeat(" ", tabGap) + scrollPct
	divider := m.theme.Hairline.Render(strings.Repeat("─", width))

	content := strings.Join([]string{
		summaryLine,
		tabRow,
		divider,
		m.viewport.View(),
	}, "\n")

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		Render(content)
}

func (m Model) renderStatusText(code int, text string) string {
	label := fmt.Sprintf("%d", code)
	if text != "" {
		label = fmt.Sprintf("%d %s", code, text)
	}
	switch {
	case code >= 200 && code < 300:
		return lipgloss.NewStyle().Foreground(m.theme.Success).Bold(true).Render(label)
	case code >= 300 && code < 400:
		return lipgloss.NewStyle().Foreground(m.theme.Info).Bold(true).Render(label)
	case code >= 400 && code < 500:
		return lipgloss.NewStyle().Foreground(m.theme.Warning).Bold(true).Render(label)
	default:
		return lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render(label)
	}
}

func (m Model) renderFooter() string {
	innerW := m.width - 2
	rule := m.theme.Hairline.Render(strings.Repeat("─", innerW))

	var left string
	if m.toastText != "" {
		switch m.toastType {
		case toastSuccess:
			left = m.theme.ToastSuccess.Render(m.toastText)
		case toastError:
			left = m.theme.ToastError.Render(m.toastText)
		default:
			left = m.theme.ToastInfo.Render(m.toastText)
		}
	} else if m.filtering {
		left = m.theme.Muted.Render("enter apply · esc clear filter")
	}

	hints := m.renderHints([]hintPair{
		{"↑/↓", "nav"},
		{"tab", "pane"},
		{"1-4", "tabs"},
		{"r", "replay"},
		{"c", "copy url"},
		{"/", "filter"},
		{"?", "help"},
		{"q", "quit"},
	})
	if m.width < 88 {
		hints = m.renderHints([]hintPair{
			{"↑/↓", "nav"},
			{"tab", "pane"},
			{"r", "replay"},
			{"c", "url"},
			{"?", "help"},
			{"q", "quit"},
		})
	}

	var bottom string
	if left == "" {
		bottom = hints
	} else {
		gap := innerW - lipgloss.Width(left) - lipgloss.Width(hints)
		if gap >= 2 {
			bottom = left + strings.Repeat(" ", gap) + hints
		} else {
			bottom = left
		}
	}

	return rule + "\n" + bottom
}

type hintPair struct {
	key  string
	desc string
}

func (m Model) renderHints(pairs []hintPair) string {
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, m.theme.KeyHint.Render(p.key)+" "+m.theme.KeyDesc.Render(p.desc))
	}
	return strings.Join(parts, m.theme.Subtle.Render(" · "))
}

func (m Model) renderHelpModal() string {
	rows := []struct{ k, d string }{
		{"↑ / k, ↓ / j", "Move selection or scroll inspector"},
		{"Tab", "Switch focus between list & inspector"},
		{"1 - 4 / [ ]", "Switch inspector tab (Body, Headers, Response, cURL)"},
		{"r", "Replay selected webhook to local server"},
		{"c", "Copy receiving webhook URL to clipboard"},
		{"y / C", "Copy request body / copy as cURL"},
		{"/", "Filter requests by status, header, or body"},
		{"f", "Toggle live auto-follow on new requests"},
		{"x", "Clear captured request history"},
		{"R", "Reconnect tunnel (when disconnected)"},
		{"? / Esc", "Close this help dialog"},
		{"q / Ctrl+C", "Quit whrelay"},
	}

	var b strings.Builder
	b.WriteString(m.theme.PaneTitleFocus.Render("whrelay — Keyboard Shortcuts"))
	b.WriteString("\n\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "%s  %s\n",
			m.theme.KeyHint.Width(14).Render(r.k),
			m.theme.Value.Render(r.d))
	}
	b.WriteString("\n")
	b.WriteString(m.theme.Subtle.Render("Press Esc or ? to return"))

	modal := m.theme.Modal.Render(b.String())
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
}

func formatClockDuration(d time.Duration) string {
	total := int(d.Seconds())
	h := total / 3600
	min := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, min, sec)
	}
	return fmt.Sprintf("%02d:%02d", min, sec)
}
