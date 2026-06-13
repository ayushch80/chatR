package ui

import (
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"chatR/internal/chat"
	"chatR/internal/chat/providers/chatgpt"
	"chatR/internal/chat/providers/mock"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Msg types for async streaming
type providerStreamStartedMsg struct {
	sessionID string
	ch        <-chan chat.ResponseChunk
}

type providerChunkMsg struct {
	sessionID string
	chunk     chat.ResponseChunk
	ch        <-chan chat.ResponseChunk
}

type providerErrorMsg struct {
	sessionID string
	err       error
}

type checkConnectionMsg struct{}

func checkConnectionCmd() tea.Cmd {
	return tea.Tick(1*time.Second, func(t time.Time) tea.Msg {
		return checkConnectionMsg{}
	})
}

// Model represents the state of the terminal UI.
type Model struct {
	activeSession       *chat.Session
	sessions            []*chat.Session
	styles              Styles
	textInput           textarea.Model
	viewport            viewport.Model
	spinner             spinner.Model
	safetyMode          chat.SafetyMode
	isThinking          bool
	isWaitingApproval   bool
	pendingToolCall     *chat.ToolCall
	isSelectingSession  bool
	selectedSessionIdx  int
	isSelectingMessage  bool
	selectedMessageIdx  int
	dropdownIdx         int
	dropdownMatches     []string
	lastCtrlCTime       time.Time
	showExitWarning     bool
	inputHistory        []string
	historyIdx          int
	terminalWidth       int
	terminalHeight      int
	initialized         bool
	approvalInput       string // used to store 'y/n' simple input
	pastedTexts         map[string]string
	nextPasteID         int
	lastInputValue      string
	activePlaceholders  map[string]bool

	// Tool call and terminal interactive state
	activeToolCmd         *exec.Cmd
	activeToolStdin       io.WriteCloser
	activeToolCh          chan toolEvent
	toolOutputBuffer      string
	toolCallRunning       bool
	isTerminalInteractive bool
	expandToolCalls       bool
	provider              chat.Provider
	isVerifyingSystemPrompt bool
}

// NewModel initializes the chatR TUI model.
func NewModel() *Model {
	ti := textarea.New()
	ti.SetPromptFunc(2, func(lineIdx int) string {
		if lineIdx == 0 {
			return "> "
		}
		return "  "
	})
	ti.Placeholder = "Ask ChatGPT to build or debug something..."
	ti.FocusedStyle.Prompt = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorLavender)).Bold(true)
	ti.FocusedStyle.Text = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorBaseText))
	ti.FocusedStyle.Placeholder = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGray))
	ti.BlurredStyle.Prompt = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGray)).Bold(true)
	ti.BlurredStyle.Text = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGray))
	ti.ShowLineNumbers = false
	ti.SetHeight(3) // Make the input area 3 lines tall by default
	ti.CharLimit = 100000
	ti.Focus()

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorLavender))

	settings, err := chat.LoadSettings()
	var safetyMode chat.SafetyMode
	var prov chat.Provider
	if err == nil {
		safetyMode = chat.SafetyMode(settings.SafetyMode)
		switch settings.Provider {
		case "ChatGPT":
			prov = chatgpt.NewProvider()
		case "Mock":
			prov = mock.NewProvider()
		default:
			prov = mock.NewProvider()
		}
	} else {
		safetyMode = chat.SafetyBalanced
		prov = mock.NewProvider()
	}

	// Always start with a fresh new session on app startup
	active := chat.NewSession("New Chat")
	active.Messages = []chat.Message{
		{Role: "system", Content: "Welcome to chatR! Type /help to see available commands.", Timestamp: time.Now()},
	}

	loadedSessions, _ := chat.LoadAllSessions()
	sessions := append([]*chat.Session{active}, loadedSessions...)

	return &Model{
		activeSession:      active,
		sessions:           sessions,
		styles:             DefaultStyles(),
		textInput:          ti,
		spinner:            s,
		safetyMode:         safetyMode,
		selectedSessionIdx: 0,
		historyIdx:         -1,
		inputHistory:       []string{},
		pastedTexts:        make(map[string]string),
		nextPasteID:        1,
		lastInputValue:     "",
		activePlaceholders: make(map[string]bool),
		expandToolCalls:    false,
		provider:           prov,
	}
}

// Init initializes the Bubble Tea model.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		m.spinner.Tick,
		checkConnectionCmd(),
	)
}

// View constructs the overall terminal UI layout.
func (m *Model) View() string {
	if !m.initialized {
		return "Initializing chatR terminal UI...\n"
	}

	var viewBuilder strings.Builder

	// 1. HEADER
	title := m.styles.HeaderTitle.Render("chatR")
	sessionID := m.styles.HeaderSession.Render(fmt.Sprintf("Session: %s", m.activeSession.ID))
	
	// Safety style selector
	var safetyVal string
	switch m.safetyMode {
	case chat.SafetySafe:
		safetyVal = m.styles.HeaderSafetySafe.Render(string(chat.SafetySafe))
	case chat.SafetyBalanced:
		safetyVal = m.styles.HeaderSafetyBalanced.Render(string(chat.SafetyBalanced))
	case chat.SafetyAuto:
		safetyVal = m.styles.HeaderSafetyAuto.Render(string(chat.SafetyAuto))
	}
	
	provName := m.provider.Name()
	if cp, ok := m.provider.(interface{ IsConnected() bool }); ok {
		if cp.IsConnected() {
			provName += " (Connected)"
		} else {
			provName += " (Disconnected)"
		}
	}
	status := m.styles.HeaderStatus.Render(fmt.Sprintf("Provider: %s | Safety: %s", provName, safetyVal))
	
	// Format header string (fill spaces between title, session and status)
	headerText := fmt.Sprintf("%s %s", title, sessionID)
	spacing := m.terminalWidth - lipgloss.Width(headerText) - lipgloss.Width(status)
	if spacing < 1 {
		spacing = 1
	}
	headerLine := headerText + strings.Repeat(" ", spacing) + status
	viewBuilder.WriteString(headerLine + "\n")
	viewBuilder.WriteString(m.styles.FooterHelp.Render(strings.Repeat("─", m.terminalWidth)) + "\n")

	// 2. VIEWPORT / BODY (Or Two-Column Session Switcher, or Interactive Terminal)
	var bodyView string
	if m.isTerminalInteractive {
		var termHeader string
		if m.toolCallRunning {
			termHeader = m.styles.HeaderTitle.Render(" Interactive Terminal (Esc to return) ")
		} else {
			termHeader = m.styles.HeaderStatus.Render(" Tool Output Review (Esc to return) ")
		}
		boxStyle := lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(lipgloss.Color(ColorLavender)).
			Padding(0, 1).
			Width(m.terminalWidth - 2).
			Height(m.viewport.Height)
		
		bodyView = boxStyle.Render(fmt.Sprintf("%s\n\n%s", termHeader, m.toolOutputBuffer))
	} else {
		showSidebar := m.isSelectingSession || (m.terminalWidth >= 70)
		if showSidebar {
			// Left column: main chat viewport
			chatView := m.viewport.View()

			// Right column: sidebar history list
			var sidebar strings.Builder
			sidebarTitleText := " History "
			if m.isSelectingSession {
				sidebarTitleText = " History (Active) "
			}
			sidebar.WriteString(m.styles.HeaderTitle.Render(sidebarTitleText) + "\n\n")

			for i, s := range m.sessions {
				isActive := s.ID == m.activeSession.ID
				isHovered := m.isSelectingSession && i == m.selectedSessionIdx

				var marker strings.Builder
				if isActive {
					marker.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(ColorBlue)).Bold(true).Render("*"))
				} else {
					marker.WriteString(" ")
				}
				
				if isHovered {
					marker.WriteString(m.styles.UserPrefix.Render("> "))
				} else {
					marker.WriteString("  ")
				}
				
				titleText := s.Title
				maxTitleLen := 20
				if len(titleText) > maxTitleLen {
					titleText = titleText[:maxTitleLen-3] + "..."
				}
				
				item := fmt.Sprintf("%s%s", marker.String(), titleText)
				if isHovered {
					item = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorLavender)).Render(item)
				}
				sidebar.WriteString(item + "\n")
			}

			sidebarStyle := lipgloss.NewStyle().
				Border(lipgloss.NormalBorder(), false, false, false, true). // Left border only
				BorderForeground(lipgloss.Color(ColorGray)).
				PaddingLeft(2).
				Width(30).
				Height(m.viewport.Height)

			sidebarView := sidebarStyle.Render(sidebar.String())

			// Horizontal join
			bodyView = lipgloss.JoinHorizontal(lipgloss.Top, chatView, sidebarView)
		} else {
			// Single column viewport
			bodyView = m.viewport.View()
		}
	}
	viewBuilder.WriteString(bodyView + "\n")

	// 3. DROPDOWN & INPUT AREA
	if len(m.dropdownMatches) > 0 && !m.isSelectingMessage && !m.isSelectingSession && !m.isTerminalInteractive {
		var dropdownLines []string
		
		start := 0
		if m.dropdownIdx >= 5 {
			start = m.dropdownIdx - 4
		}
		end := start + 5
		if end > len(m.dropdownMatches) {
			end = len(m.dropdownMatches)
			start = end - 5
			if start < 0 {
				start = 0
			}
		}
		matchesToShow := m.dropdownMatches[start:end]

		for localIdx, match := range matchesToShow {
			globalIdx := start + localIdx
			marker := "  "
			if globalIdx == m.dropdownIdx {
				marker = "> "
			}
			line := fmt.Sprintf("%s%s", marker, match)
			if globalIdx == m.dropdownIdx {
				line = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorLavender)).Bold(true).Render(line)
			} else {
				line = m.styles.FooterHelp.Render(line)
			}
			dropdownLines = append(dropdownLines, line)
		}

		dropdownBox := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorGray)).
			Padding(0, 1).
			Margin(0, 0, 0, 1).
			Render(fmt.Sprintf("%s\n%s", m.styles.HeaderTitle.Render(" Suggestions "), strings.Join(dropdownLines, "\n")))

		viewBuilder.WriteString(dropdownBox + "\n")
	}

	viewBuilder.WriteString(m.styles.FooterHelp.Render(strings.Repeat("─", m.terminalWidth)) + "\n")
	
	var inputLine string
	if m.showExitWarning {
		inputLine = " " + lipgloss.NewStyle().Foreground(lipgloss.Color(ColorRed)).Bold(true).Render("Press Ctrl+C again to exit chatR!")
	} else if m.isThinking {
		inputLine = fmt.Sprintf(" %s %s", m.spinner.View(), m.styles.FooterHelp.Render("ChatGPT is thinking and preparing tools..."))
	} else if m.isWaitingApproval {
		promptMsg := m.styles.ToolSafetyWarning.Render(fmt.Sprintf("Approve %s execution? [y/N] ", m.pendingToolCall.Name))
		inputLine = " " + promptMsg
	} else if m.isSelectingSession {
		inputLine = " " + m.styles.FooterHelp.Render("Use Up/Down to navigate sessions. Press Enter to switch, Esc to close.")
	} else if m.isSelectingMessage {
		inputLine = " " + lipgloss.NewStyle().Foreground(lipgloss.Color(ColorCyan)).Bold(true).Render("Message Selection Mode: Up/Down (j/k) to navigate, c/Enter to copy content, Esc to close.")
	} else if m.isTerminalInteractive {
		if m.toolCallRunning {
			inputLine = " " + lipgloss.NewStyle().Foreground(lipgloss.Color(ColorYellow)).Bold(true).Render("Interactive Mode: Keys are piped to process. Press Esc to return, Ctrl+C to abort.")
		} else {
			inputLine = " " + lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGray)).Bold(true).Render("Output Review (read-only). Press Esc to return.")
		}
	} else if m.toolCallRunning {
		inputLine = " " + lipgloss.NewStyle().Foreground(lipgloss.Color(ColorYellow)).Bold(true).Render("Tool Running. Press Ctrl+T to open interactive terminal, Ctrl+C to abort.")
	} else {
		inputLine = fmt.Sprintf(" %s", m.stylePlaceholders(m.textInput.View()))
	}
	viewBuilder.WriteString(inputLine + "\n")

	// 4. FOOTER
	var footerHelp string
	if m.toolCallRunning {
		footerHelp = m.styles.FooterHelp.Render(" Ctrl+C: Abort Tool  │  Ctrl+T: Toggle Terminal  │  Ctrl+O: Toggle Expand")
	} else {
		footerHelp = m.styles.FooterHelp.Render(" Ctrl+C: Quit  │  Ctrl+N: New Chat  │  Ctrl+S: Toggle Safety  │  Ctrl+H: History  │  Ctrl+K: Select Msg  │  Ctrl+O: Expand Tools")
	}
	viewBuilder.WriteString(footerHelp)

	return viewBuilder.String()
}

// saveCurrentSettings persists user safety and provider settings to ~/.chatr/settings.json.
func (m *Model) saveCurrentSettings() {
	_ = chat.SaveSettings(&chat.Settings{
		SafetyMode: string(m.safetyMode),
		Provider:   m.provider.Name(),
	})
}

// saveActiveSession persists the active chat session to disk under ~/.chatr/sessions/<ID>/session.json.
// It will only write to disk if there is at least one user or assistant message.
func (m *Model) saveActiveSession() {
	userOrAssistantMsgs := 0
	for _, msg := range m.activeSession.Messages {
		if msg.Role == "user" || msg.Role == "assistant" {
			userOrAssistantMsgs++
		}
	}
	if userOrAssistantMsgs > 0 {
		m.activeSession.UpdatedAt = time.Now()
		_ = chat.SaveSession(m.activeSession)
	}
}

// getSelectableMessageIndices returns all indices of messages in the active session
// that are actually rendered in the viewport and can be selected/copied.
func (m *Model) getSelectableMessageIndices() []int {
	var indices []int
	for idx, msg := range m.activeSession.Messages {
		if msg.Role == "user" || msg.Role == "assistant" {
			indices = append(indices, idx)
		} else if msg.Role == "system" && msg.Content != "" {
			indices = append(indices, idx)
		}
	}
	return indices
}
