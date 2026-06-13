package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"chatR/internal/chat"
	"chatR/internal/chat/providers/chatgpt"
	"chatR/internal/chat/providers/mock"

	tea "github.com/charmbracelet/bubbletea"
)

// Autocomplete dictionaries
var slashCommands = []string{"/auto", "/clean-errors", "/clear", "/debug", "/exit", "/help", "/history", "/new", "/provider", "/quit", "/safety", "/system-prompt", "/title"}
var safetyOptions = []string{"safe", "balanced", "auto"}
var providerOptions = []string{"chatgpt", "mock"}

// getAutocompleteMatches filters suggestions for slash commands and options.
func getAutocompleteMatches(val string) []string {
	if !strings.HasPrefix(val, "/") {
		return nil
	}

	parts := strings.Fields(val)
	if len(parts) == 0 {
		return nil
	}

	var matches []string

	// 1. Match commands
	if !strings.Contains(val, " ") {
		for _, cmd := range slashCommands {
			if strings.HasPrefix(cmd, val) && cmd != val {
				matches = append(matches, cmd)
			}
		}
		return matches
	}

	// 2. Match options
	cmd := parts[0]
	if cmd == "/safety" {
		optVal := ""
		if len(parts) > 1 {
			optVal = parts[1]
		}
		if strings.HasSuffix(val, " ") && len(parts) == 1 {
			optVal = ""
		}
		for _, opt := range safetyOptions {
			full := "/safety " + opt
			if strings.HasPrefix(opt, optVal) && full != val {
				matches = append(matches, full)
			}
		}
	} else if cmd == "/provider" {
		optVal := ""
		if len(parts) > 1 {
			optVal = parts[1]
		}
		if strings.HasSuffix(val, " ") && len(parts) == 1 {
			optVal = ""
		}
		for _, opt := range providerOptions {
			full := "/provider " + opt
			if strings.HasPrefix(opt, optVal) && full != val {
				matches = append(matches, full)
			}
		}
	} else if cmd == "/debug" {
		suffixSpace := strings.HasSuffix(val, " ")
		numParts := len(parts)

		if numParts == 1 && suffixSpace {
			matches = append(matches, "/debug tool-call")
		} else if numParts == 2 && !suffixSpace {
			word := parts[1]
			if strings.HasPrefix("tool-call", word) {
				full := "/debug tool-call"
				if full != val {
					matches = append(matches, full)
				}
			}
		} else if numParts == 2 && suffixSpace {
			if parts[1] == "tool-call" {
				matches = append(matches, "/debug tool-call run-command")
			}
		} else if numParts == 3 && !suffixSpace {
			if parts[1] == "tool-call" {
				word := parts[2]
				if strings.HasPrefix("run-command", word) {
					full := "/debug tool-call run-command"
					if full != val {
						matches = append(matches, full)
					}
				}
			}
		}
	}

	return matches
}

// handleSlashCommand intercepts and processes local control commands with validation and red errors.
func (m *Model) handleSlashCommand(input string) tea.Cmd {
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return nil
	}
	cmd := parts[0]
	var args []string
	if len(parts) > 1 {
		args = parts[1:]
	}

	addSystemLog := func(content string) {
		m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
			Role:      "system",
			Content:   content,
			Timestamp: time.Now(),
		})
		m.saveActiveSession()
	}

	addErrorLog := func(content string) {
		m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
			Role:      "system",
			Content:   m.styles.ErrorText.Render(content),
			Timestamp: time.Now(),
		})
		m.saveActiveSession()
	}

	// Validate known commands
	known := false
	for _, c := range slashCommands {
		if c == cmd {
			known = true
			break
		}
	}

	if !known {
		addErrorLog(fmt.Sprintf("Error: Unknown slash command %q. Type /help to see all commands.", cmd))
		return nil
	}

	switch strings.ToLower(cmd) {
	case "/auto":
		m.safetyMode = chat.SafetyAuto
		m.saveCurrentSettings()
		addSystemLog("Safety mode updated to Auto. All commands will be automatically executed without prompting for approval.")

	case "/clean-errors":
		var cleaned []chat.Message
		for _, msg := range m.activeSession.Messages {
			isError := false
			if msg.Role == "system" || msg.Role == "tool" {
				contentLower := strings.ToLower(msg.Content)
				if strings.Contains(contentLower, "error") {
					isError = true
				}
			}
			if isError {
				continue
			}
			cleaned = append(cleaned, msg)
		}
		m.activeSession.Messages = cleaned
		m.saveActiveSession()

	case "/clear":
		m.activeSession.Messages = []chat.Message{}
		m.saveActiveSession()
		addSystemLog("Current session cleared.")

	case "/debug":
		// Expecting: /debug tool-call run-command <command> <timeout>
		sub := "tool-call run-command"
		fullPrefix := "/debug " + sub + " "
		if !strings.HasPrefix(strings.ToLower(input), fullPrefix) {
			addErrorLog("Error: Invalid debug command usage. Usage: /debug tool-call run-command <command> <timeout in seconds>")
			return nil
		}

		// Extract remainder
		rem := strings.TrimSpace(input[len(fullPrefix):])
		words := strings.Fields(rem)
		if len(words) < 2 {
			addErrorLog("Error: Missing command or timeout. Usage: /debug tool-call run-command <command> <timeout in seconds>")
			return nil
		}

		timeoutStr := words[len(words)-1]
		timeoutSec, err := strconv.Atoi(timeoutStr)
		if err != nil || timeoutSec <= 0 {
			addErrorLog(fmt.Sprintf("Error: Invalid timeout %q. Must be a positive integer.", timeoutStr))
			return nil
		}

		// Command is everything before the last word
		cmdStr := strings.TrimSpace(rem[:strings.LastIndex(rem, timeoutStr)])

		// Build the XML block
		xml := fmt.Sprintf(`<tool_call>
  <name>run-command</name>
  <args>
    <timeout>%d</timeout>
  </args>
  <body>%s</body>
</tool_call>`, timeoutSec, cmdStr)

		// Parse the XML to create a ToolCall struct
		tc := chat.ParseToolCall(xml)
		if tc == nil {
			addErrorLog("Error: Failed to parse tool call from generated XML.")
			return nil
		}

		// Append simulated ChatGPT assistant message containing the tool call XML
		msg := chat.Message{
			Role:      "assistant",
			Content:   xml,
			Timestamp: time.Now(),
			ToolCall:  tc,
		}
		m.activeSession.Messages = append(m.activeSession.Messages, msg)
		m.saveActiveSession()

		// Trigger execution or wait for safety approval
		if m.safetyMode == chat.SafetySafe || m.safetyMode == chat.SafetyBalanced {
			m.isWaitingApproval = true
			m.pendingToolCall = tc
			return nil
		} else {
			m.isThinking = true
			return m.triggerToolExecution(tc)
		}

	case "/help":
		addSystemLog(`Available Slash Commands:
  /auto                           - Switch safety mode to Auto (auto-approve all commands)
  /clean-errors                   - Clear all error messages from the chat
  /clear                          - Clear the current chat history
  /debug tool-call run-command <command> <timeout> - Mock a tool call with timeout
  /exit, /quit                    - Exit chatR
  /help                           - Show this command list
  /history                        - Show the history session switcher
  /new                            - Start a new isolated chat session
  /provider [chatgpt|mock]        - Set or display active provider
  /safety [safe|balanced|auto]    - Set or display the safety mode
  /system-prompt                  - Send tools instruction system prompt to provider
  /title <new title>              - Change the title of the current chat`)

	case "/history":
		m.isSelectingSession = true
		for idx, s := range m.sessions {
			if s.ID == m.activeSession.ID {
				m.selectedSessionIdx = idx
				break
			}
		}

	case "/new":
		newSess := chat.NewSession("New Chat")
		newSess.Messages = []chat.Message{
			{Role: "system", Content: "Welcome to chatR! Type /help to see available commands.", Timestamp: time.Now()},
		}
		m.sessions = append([]*chat.Session{newSess}, m.sessions...)
		m.activeSession = newSess
		m.selectedSessionIdx = 0
		m.textInput.Reset()
		m.lastInputValue = ""
		m.activePlaceholders = make(map[string]bool)
		m.saveActiveSession()
		addSystemLog("Started new chat session: " + newSess.ID)

	case "/provider":
		if len(args) == 0 {
			addSystemLog(fmt.Sprintf("Current provider: %s. Options: chatgpt, mock.", m.provider.Name()))
			return nil
		}
		provInput := strings.ToLower(args[0])
		switch provInput {
		case "chatgpt":
			if m.provider.Name() == "ChatGPT" {
				addSystemLog("Provider is already set to ChatGPT.")
			} else {
				m.provider = chatgpt.NewProvider()
				m.saveCurrentSettings()
				addSystemLog("Provider switched to ChatGPT. Make sure the browser extension is connected.")
			}
		case "mock":
			if m.provider.Name() == "Mock" {
				addSystemLog("Provider is already set to Mock.")
			} else {
				m.provider = mock.NewProvider()
				m.saveCurrentSettings()
				addSystemLog("Provider switched to Mock. Responses will be simulated locally.")
			}
		default:
			addErrorLog(fmt.Sprintf("Error: Unsupported provider %q for command /provider. Valid options: chatgpt, mock.", args[0]))
			return nil
		}

	case "/safety":
		if len(args) == 0 {
			addSystemLog(fmt.Sprintf("Current safety mode: %s. Options: safe, balanced, auto.", string(m.safetyMode)))
			return nil
		}
		modeInput := strings.ToLower(args[0])
		var newMode chat.SafetyMode
		switch modeInput {
		case "safe":
			newMode = chat.SafetySafe
		case "balanced":
			newMode = chat.SafetyBalanced
		case "auto":
			newMode = chat.SafetyAuto
		default:
			addErrorLog(fmt.Sprintf("Error: Invalid option %q for command /safety. Valid options: safe, balanced, auto.", args[0]))
			return nil
		}
		m.safetyMode = newMode
		m.saveCurrentSettings()
		addSystemLog(fmt.Sprintf("Safety mode updated to %s and saved to disk.", string(newMode)))

	case "/system-prompt":
		m.isVerifyingSystemPrompt = true
		m.isThinking = true
		m.activeSession.Messages = append(m.activeSession.Messages, chat.Message{
			Role:      "system",
			Content:   SystemPromptInstructions,
			Timestamp: time.Now(),
		})
		m.saveActiveSession()
		return m.triggerProviderResponse()

	case "/title":
		if len(args) == 0 {
			addErrorLog("Error: Missing title argument for command /title. Usage: /title <new title>")
			return nil
		}
		newTitle := strings.Join(args, " ")
		m.activeSession.Title = newTitle
		m.saveActiveSession()
		addSystemLog(fmt.Sprintf("Session title updated to %q.", newTitle))
	}
	return nil
}
