package ui

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"chatR/internal/chat"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Tool execution messages and event types
type toolEvent struct {
	chunk string
	err   error
	done  bool
}

// maxToolOutputBuffer is the maximum size of the live output buffer in bytes.
// When exceeded, the buffer is tail-truncated to this size.
const maxToolOutputBuffer = 8 * 1024 // 8KB

type toolStartedMsg struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	ch    chan toolEvent
}

type toolOutputMsg struct {
	chunk string
}

type toolFinishedMsg struct {
	err error
}

// toolWriter captures stdout/stderr and streams it to the Bubble Tea model.
// It sanitizes binary output to prevent terminal corruption.
type toolWriter struct {
	ch chan toolEvent
}

func (tw *toolWriter) Write(p []byte) (n int, err error) {
	tw.ch <- toolEvent{chunk: sanitizeOutput(string(p))}
	return len(p), nil
}

// sanitizeOutput replaces non-printable characters (except common whitespace)
// with a dot to prevent terminal corruption from binary data.
func sanitizeOutput(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t' || r == '\r':
			b.WriteRune(r)
		case r >= 32 && r < 127:
			b.WriteRune(r)
		default:
			b.WriteByte('.')
		}
	}
	return b.String()
}

// translateKey maps Bubble Tea key inputs to terminal input bytes for bash stdin
func translateKey(key string) []byte {
	switch key {
	case "enter":
		return []byte("\n")
	case "space":
		return []byte(" ")
	case "tab":
		return []byte("\t")
	case "backspace":
		return []byte("\x7f") // ASCII DEL
	case "up":
		return []byte("\x1b[A")
	case "down":
		return []byte("\x1b[B")
	case "right":
		return []byte("\x1b[C")
	case "left":
		return []byte("\x1b[D")
	default:
		if len(key) == 1 {
			return []byte(key)
		}
		return nil
	}
}

// waitForToolOutput listens on the toolEvent channel and returns tea.Cmd
func waitForToolOutput(ch chan toolEvent) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		if ev.done {
			return toolFinishedMsg{err: ev.err}
		}
		return toolOutputMsg{chunk: ev.chunk}
	}
}

// triggerProviderResponse requests a streaming response from the current provider.
func (m *Model) triggerProviderResponse() tea.Cmd {
	sessionID := m.activeSession.ID
	// Make a copy of messages to prevent concurrency issues
	msgs := make([]chat.Message, len(m.activeSession.Messages))
	copy(msgs, m.activeSession.Messages)

	return func() tea.Msg {
		ch, err := m.provider.SendMessage(context.Background(), msgs)
		if err != nil {
			return providerErrorMsg{sessionID: sessionID, err: err}
		}
		return providerStreamStartedMsg{sessionID: sessionID, ch: ch}
	}
}

// waitForProviderChunk waits for a single ResponseChunk from the channel.
func waitForProviderChunk(sessionID string, ch <-chan chat.ResponseChunk) tea.Cmd {
	return func() tea.Msg {
		chunk, ok := <-ch
		if !ok {
			return providerChunkMsg{
				sessionID: sessionID,
				chunk:     chat.ResponseChunk{Done: true},
			}
		}
		return providerChunkMsg{
			sessionID: sessionID,
			chunk:     chunk,
			ch:        ch,
		}
	}
}

// triggerToolExecution starts command execution using bash in the background
func (m *Model) triggerToolExecution(tc *chat.ToolCall) tea.Cmd {
	return func() tea.Msg {
		if tc.Name == "help" {
			ch := make(chan toolEvent, 10)
			var output string
			toolArg := strings.TrimSpace(tc.Args["tool"])
			if toolArg != "" {
				switch strings.ToLower(toolArg) {
				case "run-command":
					output = "Tool: run-command\nDescription: Executes a shell command on the user's system.\nArguments:\n  - command: The shell command to run (passed in <body> or args).\n  - timeout: Optional timeout in seconds."
				case "write-file":
					output = "Tool: write-file\nDescription: Writes contents to a file on the user's system.\nArguments:\n  - path: The target file path.\n  - type: 'relative' (default) or 'absolute'."
				case "delete-file":
					output = "Tool: delete-file\nDescription: Deletes a file on the user's system.\nArguments:\n  - path: The target file path.\n  - type: 'relative' (default) or 'absolute'."
				case "help":
					output = "Tool: help\nDescription: Displays help information for available tools.\nArguments:\n  - tool: Optional name of the tool to get help for."
				default:
					output = fmt.Sprintf("Error: Unknown tool %q.\nAvailable tools: run-command, write-file, delete-file, help.", toolArg)
				}
			} else {
				output = "Available Tools:\n  - run-command: Executes a shell command on the user's system.\n  - write-file: Writes contents to a file on the user's system.\n  - delete-file: Deletes a file on the user's system.\n  - help: Displays help information for available tools.\n\nUse <help><tool>tool_name</tool></help> for details on a specific tool."
			}

			ch <- toolEvent{chunk: output}
			ch <- toolEvent{done: true}
			close(ch)
			return toolStartedMsg{
				cmd:   nil,
				stdin: nil,
				ch:    ch,
			}
		}

		if tc.Name == "write-file" {
			ch := make(chan toolEvent, 10)
			filePath := tc.Args["path"]
			if filePath == "" {
				ch <- toolEvent{err: fmt.Errorf("missing 'path' argument for write-file")}
				ch <- toolEvent{done: true}
				close(ch)
				return toolStartedMsg{cmd: nil, stdin: nil, ch: ch}
			}

			isAbsolute := strings.ToLower(tc.Args["type"]) == "absolute"
			var err error
			var finalPath string
			if isAbsolute {
				finalPath = filePath
			} else {
				pwd, errpwd := os.Getwd()
				if errpwd != nil {
					err = fmt.Errorf("failed to get working directory: %w", errpwd)
				} else {
					finalPath = filepath.Join(pwd, filePath)
				}
			}

			if err == nil {
				parentDir := filepath.Dir(finalPath)
				err = os.MkdirAll(parentDir, 0755)
				if err == nil {
					err = os.WriteFile(finalPath, []byte(tc.Body), 0644)
				}
			}

			var output string
			if err != nil {
				output = fmt.Sprintf("Error writing file %q: %v", filePath, err)
				ch <- toolEvent{chunk: output, err: err}
			} else {
				output = fmt.Sprintf("Successfully wrote %d bytes to file %q", len(tc.Body), filePath)
				ch <- toolEvent{chunk: output}
			}
			ch <- toolEvent{done: true}
			close(ch)
			return toolStartedMsg{cmd: nil, stdin: nil, ch: ch}
		}

		if tc.Name == "delete-file" {
			ch := make(chan toolEvent, 10)
			filePath := tc.Args["path"]
			if filePath == "" {
				ch <- toolEvent{err: fmt.Errorf("missing 'path' argument for delete-file")}
				ch <- toolEvent{done: true}
				close(ch)
				return toolStartedMsg{cmd: nil, stdin: nil, ch: ch}
			}

			isAbsolute := strings.ToLower(tc.Args["type"]) == "absolute"
			var err error
			var finalPath string
			if isAbsolute {
				finalPath = filePath
			} else {
				pwd, errpwd := os.Getwd()
				if errpwd != nil {
					err = fmt.Errorf("failed to get working directory: %w", errpwd)
				} else {
					finalPath = filepath.Join(pwd, filePath)
				}
			}

			if err == nil {
				err = os.Remove(finalPath)
			}

			var output string
			if err != nil {
				output = fmt.Sprintf("Error deleting file %q: %v", filePath, err)
				ch <- toolEvent{chunk: output, err: err}
			} else {
				output = fmt.Sprintf("Successfully deleted file %q", filePath)
				ch <- toolEvent{chunk: output}
			}
			ch <- toolEvent{done: true}
			close(ch)
			return toolStartedMsg{cmd: nil, stdin: nil, ch: ch}
		}

		if tc.Name != "run-command" {
			return toolFinishedMsg{
				err: fmt.Errorf("Unknown tool %q. Available tools: run-command, write-file, delete-file, help.", tc.Name),
			}
		}

		// Default command is tc.Body
		cmdStr := tc.Body
		if cmdStr == "" {
			cmdStr = tc.Args["command"]
		}

		var timeout time.Duration
		if tc.Args != nil {
			if tStr, ok := tc.Args["timeout"]; ok {
				if tSec, err := strconv.Atoi(tStr); err == nil && tSec > 0 {
					timeout = time.Duration(tSec) * time.Second
				}
			}
		}

		var ctx context.Context
		var cancel context.CancelFunc
		if timeout > 0 {
			ctx, cancel = context.WithTimeout(context.Background(), timeout)
		} else {
			ctx, cancel = context.WithCancel(context.Background())
		}

		// Spawn child process under context using the platform shell
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "cmd.exe", "/C", cmdStr)
		} else {
			cmd = exec.CommandContext(ctx, "bash", "-c", cmdStr)
		}
		if pwd, err := os.Getwd(); err == nil {
			cmd.Dir = pwd
		}

		stdin, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			return toolFinishedMsg{err: fmt.Errorf("failed to create stdin pipe: %w", err)}
		}

		ch := make(chan toolEvent, 100)
		tw := &toolWriter{ch: ch}
		cmd.Stdout = tw
		cmd.Stderr = tw

		err = cmd.Start()
		if err != nil {
			cancel()
			return toolFinishedMsg{err: fmt.Errorf("failed to start bash: %w", err)}
		}

		// Wait in a separate goroutine
		go func() {
			waitErr := cmd.Wait()
			cancel()
			time.Sleep(50 * time.Millisecond) // flush remaining output events
			ch <- toolEvent{done: true, err: waitErr}
			close(ch)
		}()

		return toolStartedMsg{
			cmd:   cmd,
			stdin: stdin,
			ch:    ch,
		}
	}
}

// Update handles incoming messages and updates TUI state.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case checkConnectionMsg:
		return m, checkConnectionCmd()
	case clearExitWarningMsg:
		m.showExitWarning = false
	case tea.KeyMsg:
		// Terminal Interactive Mode Key Interception
		if m.isTerminalInteractive {
			keyStr := msg.String()
			if keyStr == "esc" {
				m.isTerminalInteractive = false
				m.recalculateLayout()
				return m, nil
			}
			if keyStr == "ctrl+c" {
				if m.activeToolCmd != nil && m.activeToolCmd.Process != nil {
					_ = m.activeToolCmd.Process.Kill()
				}
				return m, nil
			}
			if keyStr == "ctrl+t" {
				m.isTerminalInteractive = false
				m.recalculateLayout()
				return m, nil
			}
			// Pipe any other key input to the active command's stdin
			if m.activeToolStdin != nil {
				bytes := translateKey(keyStr)
				if len(bytes) > 0 {
					_, _ = m.activeToolStdin.Write(bytes)
				}
			}
			return m, nil
		}

		// Global exit handler: requires 2 presses within 1 second
		if msg.String() == "ctrl+c" {
			// If a tool call is running and we are not in interactive mode, ctrl+c kills it
			if m.toolCallRunning {
				if m.activeToolCmd != nil && m.activeToolCmd.Process != nil {
					_ = m.activeToolCmd.Process.Kill()
				}
				return m, nil
			}

			now := time.Now()
			if !m.lastCtrlCTime.IsZero() && now.Sub(m.lastCtrlCTime) <= 1*time.Second {
				return m, tea.Quit
			}
			m.lastCtrlCTime = now
			m.showExitWarning = true
			return m, triggerClearExitWarning()
		}

		// Message Selection Mode (for copying content)
		if m.isSelectingMessage {
			selectable := m.getSelectableMessageIndices()
			currPos := -1
			for i, idx := range selectable {
				if idx == m.selectedMessageIdx {
					currPos = i
					break
				}
			}
			if currPos == -1 && len(selectable) > 0 {
				currPos = len(selectable) - 1
				m.selectedMessageIdx = selectable[currPos]
			}

			switch msg.String() {
			case "up", "k":
				if currPos > 0 {
					currPos--
					m.selectedMessageIdx = selectable[currPos]
					m.recalculateLayout()
				}
			case "down", "j":
				if currPos < len(selectable)-1 {
					currPos++
					m.selectedMessageIdx = selectable[currPos]
					m.recalculateLayout()
				}
			case "c", "C", "enter":
				if len(selectable) > 0 && m.selectedMessageIdx >= 0 && m.selectedMessageIdx < len(m.activeSession.Messages) {
					msgToCopy := m.activeSession.Messages[m.selectedMessageIdx]
					
					var contentToCopy string
					if msgToCopy.Role == "user" {
						contentToCopy = CleanUserMessageContent(msgToCopy.Content)
					} else if msgToCopy.Role == "assistant" {
						contentToCopy = CleanMessageContent(msgToCopy.Content)
					} else {
						contentToCopy = msgToCopy.Content
					}

					err := clipboard.WriteAll(contentToCopy)

					m.isSelectingMessage = false
					m.recalculateLayout()

					if err == nil {
						m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
							Role:      "system",
							Content:   "[System] Message content successfully copied to clipboard!",
							Timestamp: time.Now(),
						})
					} else {
						m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
							Role:      "system",
							Content:   "[System] Failed to copy to clipboard: " + err.Error(),
							Timestamp: time.Now(),
						})
					}
					m.saveActiveSession()
					m.recalculateLayout()
				}
			case "esc", "i":
				m.isSelectingMessage = false
				m.recalculateLayout()
			}
			return m, nil
		}

		// Toggle sessions sidebar
		if m.isSelectingSession {
			switch msg.String() {
			case "up", "k":
				if m.selectedSessionIdx > 0 {
					m.selectedSessionIdx--
				}
			case "down", "j":
				if m.selectedSessionIdx < len(m.sessions)-1 {
					m.selectedSessionIdx++
				}
			case "enter":
				m.activeSession = m.sessions[m.selectedSessionIdx]
				m.isSelectingSession = false
				m.recalculateLayout()
			case "esc", "ctrl+h":
				m.isSelectingSession = false
				m.recalculateLayout()
			}
			return m, nil
		}

		// Tool Approval Mode Input
		if m.isWaitingApproval {
			switch msg.String() {
			case "y", "Y":
				m.isWaitingApproval = false
				m.isThinking = true
				cmds = append(cmds, m.triggerToolExecution(m.pendingToolCall))
				m.pendingToolCall = nil
				m.recalculateLayout()
			case "n", "N", "esc":
				m.isWaitingApproval = false
				m.pendingToolCall = nil
				// Append a cancellation tool message
				m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
					Role:      "tool",
					Content:   "Error: Tool execution rejected by user.",
					Timestamp: time.Now(),
				})
				m.recalculateLayout()
			}
			return m, tea.Batch(cmds...)
		}

		// Normal Mode Keybindings
		switch msg.String() {
		case "tab":
			if len(m.dropdownMatches) > 0 {
				match := m.dropdownMatches[m.dropdownIdx]
				m.textInput.SetValue(match)
				m.textInput.SetCursor(len(match))
				
				// Clear matches since they finished autocompletion
				m.dropdownMatches = nil
				m.dropdownIdx = 0
				m.recalculateLayout()
			}
			return m, nil

		case "ctrl+n": // New Chat
			newSess := chat.NewSession("New Chat")
			newSess.Messages = []chat.Message{
				{Role: "system", Content: "Welcome to chatR! Type /help to see available commands.", Timestamp: time.Now()},
			}
			m.sessions = append([]*chat.Session{newSess}, m.sessions...)
			m.activeSession = newSess
			m.selectedSessionIdx = 0
			m.saveActiveSession()
			m.textInput.Reset()
			m.lastInputValue = ""
			m.activePlaceholders = make(map[string]bool)
			m.recalculateLayout()
			return m, nil

		case "ctrl+s": // Safety Mode Toggle
			m.safetyMode = m.safetyMode.Next()
			m.saveCurrentSettings()
			return m, nil

		case "ctrl+h": // History Sidebar Toggle
			m.isSelectingSession = !m.isSelectingSession
			if m.isSelectingSession {
				for idx, s := range m.sessions {
					if s.ID == m.activeSession.ID {
						m.selectedSessionIdx = idx
						break
					}
				}
			}
			m.recalculateLayout()
			return m, nil

		case "ctrl+k": // Select Message Mode Toggle
			if len(m.activeSession.Messages) > 0 {
				m.isSelectingMessage = !m.isSelectingMessage
				if m.isSelectingMessage {
					selectable := m.getSelectableMessageIndices()
					if len(selectable) > 0 {
						m.selectedMessageIdx = selectable[len(selectable)-1]
					} else {
						m.isSelectingMessage = false
					}
				}
				m.recalculateLayout()
			}
			return m, nil

		case "ctrl+t": // Toggle Interactive Terminal mode (works while running or to review output)
			if m.toolCallRunning || m.toolOutputBuffer != "" {
				m.isTerminalInteractive = !m.isTerminalInteractive
				m.recalculateLayout()
			}
			return m, nil

		case "ctrl+o": // Toggle expand/collapse tool calls
			m.expandToolCalls = !m.expandToolCalls
			m.recalculateLayout()
			return m, nil

		case "up":
			// 1. Cycle suggestions up if dropdown is active
			if len(m.dropdownMatches) > 0 {
				m.dropdownIdx = (m.dropdownIdx - 1 + len(m.dropdownMatches)) % len(m.dropdownMatches)
				return m, nil
			}
			// 2. Fetch history up if input is normal
			if len(m.inputHistory) > 0 {
				if m.historyIdx < len(m.inputHistory)-1 {
					m.historyIdx++
					m.textInput.SetValue(m.inputHistory[len(m.inputHistory)-1-m.historyIdx])
					m.textInput.SetCursor(len(m.textInput.Value()))
				}
				return m, nil
			}

		case "down":
			// 1. Cycle suggestions down if dropdown is active
			if len(m.dropdownMatches) > 0 {
				m.dropdownIdx = (m.dropdownIdx + 1) % len(m.dropdownMatches)
				return m, nil
			}
			// 2. Fetch history down if input is normal
			if m.historyIdx > 0 {
				m.historyIdx--
				m.textInput.SetValue(m.inputHistory[len(m.inputHistory)-1-m.historyIdx])
				m.textInput.SetCursor(len(m.textInput.Value()))
				return m, nil
			} else if m.historyIdx == 0 {
				m.historyIdx = -1
				m.textInput.SetValue("")
				return m, nil
			}

		case "alt+enter":
			m.textInput.InsertString("\n")
			m.recalculateLayout()
			return m, nil

		case "enter": // Submit message or slash command
			inputVal := m.textInput.Value()
			if strings.TrimSpace(inputVal) == "" || m.isThinking {
				return m, nil
			}

			// Resolve active placeholders inside inputVal
			for ph := range m.activePlaceholders {
				if strings.Contains(inputVal, ph) {
					inputVal = strings.ReplaceAll(inputVal, ph, m.pastedTexts[ph])
				}
			}

			m.textInput.SetValue("")
			m.lastInputValue = ""
			m.activePlaceholders = make(map[string]bool)
			m.dropdownMatches = nil
			m.dropdownIdx = 0
			trimmed := strings.TrimSpace(inputVal)

			// Store history for non-slash command prompts
			if trimmed != "" && !strings.HasPrefix(trimmed, "/") {
				m.inputHistory = append(m.inputHistory, inputVal)
			}
			m.historyIdx = -1

			// Fast track exit slash commands
			if trimmed == "/exit" || trimmed == "/quit" {
				return m, tea.Quit
			}

			// Check for other slash commands
			if strings.HasPrefix(trimmed, "/") {
				cmd := m.handleSlashCommand(trimmed)
				m.recalculateLayout()
				return m, cmd
			}

			// Add user message to active session
			m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
				Role:      "user",
				Content:   inputVal,
				Timestamp: time.Now(),
			})

			// Set active session title to first user prompt if it's default
			if m.activeSession.Title == "New Chat" {
				title := inputVal
				if len(title) > 20 {
					title = title[:17] + "..."
				}
				m.activeSession.Title = title
			}

			m.isThinking = true
			m.saveActiveSession()
			m.recalculateLayout()

			cmds = append(cmds, m.triggerProviderResponse())
		}

	case tea.WindowSizeMsg:
		m.terminalWidth = msg.Width
		m.terminalHeight = msg.Height
		m.recalculateLayout()

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

	case providerStreamStartedMsg:
		if msg.sessionID == m.activeSession.ID {
			// Append a new, empty assistant message that will be populated as chunks stream in.
			m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
				Role:      "assistant",
				Content:   "",
				Timestamp: time.Now(),
			})
			m.recalculateLayout()
			cmds = append(cmds, waitForProviderChunk(msg.sessionID, msg.ch))
		}

	case providerChunkMsg:
		if msg.sessionID == m.activeSession.ID {
			lastIdx := len(m.activeSession.Messages) - 1
			if lastIdx >= 0 && m.activeSession.Messages[lastIdx].Role == "assistant" {
				if msg.chunk.Error != nil {
					m.isThinking = false
					m.activeSession.Messages[lastIdx].Content += fmt.Sprintf("\n[Error: %v]", msg.chunk.Error)
					m.saveActiveSession()
					m.recalculateLayout()
					return m, nil
				}

				if msg.chunk.ContentDelta != "" {
					m.activeSession.Messages[lastIdx].Content += msg.chunk.ContentDelta
					if parsed := chat.ParseToolCall(m.activeSession.Messages[lastIdx].Content); parsed != nil {
						m.activeSession.Messages[lastIdx].ToolCall = parsed
					}
				}

				if msg.chunk.FullText != "" {
					m.activeSession.Messages[lastIdx].Content = msg.chunk.FullText
					m.activeSession.Messages[lastIdx].ToolCall = chat.ParseToolCall(m.activeSession.Messages[lastIdx].Content)
				}

				if msg.chunk.ToolCall != nil {
					m.activeSession.Messages[lastIdx].ToolCall = msg.chunk.ToolCall
				}

				if msg.chunk.Done {
					m.isThinking = false
					if msg.chunk.FullText != "" {
						m.activeSession.Messages[lastIdx].Content = msg.chunk.FullText
					}
					m.saveActiveSession()

					if m.isVerifyingSystemPrompt {
						m.isVerifyingSystemPrompt = false
						reply := strings.TrimSpace(m.activeSession.Messages[lastIdx].Content)
						if strings.EqualFold(reply, "OK") {
							m.activeSession.Messages[lastIdx].Content = "[System] Provider successfully understood the tools system prompt."
						} else {
							m.activeSession.Messages[lastIdx].Content = m.styles.ErrorText.Render(fmt.Sprintf("Error: Provider did not understand the system prompt correctly (expected \"OK\", got: %q)", reply))
						}
						m.saveActiveSession()
						m.recalculateLayout()
						return m, nil
					}

					// Re-parse the tool call unconditionally to ensure it matches the final verified content
					m.activeSession.Messages[lastIdx].ToolCall = chat.ParseToolCall(m.activeSession.Messages[lastIdx].Content)

					// Check if we need safety approval for tool call
					tc := m.activeSession.Messages[lastIdx].ToolCall
					if tc != nil {
						if m.safetyMode == chat.SafetySafe || m.safetyMode == chat.SafetyBalanced {
							m.isWaitingApproval = true
							m.pendingToolCall = tc
						} else {
							m.isThinking = true
							cmds = append(cmds, m.triggerToolExecution(tc))
						}
					}
					m.recalculateLayout()
				} else {
					// Continue reading the stream
					cmds = append(cmds, waitForProviderChunk(msg.sessionID, msg.ch))
					m.recalculateLayout()
				}
			}
		}

	case providerErrorMsg:
		if msg.sessionID == m.activeSession.ID {
			m.isThinking = false
			m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
				Role:      "system",
				Content:   fmt.Sprintf("[Error] Failed to get response from provider: %v", msg.err),
				Timestamp: time.Now(),
			})
			m.saveActiveSession()
			m.recalculateLayout()
		}

	case toolStartedMsg:
		m.isThinking = false
		m.activeToolCmd = msg.cmd
		m.activeToolStdin = msg.stdin
		m.activeToolCh = msg.ch
		m.toolOutputBuffer = ""
		m.toolCallRunning = true
		m.isTerminalInteractive = false // Stay in viewport so user sees the tool call box with live output
		cmds = append(cmds, waitForToolOutput(m.activeToolCh))
		m.recalculateLayout()

	case toolOutputMsg:
		m.toolOutputBuffer += msg.chunk
		// Cap the buffer to prevent unbounded memory growth (e.g., cat /dev/urandom)
		if len(m.toolOutputBuffer) > maxToolOutputBuffer {
			// Keep only the tail, prepend a truncation indicator
			m.toolOutputBuffer = "[... output truncated ...]\n" + m.toolOutputBuffer[len(m.toolOutputBuffer)-maxToolOutputBuffer:]
		}
		cmds = append(cmds, waitForToolOutput(m.activeToolCh))
		m.recalculateLayout()

	case toolFinishedMsg:
		m.toolCallRunning = false
		m.isTerminalInteractive = false
		m.activeToolCmd = nil
		m.activeToolStdin = nil
		m.activeToolCh = nil

		// Format output for chat history
		output := m.toolOutputBuffer
		if output == "" {
			if msg.err != nil {
				output = fmt.Sprintf("Command exited with error: %v", msg.err)
			} else {
				output = "Command completed with no output."
			}
		} else if msg.err != nil {
			output += fmt.Sprintf("\n[Command exited with error: %v]", msg.err)
		}

		m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
			Role:      "tool",
			Content:   output,
			Timestamp: time.Now(),
		})
		m.saveActiveSession()

		// Ask the provider to respond to the tool execution output
		m.isThinking = true
		cmds = append(cmds, m.triggerProviderResponse())

		m.recalculateLayout()
	}

	// Update components
	if !m.isSelectingSession && !m.isWaitingApproval && !m.isSelectingMessage {
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		cmds = append(cmds, cmd)

		// Check for pasted or typed text > 256 chars
		newVal := m.textInput.Value()
		if len(newVal) > len(m.lastInputValue) {
			inserted, startIdx := findInsertion(m.lastInputValue, newVal)
			if len(inserted) > 256 {
				id := m.nextPasteID
				m.nextPasteID++
				placeholder := fmt.Sprintf("[Pasted text #%d]", id)
				m.pastedTexts[placeholder] = inserted
				m.activePlaceholders[placeholder] = true
				
				// Reconstruct newVal using the placeholder
				newVal = newVal[:startIdx] + placeholder + newVal[startIdx+len(inserted):]
				m.textInput.SetValue(newVal)
				m.textInput.SetCursor(startIdx + len(placeholder))
			}
		}
		m.lastInputValue = newVal
		val := newVal

		// Color slash commands differently
		if strings.HasPrefix(val, "/") {
			m.textInput.FocusedStyle.Text = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorLavender)).Bold(true)
		} else {
			m.textInput.FocusedStyle.Text = lipgloss.NewStyle().Foreground(lipgloss.Color(ColorBaseText))
		}

		// Update matches list
		oldMatchesLen := len(m.dropdownMatches)
		m.dropdownMatches = getAutocompleteMatches(val)
		if len(m.dropdownMatches) != oldMatchesLen {
			m.dropdownIdx = 0
			m.recalculateLayout()
		}
	}

	var vpCmd tea.Cmd
	m.viewport, vpCmd = m.viewport.Update(msg)
	cmds = append(cmds, vpCmd)

	return m, tea.Batch(cmds...)
}

