package tui

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	maxCapturedEvents = 500
	narrowBreakpoint  = 92
	toastDuration     = 3 * time.Second
)

// Messages processed by the TUI loop.
type (
	tunnelConnectedMsg struct {
		session *TunnelSession
		err     error
	}
	incomingWebhookMsg struct {
		payload WebhookPayload
	}
	tunnelDisconnectedMsg struct {
		err error
	}
	webhookProcessedMsg struct {
		event WebhookEvent
	}
	uptimeTickMsg time.Time
	toastClearMsg int
	demoTickMsg   int
)

type toastKind int

const (
	toastInfo toastKind = iota
	toastSuccess
	toastError
)

// Model implements tea.Model for the whrelay TUI.
type Model struct {
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc

	theme  Theme
	width  int
	height int

	// Tunnel state
	status        TunnelStatus
	statusErr     string
	userName      string
	receivingURL  string
	forwardingURL string
	connectedAt   time.Time
	now           time.Time
	session       *TunnelSession

	// Widgets
	spinner     spinner.Model
	viewport    viewport.Model
	filterInput textinput.Model

	// Events and navigation
	events      []WebhookEvent
	nextSeq     int
	selectedSeq int
	listOffset  int
	follow      bool

	// Telemetry
	totalCount   int
	okCount      int
	errCount     int
	totalLatency time.Duration

	// UI state
	focus      FocusPane
	activeTab  InspectorTab
	filtering  bool
	showHelp   bool
	narrowView bool // true when narrow terminal is viewing inspector full-pane
	toastText  string
	toastType  toastKind
	toastSeq   int
	demoStep   int
}

// NewModel constructs an initialized Bubble Tea Model.
func NewModel(cfg Config) Model {
	ctx, cancel := context.WithCancel(context.Background())
	theme := NewTheme(true)

	sp := spinner.New(
		spinner.WithSpinner(spinner.MiniDot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(theme.Warning)),
	)

	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "filter by status, body, header..."
	ti.CharLimit = 128
	ti.SetStyles(theme.InputStyles)

	vp := viewport.New(viewport.WithWidth(60), viewport.WithHeight(16))
	vp.SoftWrap = true
	vp.MouseWheelEnabled = true

	fwdURL := cfg.ForwardURL
	if fwdURL == "" {
		fwdURL = "http://localhost:" + cfg.Port + cfg.ForwardPath
	}

	m := Model{
		cfg:           cfg,
		ctx:           ctx,
		cancel:        cancel,
		theme:         theme,
		width:         120,
		height:        34,
		status:        StatusConnecting,
		forwardingURL: fwdURL,
		now:           time.Now(),
		spinner:       sp,
		viewport:      vp,
		filterInput:   ti,
		follow:        true,
		focus:         FocusList,
		activeTab:     TabBody,
	}
	m.recalcLayout()
	return m
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		tea.RequestBackgroundColor,
		m.spinner.Tick,
		uptimeTickCmd(),
	}
	if m.cfg.Connect != nil {
		cmds = append(cmds, connectCmd(m.ctx, m.cfg.Connect))
	}
	if m.cfg.DemoMode {
		cmds = append(cmds, demoTickCmd(0, 650*time.Millisecond))
	}
	return tea.Batch(cmds...)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.theme = NewTheme(msg.IsDark())
		m.filterInput.SetStyles(m.theme.InputStyles)
		m.spinner.Style = lipgloss.NewStyle().Foreground(m.theme.Warning)
		m.refreshInspectorContent()
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.recalcLayout()
		m.refreshInspectorContent()
		return m, nil

	case uptimeTickMsg:
		m.now = time.Time(msg)
		return m, uptimeTickCmd()

	case toastClearMsg:
		if int(msg) == m.toastSeq {
			m.toastText = ""
		}
		return m, nil

	case spinner.TickMsg:
		if m.status == StatusConnecting || len(m.events) == 0 {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case tunnelConnectedMsg:
		if msg.err != nil {
			m.status = StatusError
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.session = msg.session
		m.status = StatusOnline
		m.statusErr = ""
		m.userName = msg.session.UserName
		m.receivingURL = msg.session.ReceivingURL
		if msg.session.ForwardingURL != "" {
			m.forwardingURL = msg.session.ForwardingURL
		}
		m.connectedAt = time.Now()
		m.now = m.connectedAt
		m.recalcLayout()
		if m.session.Next != nil {
			cmds = append(cmds, waitForWebhookCmd(m.ctx, m.session))
		}
		return m, tea.Batch(cmds...)

	case incomingWebhookMsg:
		var batch []tea.Cmd
		if m.cfg.Forward != nil {
			batch = append(batch, forwardWebhookCmd(m.ctx, m.forwardingURL, m.cfg.Forward, msg.payload, false))
		}
		if m.session != nil && m.session.Next != nil {
			batch = append(batch, waitForWebhookCmd(m.ctx, m.session))
		}
		return m, tea.Batch(batch...)

	case tunnelDisconnectedMsg:
		if m.ctx.Err() != nil {
			return m, nil
		}
		m.status = StatusDisconnected
		if msg.err != nil {
			m.statusErr = msg.err.Error()
		} else {
			m.statusErr = "Connection closed by remote server"
		}
		return m, nil

	case webhookProcessedMsg:
		ev := msg.event
		m.addEvent(ev)
		if ev.Replayed {
			if ev.Err != "" {
				cmds = append(cmds, m.setToast("Replay failed: "+ev.Err, toastError))
			} else {
				cmds = append(cmds, m.setToast(fmt.Sprintf("✓ Replayed → %d %s (%s)", ev.StatusCode, ev.StatusText, FormatDuration(ev.Duration)), toastSuccess))
			}
		}
		return m, tea.Batch(cmds...)

	case demoTickMsg:
		if !m.cfg.DemoMode {
			return m, nil
		}
		step := int(msg)
		samples := demoWebhooks()
		if step < len(samples) {
			ev := samples[step]
			ev.Timestamp = time.Now()
			m.addEvent(ev)
			if step+1 < len(samples) {
				delay := 1400 * time.Millisecond
				if step == 0 {
					delay = 900 * time.Millisecond
				}
				return m, demoTickCmd(step+1, delay)
			}
		}
		return m, nil

	case tea.MouseMsg:
		mouse := msg.Mouse()
		switch msg.(type) {
		case tea.MouseWheelMsg:
			if m.focus == FocusInspector || m.width >= narrowBreakpoint || m.narrowView {
				var cmd tea.Cmd
				m.viewport, cmd = m.viewport.Update(msg)
				return m, cmd
			}
		case tea.MouseClickMsg:
			if mouse.Button == tea.MouseLeft {
				m.handleMouseClick(mouse.X, mouse.Y)
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKeyPress(msg)
	}

	return m, nil
}

func (m Model) handleKeyPress(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		m.shutdown()
		return m, tea.Quit
	}

	// Help overlay intercepts keys
	if m.showHelp {
		switch key {
		case "?", "esc", "q", "enter":
			m.showHelp = false
		}
		return m, nil
	}

	// Filter input mode
	if m.filtering {
		switch key {
		case "enter":
			m.filtering = false
			m.filterInput.Blur()
			m.ensureSelectionVisible()
			m.refreshInspectorContent()
			return m, nil
		case "esc":
			m.filtering = false
			m.filterInput.SetValue("")
			m.filterInput.Blur()
			m.ensureSelectionVisible()
			m.refreshInspectorContent()
			return m, nil
		default:
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.listOffset = 0
			m.selectFirstVisibleIfNeeded()
			m.refreshInspectorContent()
			return m, cmd
		}
	}

	switch key {
	case "q":
		m.shutdown()
		return m, tea.Quit

	case "?":
		m.showHelp = true
		return m, nil

	case "/":
		m.filtering = true
		m.focus = FocusList
		m.narrowView = false
		return m, m.filterInput.Focus()

	case "esc":
		if m.narrowView && m.isNarrow() {
			m.narrowView = false
			m.focus = FocusList
			return m, nil
		}
		if m.filterInput.Value() != "" {
			m.filterInput.SetValue("")
			m.listOffset = 0
			m.refreshInspectorContent()
			return m, m.setToast("Cleared filter", toastInfo)
		}
		return m, nil

	case "tab":
		if m.isNarrow() {
			m.narrowView = !m.narrowView
			if m.narrowView {
				m.focus = FocusInspector
			} else {
				m.focus = FocusList
			}
		} else {
			if m.focus == FocusList {
				m.focus = FocusInspector
			} else {
				m.focus = FocusList
			}
		}
		return m, nil

	case "enter":
		if m.isNarrow() && !m.narrowView && len(m.filteredEvents()) > 0 {
			m.narrowView = true
			m.focus = FocusInspector
			return m, nil
		}
		return m, nil

	case "1":
		m.setTab(TabBody)
		return m, nil
	case "2":
		m.setTab(TabHeaders)
		return m, nil
	case "3":
		m.setTab(TabResponse)
		return m, nil
	case "4":
		m.setTab(TabCurl)
		return m, nil
	case "[", "h", "left":
		m.prevTab()
		return m, nil
	case "]", "l", "right":
		m.nextTab()
		return m, nil

	case "j", "down":
		if m.focus == FocusInspector || (m.isNarrow() && m.narrowView) {
			m.viewport.ScrollDown(1)
		} else {
			m.moveSelection(1)
		}
		return m, nil

	case "k", "up":
		if m.focus == FocusInspector || (m.isNarrow() && m.narrowView) {
			m.viewport.ScrollUp(1)
		} else {
			m.moveSelection(-1)
		}
		return m, nil

	case "pgdown", "ctrl+d":
		if m.focus == FocusInspector || (m.isNarrow() && m.narrowView) {
			m.viewport.HalfPageDown()
		} else {
			m.moveSelection(5)
		}
		return m, nil

	case "pgup", "ctrl+u":
		if m.focus == FocusInspector || (m.isNarrow() && m.narrowView) {
			m.viewport.HalfPageUp()
		} else {
			m.moveSelection(-5)
		}
		return m, nil

	case "g", "home":
		if m.focus == FocusInspector || (m.isNarrow() && m.narrowView) {
			m.viewport.GotoTop()
		} else {
			m.selectIndex(0)
			m.follow = true
		}
		return m, nil

	case "G", "end":
		if m.focus == FocusInspector || (m.isNarrow() && m.narrowView) {
			m.viewport.GotoBottom()
		} else {
			filtered := m.filteredEvents()
			if len(filtered) > 0 {
				m.selectIndex(len(filtered) - 1)
			}
		}
		return m, nil

	case "f":
		m.follow = !m.follow
		if m.follow {
			m.selectIndex(0)
			return m, m.setToast("Live follow enabled", toastInfo)
		}
		return m, m.setToast("Live follow paused", toastInfo)

	case "c":
		if m.receivingURL != "" {
			return m, tea.Batch(
				tea.SetClipboard(m.receivingURL),
				m.setToast("✓ Copied receiving URL", toastSuccess),
			)
		}
		return m, nil

	case "y":
		if ev, ok := m.selectedEvent(); ok {
			return m, tea.Batch(
				tea.SetClipboard(ev.Body),
				m.setToast("✓ Copied payload body", toastSuccess),
			)
		}
		return m, nil

	case "C":
		if ev, ok := m.selectedEvent(); ok {
			curlCmd := FormatCurl(ev, m.forwardingURL)
			return m, tea.Batch(
				tea.SetClipboard(curlCmd),
				m.setToast("✓ Copied cURL command", toastSuccess),
			)
		}
		return m, nil

	case "r":
		if ev, ok := m.selectedEvent(); ok && m.cfg.Forward != nil {
			payload := WebhookPayload{
				Method:  ev.Method,
				Path:    ev.Path,
				Headers: copyHeaders(ev.Headers),
				Body:    ev.Body,
			}
			return m, forwardWebhookCmd(m.ctx, m.forwardingURL, m.cfg.Forward, payload, true)
		}
		return m, nil

	case "R":
		if (m.status == StatusDisconnected || m.status == StatusError) && m.cfg.Connect != nil {
			m.status = StatusConnecting
			m.statusErr = ""
			return m, tea.Batch(m.spinner.Tick, connectCmd(m.ctx, m.cfg.Connect))
		}
		return m, nil

	case "x":
		m.events = nil
		m.selectedSeq = 0
		m.listOffset = 0
		m.totalCount = 0
		m.okCount = 0
		m.errCount = 0
		m.totalLatency = 0
		m.refreshInspectorContent()
		return m, m.setToast("Cleared request history", toastInfo)
	}

	return m, nil
}

func (m *Model) handleMouseClick(x, y int) {
	// Header (~1) + Tunnel card (~4) + Pane border & title (~2) = row start around y=7
	listTopY := m.headerHeight() + m.cardHeight() + 2
	if m.filtering || m.filterInput.Value() != "" {
		listTopY++
	}
	listWidth, _ := m.paneWidths()
	if !m.isNarrow() && x >= listWidth {
		m.focus = FocusInspector
		return
	}
	if x < listWidth || m.isNarrow() {
		m.focus = FocusList
		rowIdx := y - listTopY
		if rowIdx >= 0 {
			idx := m.listOffset + rowIdx
			filtered := m.filteredEvents()
			if idx >= 0 && idx < len(filtered) {
				m.selectIndex(idx)
			}
		}
	}
}

func (m *Model) addEvent(ev WebhookEvent) {
	m.nextSeq++
	ev.Seq = m.nextSeq
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	if ev.Method == "" {
		ev.Method = "POST"
	}
	if ev.Path == "" {
		ev.Path = m.cfg.ForwardPath
	}

	m.totalCount++
	if ev.Err == "" && ev.StatusCode >= 200 && ev.StatusCode < 400 {
		m.okCount++
	} else {
		m.errCount++
	}
	m.totalLatency += ev.Duration

	wasAtTop := m.selectedSeq == 0 || (len(m.events) > 0 && m.selectedSeq == m.events[0].Seq)
	m.events = append([]WebhookEvent{ev}, m.events...)
	if len(m.events) > maxCapturedEvents {
		m.events = m.events[:maxCapturedEvents]
	}

	if m.follow && wasAtTop {
		m.selectedSeq = ev.Seq
		m.listOffset = 0
		m.refreshInspectorContent()
	} else if m.selectedSeq == 0 {
		m.selectedSeq = ev.Seq
		m.refreshInspectorContent()
	}
}

func (m *Model) filteredEvents() []WebhookEvent {
	q := strings.TrimSpace(strings.ToLower(m.filterInput.Value()))
	if q == "" {
		return m.events
	}
	out := make([]WebhookEvent, 0, len(m.events))
	for _, ev := range m.events {
		if matchesFilter(ev, q) {
			out = append(out, ev)
		}
	}
	return out
}

func matchesFilter(ev WebhookEvent, q string) bool {
	if strings.Contains(strings.ToLower(ev.Method), q) ||
		strings.Contains(strings.ToLower(ev.Path), q) ||
		strings.Contains(strings.ToLower(ev.Body), q) ||
		strings.Contains(strings.ToLower(ev.Err), q) ||
		strings.Contains(strings.ToLower(ev.StatusText), q) ||
		strings.Contains(strconv.Itoa(ev.StatusCode), q) {
		return true
	}
	for k, v := range ev.Headers {
		if strings.Contains(strings.ToLower(k), q) || strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	return false
}

func (m *Model) selectedEvent() (WebhookEvent, bool) {
	filtered := m.filteredEvents()
	if len(filtered) == 0 {
		return WebhookEvent{}, false
	}
	for _, ev := range filtered {
		if ev.Seq == m.selectedSeq {
			return ev, true
		}
	}
	return filtered[0], true
}

func (m *Model) selectedIndex() int {
	filtered := m.filteredEvents()
	for i, ev := range filtered {
		if ev.Seq == m.selectedSeq {
			return i
		}
	}
	return 0
}

func (m *Model) selectFirstVisibleIfNeeded() {
	filtered := m.filteredEvents()
	if len(filtered) == 0 {
		m.selectedSeq = 0
		return
	}
	for _, ev := range filtered {
		if ev.Seq == m.selectedSeq {
			return
		}
	}
	m.selectedSeq = filtered[0].Seq
}

func (m *Model) selectIndex(idx int) {
	filtered := m.filteredEvents()
	if len(filtered) == 0 {
		m.selectedSeq = 0
		m.listOffset = 0
		m.refreshInspectorContent()
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(filtered) {
		idx = len(filtered) - 1
	}
	m.selectedSeq = filtered[idx].Seq
	if idx > 0 {
		m.follow = false
	}
	m.ensureSelectionVisible()
	m.refreshInspectorContent()
}

func (m *Model) moveSelection(delta int) {
	filtered := m.filteredEvents()
	if len(filtered) == 0 {
		return
	}
	cur := m.selectedIndex()
	m.selectIndex(cur + delta)
}

func (m *Model) ensureSelectionVisible() {
	rows := m.listVisibleRows()
	if rows <= 0 {
		return
	}
	idx := m.selectedIndex()
	if idx < m.listOffset {
		m.listOffset = idx
	}
	if idx >= m.listOffset+rows {
		m.listOffset = idx - rows + 1
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}
}

func (m *Model) setTab(t InspectorTab) {
	m.activeTab = t
	m.refreshInspectorContent()
	m.viewport.GotoTop()
}

func (m *Model) nextTab() {
	m.setTab((m.activeTab + 1) % 4)
}

func (m *Model) prevTab() {
	m.setTab((m.activeTab + 3) % 4)
}

func (m *Model) setToast(text string, kind toastKind) tea.Cmd {
	m.toastSeq++
	m.toastText = text
	m.toastType = kind
	seq := m.toastSeq
	return tea.Tick(toastDuration, func(time.Time) tea.Msg {
		return toastClearMsg(seq)
	})
}

func (m *Model) shutdown() {
	m.cancel()
	if m.session != nil && m.session.Close != nil {
		m.session.Close()
	}
}

func (m *Model) isNarrow() bool {
	return m.width < narrowBreakpoint
}

func (m *Model) headerHeight() int {
	return 1
}

func (m *Model) cardHeight() int {
	if m.width < 78 {
		return 5
	}
	return 4
}

func (m *Model) footerHeight() int {
	return 2
}

func (m *Model) bodyHeight() int {
	h := m.height - m.headerHeight() - m.cardHeight() - m.footerHeight()
	h = max(h, 8)
	return h
}

func (m *Model) paneWidths() (int, int) {
	avail := m.width - 2 // horizontal padding 1 left + 1 right
	avail = max(avail, 36)
	if m.isNarrow() {
		return avail, avail
	}
	dividerW := 3 // " │ "
	left := int(float64(avail-dividerW) * 0.36)
	left = max(left, 32)
	left = min(left, 46)
	right := avail - dividerW - left
	return left, right
}

func (m *Model) listVisibleRows() int {
	// Title line (1) + subtle rule (1)
	rows := m.bodyHeight() - 2
	if m.filtering || m.filterInput.Value() != "" {
		rows -= 2
	}
	if rows < 1 {
		rows = 1
	}
	return rows
}

func (m *Model) recalcLayout() {
	_, rightW := m.paneWidths()
	vpW := rightW
	vpW = max(vpW, 20)
	// Inspector header: summary(1) + tabs(1) + divider(1) = 3 vertical
	vpH := m.bodyHeight() - 3
	vpH = max(vpH, 4)
	m.viewport.SetWidth(vpW)
	m.viewport.SetHeight(vpH)

	leftW, _ := m.paneWidths()
	m.filterInput.SetWidth(max(12, leftW-4))
}

func (m *Model) refreshInspectorContent() {
	ev, ok := m.selectedEvent()
	if !ok {
		m.viewport.SetContent("")
		return
	}

	vpW := m.viewport.Width()
	var content string
	switch m.activeTab {
	case TabBody:
		if ev.Err != "" {
			errBanner := lipgloss.NewStyle().
				Foreground(m.theme.Danger).
				Bold(true).
				Render("✕ Delivery Error: "+ev.Err) + "\n" +
				m.theme.Muted.Render("Target: "+m.forwardingURL) + "\n\n"
			content = errBanner + FormatBody(ev.Body, m.theme)
		} else {
			content = FormatBody(ev.Body, m.theme)
		}
	case TabHeaders:
		content = FormatHeaders(ev.Headers, m.theme, vpW)
	case TabResponse:
		if ev.Err != "" {
			content = lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render("✕ "+ev.Err) + "\n\n" +
				m.theme.Muted.Render("No HTTP response received from local target.")
		} else {
			statusLine := fmt.Sprintf("%s %d %s  ·  %s",
				m.theme.Label.Render("Status"),
				ev.StatusCode,
				ev.StatusText,
				m.theme.Muted.Render(FormatDuration(ev.Duration)),
			)
			respHeaders := FormatHeaders(ev.ResponseHeaders, m.theme, vpW)
			respBody := FormatBody(ev.ResponseBody, m.theme)
			content = statusLine + "\n\n" +
				m.theme.Label.Render("Response Headers") + "\n" +
				respHeaders + "\n\n" +
				m.theme.Label.Render("Response Body") + "\n" +
				respBody
		}
	case TabCurl:
		curlStr := FormatCurl(ev, m.forwardingURL)
		content = lipgloss.NewStyle().Foreground(m.theme.Info).Render(curlStr)
	}
	m.viewport.SetContent(content)
}

func copyHeaders(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}
	dst := make(map[string]string, len(src))
	maps.Copy(dst, src)
	return dst
}

// Commands

func uptimeTickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return uptimeTickMsg(t)
	})
}

func connectCmd(ctx context.Context, connect ConnectFunc) tea.Cmd {
	return func() tea.Msg {
		session, err := connect(ctx)
		return tunnelConnectedMsg{session: session, err: err}
	}
}

func waitForWebhookCmd(ctx context.Context, session *TunnelSession) tea.Cmd {
	return func() tea.Msg {
		payload, err := session.Next(ctx)
		if err != nil {
			return tunnelDisconnectedMsg{err: err}
		}
		return incomingWebhookMsg{payload: payload}
	}
}

func forwardWebhookCmd(ctx context.Context, forwardURL string, fn ForwardFunc, payload WebhookPayload, replayed bool) tea.Cmd {
	return func() tea.Msg {
		ev := fn(ctx, forwardURL, payload, replayed)
		return webhookProcessedMsg{event: ev}
	}
}

func demoTickCmd(step int, delay time.Duration) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg {
		return demoTickMsg(step)
	})
}

func demoWebhooks() []WebhookEvent {
	return []WebhookEvent{
		{
			Method:     "POST",
			Path:       "/webhooks/stripe",
			StatusCode: 200,
			StatusText: "OK",
			Duration:   14 * time.Millisecond,
			Headers: map[string]string{
				"Content-Type":     "application/json",
				"Stripe-Signature": "t=1733557342,v1=8f92e1a4c60b3d7f",
				"User-Agent":       "Stripe/1.0 (+https://stripe.com/docs/webhooks)",
				"X-Request-Id":     "req_9xK2mLpQ8zR1",
			},
			Body: `{"id":"evt_3QR8xK2eZvKYlo2C18aB","object":"event","type":"checkout.session.completed","api_version":"2024-06-20","data":{"object":{"id":"cs_test_a1b2c3d4","amount_total":4900,"currency":"usd","customer_email":"ada@example.dev","payment_status":"paid"}}}`,
			ResponseHeaders: map[string]string{
				"Content-Type": "application/json",
			},
			ResponseBody: `{"received":true,"processed_in_ms":11}`,
		},
		{
			Method:     "POST",
			Path:       "/webhooks/github",
			StatusCode: 202,
			StatusText: "Accepted",
			Duration:   6 * time.Millisecond,
			Headers: map[string]string{
				"Content-Type":        "application/json",
				"User-Agent":          "GitHub-Hookshot/7b4c210",
				"X-GitHub-Delivery":   "d8a12f40-b411-11ef-9c12-4b88e2a10199",
				"X-GitHub-Event":      "pull_request",
				"X-Hub-Signature-256": "sha256=e3b0c44298fc1c149afbf4c8996fb924",
			},
			Body: `{"action":"opened","number":142,"pull_request":{"title":"feat: redesign terminal UI with Bubble Tea v2","user":{"login":"yagnikpt"},"merged":false},"repository":{"full_name":"yagnikpt/webhook-relay"}}`,
			ResponseHeaders: map[string]string{
				"Content-Type": "application/json",
			},
			ResponseBody: `{"queued":true}`,
		},
		{
			Method:     "POST",
			Path:       "/webhooks/linear",
			StatusCode: 500,
			StatusText: "Internal Server Error",
			Duration:   42 * time.Millisecond,
			Headers: map[string]string{
				"Content-Type":    "application/json",
				"Linear-Delivery": "a19f02c8-21bb-49f1-8b42-90f1e2c8a311",
				"Linear-Event":    "Issue",
				"User-Agent":      "Linear-Webhook/1.0",
			},
			Body: `{"action":"update","type":"Issue","data":{"id":"iss_4491","identifier":"WHR-88","title":"Handle invalid signature gracefully","priority":1,"state":{"name":"In Progress"}}}`,
			ResponseHeaders: map[string]string{
				"Content-Type": "application/json",
			},
			ResponseBody: `{"error":"database connection pool exhausted"}`,
		},
	}
}
