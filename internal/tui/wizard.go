package tui

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Connection wizard (Lead addition): step-by-step, live validation.
// Steps: 0 server address · 1 token · 2 test connection · 3 result.
// Diagnostics name the cause: DNS/host, refused/port, timeout,
// invalid address, expired/invalid token (401/403), HTTP status.

type connTestMsg struct{ err error }

type connTestFunc func(ctx context.Context, serverURL, token string) error

func defaultConnTest(ctx context.Context, serverURL, token string) error {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("invalid address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(serverURL, "/")+"/api/workspaces", nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errors.New("token expired or invalid (HTTP 401/403)")
	}
	if resp.StatusCode >= 400 {
		return httpError{status: resp.StatusCode}
	}
	return nil
}

type httpError struct{ status int }

func (e httpError) Error() string { return "server returned HTTP " + itoa(e.status) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// diagnoseConn classifies a test error into a human cause.
func diagnoseConn(err error) string {
	if err == nil {
		return "connected"
	}
	msg := err.Error()
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "host unreachable: DNS lookup failed for " + dnsErr.Name
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "timeout") || strings.Contains(msg, "i/o timeout") {
		return "timeout: server did not answer in time"
	}
	if strings.Contains(msg, "connection refused") {
		return "host unreachable: connection refused (check address/port)"
	}
	if strings.Contains(msg, "no such host") {
		return "host unreachable: no such host"
	}
	if strings.Contains(msg, "invalid address") {
		return "invalid address: use an absolute http(s) URL"
	}
	return msg
}

func wizardFooter(m Model) string {
	switch m.config.wizardStep {
	case 0:
		return "type address · Enter next · Esc hub · ? help"
	case 1:
		return "type token · Enter test · Esc back · ? help"
	case 2:
		return "Enter test connection · Esc back · ? help"
	default:
		return "Ctrl+S save · r retest · Esc back · ? help"
	}
}

func (m Model) wizardLines(width int) []string {
	step := m.config.wizardStep
	lines := []string{headingIcon() + " Connection wizard — step " + itoa(step+1) + "/4"}
	switch step {
	case 0:
		lines = append(lines, "1. Server address", "")
		lines = append(lines, "  "+m.configValueSegs(configServer))
		if e := m.config.fieldErr[configServer]; e != "" {
			lines = append(lines, "  ⚠ "+e)
		}
	case 1:
		lines = append(lines, "2. Token (from Sign in by email, or paste an API token)", "")
		lines = append(lines, "  "+m.configValueSegs(configToken))
		if e := m.config.fieldErr[configToken]; e != "" {
			lines = append(lines, "  ⚠ "+e)
		}
	case 2:
		lines = append(lines, "3. Test connection", "", "  Server: "+m.config.values[0], "  Token:  "+func() string {
			if m.config.values[1] == "" {
				return "(none)"
			}
			return "••••••••"
		}())
		if m.config.connTesting {
			lines = append(lines, "", "Testing…")
		} else if m.config.connStatus == "failed" {
			lines = append(lines, "", "⚠ Not connected: "+m.config.connErr)
		}
	case 3:
		if m.config.connStatus == "connected" {
			lines = append(lines, "", "● Connected to "+m.config.values[0], "Press Ctrl+S to save.")
		} else {
			lines = append(lines, "", "⚠ Not connected: "+m.config.connErr, "Fix the address/token and press r to retest.")
		}
	}
	for i := range lines {
		lines[i] = truncateRunes(lines[i], max(0, width-4))
	}
	return lines
}

func (m Model) runConnTest() (Model, tea.Cmd) {
	m.config.connTesting = true
	fn := m.config.connTest
	if fn == nil {
		fn = defaultConnTest
	}
	server, token := strings.TrimSpace(m.config.values[0]), strings.TrimSpace(m.config.values[1])
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	return m, func() tea.Msg { defer cancel(); return connTestMsg{err: fn(ctx, server, token)} }
}

func (m Model) applyConnTest(msg connTestMsg) Model {
	m.config.connTesting = false
	if msg.err == nil {
		m.config.connStatus, m.config.connErr = "connected", ""
	} else {
		m.config.connStatus, m.config.connErr = "failed", diagnoseConn(msg.err)
	}
	m.config.wizardStep = 3
	return m
}

// wizardEdit handles text editing for steps 0/1 (focus is the field).
func (m Model) wizardEdit(msg tea.KeyMsg) (Model, tea.Cmd) {
	f := m.config.focus
	switch {
	case msg.String() == "ctrl+u":
		m.config.values[f], m.config.cursors[f] = "", 0
	case msg.String() == "backspace":
		m.configEdit(-1, true)
	case msg.String() == "delete":
		m.configEdit(1, false)
	case msg.String() == "left":
		if m.config.cursors[f] > 0 {
			m.config.cursors[f]--
		}
	case msg.String() == "right":
		if m.config.cursors[f] < len([]rune(m.config.values[f])) {
			m.config.cursors[f]++
		}
	case msg.String() == "home":
		m.config.cursors[f] = 0
	case msg.String() == "end":
		m.config.cursors[f] = len([]rune(m.config.values[f]))
	case msg.Type == tea.KeySpace || msg.Type == tea.KeyRunes:
		for _, r := range msg.Runes {
			if r >= ' ' {
				m.configInsert(r)
			}
		}
	}
	return m, nil
}

// wizardBack goes one step up, asking Discard first when dirty.
func (m Model) wizardBack(prev int) (Model, tea.Cmd) {
	if m.sectionDirty(sectionWizard) {
		m.config.mode = configDiscard
		m.config.discardToHub = prev < 0
		m.config.discardToStep = prev
		if prev < 0 {
			m.config.discardToStep = -1
		}
		return m, nil
	}
	if prev < 0 {
		m.config.section = sectionHub
		return m, nil
	}
	m.config.wizardStep, m.config.focus = prev, configField(prev)
	return m, nil
}

func (m Model) handleWizardKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.config.connTesting {
		return m, nil
	}
	if matches(Keys.Help, key) {
		m.overlay = overlayHelp
		return m, nil
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.config.wizardStep {
	case 0:
		if matches(Keys.Close, key) {
			return m.wizardBack(-1)
		}
		if matches(Keys.Enter, key) {
			m.config.values[0] = strings.TrimSpace(m.config.values[0])
			if m.config.validateField(configServer) {
				m.config.wizardStep, m.config.focus = 1, configToken
			}
			return m, nil
		}
		return m.wizardEdit(msg)
	case 1:
		if matches(Keys.Close, key) {
			return m.wizardBack(0)
		}
		if matches(Keys.Enter, key) {
			m.config.values[1] = strings.TrimSpace(m.config.values[1])
			if m.config.validateField(configToken) {
				return m.runConnTest()
			}
			return m, nil
		}
		return m.wizardEdit(msg)
	case 2:
		switch {
		case matches(Keys.Enter, key):
			return m.runConnTest()
		case matches(Keys.Close, key):
			return m.wizardBack(1)
		}
	case 3:
		switch {
		case matches(Keys.Send, key) && m.config.connStatus == "connected":
			m = m.configSave()
			if m.config.mode == configSaved {
				m.config.section = sectionHub
				m.config.mode = configEditing
				m.notice = "Saved ✓ Connected"
			}
		case key == "r":
			return m.runConnTest()
		case matches(Keys.Close, key):
			return m.wizardBack(2)
		}
	}
	return m, nil
}
