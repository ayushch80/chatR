package ui

import (
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

// clearExitWarningMsg is a internal Bubble Tea event triggering warning clearance
type clearExitWarningMsg struct{}

// triggerClearExitWarning waits 1 second then sends clearExitWarningMsg
func triggerClearExitWarning() tea.Cmd {
	return tea.Tick(1*time.Second, func(t time.Time) tea.Msg {
		return clearExitWarningMsg{}
	})
}

// recalculateLayout computes the optimal viewport size based on terminal dimensions,
// suggestions card status, and right-hand session column state.
func (m *Model) recalculateLayout() {
	if m.terminalWidth == 0 || m.terminalHeight == 0 {
		return
	}

	// Update text area width first to wrap contents correctly
	// Update text input width
	inputWidth := m.terminalWidth - 4
	if inputWidth < 20 {
		inputWidth = 20
	}
	m.textInput.SetWidth(inputWidth)

	headerHeight := 2
	footerHeight := 2 + m.textInput.Height()

	viewportHeight := m.terminalHeight - headerHeight - footerHeight

	// Deduct suggestions box if visible
	if len(m.dropdownMatches) > 0 && !m.isSelectingMessage && !m.isSelectingSession {
		matchesCount := len(m.dropdownMatches)
		if matchesCount > 5 {
			matchesCount = 5
		}
		suggestionsHeight := matchesCount + 3
		viewportHeight -= suggestionsHeight
	}

	if viewportHeight < 3 {
		viewportHeight = 3
	}

	viewportWidth := m.terminalWidth
	showSidebar := m.isSelectingSession || (m.terminalWidth >= 70)
	if showSidebar {
		sidebarWidth := 30
		viewportWidth = m.terminalWidth - sidebarWidth - 3
	}

	if viewportWidth < 20 {
		viewportWidth = 20
	}

	if !m.initialized {
		m.viewport = viewport.New(viewportWidth, viewportHeight)
		m.initialized = true
	} else {
		m.viewport.Width = viewportWidth
		m.viewport.Height = viewportHeight
	}

	selIdx := -1
	if m.isSelectingMessage {
		selIdx = m.selectedMessageIdx
	}
	m.viewport.SetContent(RenderMessages(m.activeSession.Messages, viewportWidth, m.styles, selIdx, m.expandToolCalls, m.toolCallRunning, m.toolOutputBuffer))
	m.viewport.GotoBottom()
}
