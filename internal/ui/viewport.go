package ui

import (
	"fmt"
	"regexp"
	"strings"

	"chatR/internal/chat"

	"github.com/charmbracelet/lipgloss"
)

// RenderMessages converts the history of messages into a single formatted string,
// wrapping it according to the terminal width.
func RenderMessages(messages []chat.Message, width int, styles Styles, selectedIdx int, expandToolCalls bool, toolCallRunning bool, toolOutputBuffer string) string {
	if len(messages) == 0 {
		return styles.SystemMessage.Render("No messages yet. Ask ChatGPT something to get started!")
	}

	var builder strings.Builder
	contentWidth := width - 6 // Leave space for selected border padding
	if contentWidth < 20 {
		contentWidth = 20
	}

	for idx, msg := range messages {
		var msgBlock string

		switch msg.Role {
		case "user":
			prefix := styles.UserPrefix.Render("User: ")
			wrapper := styles.UserContent.Width(contentWidth)
			
			content := CleanUserMessageContent(msg.Content)
			wrappedContent := wrapper.Render(content)
			msgBlock = fmt.Sprintf("%s\n%s", prefix, wrappedContent)

		case "assistant":
			var parts []string
			content := CleanMessageContent(msg.Content)

			if content != "" {
				prefix := styles.AgentPrefix.Render("ChatGPT: ")
				wrapper := styles.AgentContent.Width(contentWidth)
				wrappedContent := wrapper.Render(content)
				parts = append(parts, fmt.Sprintf("%s\n%s", prefix, wrappedContent))
			}

			if msg.ToolCall != nil {
				// A running tool call is ALWAYS expanded. Check if this is the last tool call in history.
				isThisRunning := false
				if toolCallRunning {
					lastToolCallIdx := -1
					for i := len(messages) - 1; i >= 0; i-- {
						if messages[i].Role == "assistant" && messages[i].ToolCall != nil {
							lastToolCallIdx = i
							break
						}
					}
					isThisRunning = (idx == lastToolCallIdx)
				}

				if (msg.ToolCall.Name == "run-command" || msg.ToolCall.Name == "write-file" || msg.ToolCall.Name == "delete-file") && !expandToolCalls && !isThisRunning {
					// Shrunk view: bold red tool name, lavender bold path/command, gray expand hint
					toolNameStyled := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorRed)).Render(msg.ToolCall.Name)
					
					var detailStr string
					if msg.ToolCall.Name == "run-command" {
						detailStr = msg.ToolCall.Body
					} else {
						detailStr = msg.ToolCall.Args["path"]
					}
					
					detailStyled := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorLavender)).Render(detailStr)
					expandHint := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorGray)).Render(" [Ctrl+O to expand]")
					parts = append(parts, fmt.Sprintf("%s  %s%s", toolNameStyled, detailStyled, expandHint))
				} else {
					// Full view
					title := styles.ToolBoxTitle.Render(fmt.Sprintf(" Tool Call: %s ", msg.ToolCall.Name))
					var argsStr []string
					for k, v := range msg.ToolCall.Args {
						argsStr = append(argsStr, fmt.Sprintf("%s=%q", k, v))
					}
					
					var body strings.Builder
					if len(argsStr) > 0 {
						body.WriteString(fmt.Sprintf("Arguments: %s\n", strings.Join(argsStr, ", ")))
					}
					if msg.ToolCall.Body != "" {
						if len(argsStr) > 0 {
							body.WriteString("\n")
						}
						body.WriteString(msg.ToolCall.Body)
					}

					if isThisRunning {
						outText := toolOutputBuffer
						if outText == "" {
							outText = "Starting process..."
						}
						body.WriteString("\n\n")
						body.WriteString(styles.HeaderStatus.Render(" Active Tool Output (Ctrl+T to interact) ") + "\n")
						body.WriteString(outText)
					} else {
						// Look for the output of this tool call in subsequent messages
						var toolOutput string
						var foundToolOutput bool
						for i := idx + 1; i < len(messages); i++ {
							if messages[i].Role == "tool" {
								toolOutput = messages[i].Content
								foundToolOutput = true
								break
							}
							if messages[i].Role == "assistant" && messages[i].ToolCall != nil {
								break
							}
						}
						if foundToolOutput {
							body.WriteString("\n\n")
							body.WriteString(styles.HeaderStatus.Render(" Tool Output ") + "\n")
							body.WriteString(toolOutput)
						}
					}

					boxStyle := styles.ToolCallBox.Width(contentWidth - 2)
					renderedBox := boxStyle.Render(fmt.Sprintf("%s\n\n%s", title, body.String()))
					parts = append(parts, renderedBox)
				}
			}
			msgBlock = strings.Join(parts, "\n\n")

		case "tool":
			// Tool results are now rendered inline inside the Tool Call box of the assistant message.
			msgBlock = ""

		case "system":
			wrapper := lipgloss.NewStyle().Width(contentWidth).Italic(true).Foreground(lipgloss.Color(ColorGray))
			msgBlock = wrapper.Render(msg.Content)
		}

		if msgBlock == "" {
			continue
		}

		if idx == selectedIdx {
			msgBlock = styles.SelectedBrowserHighlight.Render(msgBlock)
		}

		builder.WriteString(msgBlock + "\n\n")
	}

	return builder.String()
}

// CleanMessageContent strips XML tags and safe blocks from assistant content for clean clipboard copying or rendering.
func CleanMessageContent(content string) string {
	// Strip safe tags
	reSafeTags := regexp.MustCompile(`(?i)</?safe>`)
	content = reSafeTags.ReplaceAllString(content, "")

	// Strip fully-closed tool call blocks
	reToolCall := regexp.MustCompile(`(?is)<tool_call>.*?</tool_call>`)
	content = reToolCall.ReplaceAllString(content, "")

	// Strip fully-closed help blocks
	reHelp := regexp.MustCompile(`(?is)<help>.*?</help>`)
	content = reHelp.ReplaceAllString(content, "")

	// Strip fully-closed write-file blocks
	reWriteFile := regexp.MustCompile(`(?is)<write-file\s+[^>]*?>.*?</write-file>`)
	content = reWriteFile.ReplaceAllString(content, "")

	// Strip fully-closed delete-file blocks
	reDeleteFile := regexp.MustCompile(`(?is)<delete-file\s+[^>]*?>(.*?)</delete-file>`)
	content = reDeleteFile.ReplaceAllString(content, "")
	reDeleteFileSelf := regexp.MustCompile(`(?is)<delete-file\s+[^>]*?/>`)
	content = reDeleteFileSelf.ReplaceAllString(content, "")

	// For partial/streaming blocks, strip from tag start to end
	lowerContent := strings.ToLower(content)
	if idx := strings.Index(lowerContent, "<tool_call>"); idx >= 0 {
		content = content[:idx]
	}
	if idx := strings.Index(lowerContent, "<help>"); idx >= 0 {
		content = content[:idx]
	}
	if idx := strings.Index(lowerContent, "<write-file"); idx >= 0 {
		content = content[:idx]
	}
	if idx := strings.Index(lowerContent, "<delete-file"); idx >= 0 {
		content = content[:idx]
	}
	return strings.TrimSpace(content)
}

// CleanUserMessageContent strips only safe tags from user content for clean clipboard copying or rendering.
func CleanUserMessageContent(content string) string {
	reSafeTags := regexp.MustCompile(`(?i)</?safe>`)
	return reSafeTags.ReplaceAllString(content, "")
}
