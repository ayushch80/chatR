package chat

import (
	"regexp"
	"strings"
)

// ParseToolCall parses a tool call from an XML-like block inside the message content.
// Matching is intentionally lenient:
//   - The outer <tool_call> tag and all inner tags are matched case-insensitively.
//   - Any whitespace / indentation between tags is ignored.
//   - Only <name> is required; <body> and <args> sub-tags are optional.
func ParseToolCall(content string) *ToolCall {
	// Strip safe blocks before parsing any tool call (including help)
	// 1. Strip fully-closed safe blocks
	reSafe := regexp.MustCompile(`(?is)<safe>.*?</safe>`)
	content = reSafe.ReplaceAllString(content, "")

	// 2. Strip unclosed safe blocks to the end of content
	lowerContent := strings.ToLower(content)
	if idx := strings.Index(lowerContent, "<safe>"); idx >= 0 {
		content = content[:idx]
	}

	lowerContent = strings.ToLower(content)
	hasToolCall := strings.Contains(lowerContent, "<tool_call>")
	hasHelp := strings.Contains(lowerContent, "<help>")
	hasWriteFile := strings.Contains(lowerContent, "<write-file")
	hasDeleteFile := strings.Contains(lowerContent, "<delete-file")
	if !hasToolCall && !hasHelp && !hasWriteFile && !hasDeleteFile {
		return nil
	}

	if hasWriteFile {
		wfRegex := regexp.MustCompile(`(?is)<write-file\s+([^>]*?)>([\s\S]*)</write-file>`)
		if matches := wfRegex.FindStringSubmatch(content); len(matches) > 1 {
			return &ToolCall{
				Name: "write-file",
				Args: parseAttributes(matches[1]),
				Body: strings.TrimSpace(matches[2]),
			}
		}
		// Fallback for unclosed/streaming write-file:
		if idx := strings.Index(lowerContent, "<write-file"); idx >= 0 {
			tagEnd := strings.Index(content[idx:], ">")
			if tagEnd >= 0 {
				attrStr := content[idx+11 : idx+tagEnd]
				bodyStr := content[idx+tagEnd+1:]
				return &ToolCall{
					Name: "write-file",
					Args: parseAttributes(attrStr),
					Body: strings.TrimSpace(bodyStr),
				}
			}
		}
	}

	if hasDeleteFile {
		// Try closed or self-closing delete-file block
		dfRegex := regexp.MustCompile(`(?is)<delete-file\s+([^>]*?)(?:/>|>([\s\S]*?)</delete-file>)`)
		if matches := dfRegex.FindStringSubmatch(content); len(matches) > 1 {
			return &ToolCall{
				Name: "delete-file",
				Args: parseAttributes(matches[1]),
				Body: "",
			}
		}
		// Fallback for unclosed/streaming delete-file attributes:
		if idx := strings.Index(lowerContent, "<delete-file"); idx >= 0 {
			tagEnd := strings.Index(content[idx:], ">")
			if tagEnd >= 0 {
				attrStr := content[idx+12 : idx+tagEnd]
				return &ToolCall{
					Name: "delete-file",
					Args: parseAttributes(attrStr),
					Body: "",
				}
			}
		}
	}

	if hasHelp {
		// Try to parse <help> block
		helpRegex := regexp.MustCompile(`(?is)<help>([\s\S]*?)</help>`)
		if matches := helpRegex.FindStringSubmatch(content); len(matches) > 1 {
			inner := matches[1]
			tc := &ToolCall{
				Name: "help",
				Args: make(map[string]string),
			}
			toolRegex := regexp.MustCompile(`(?i)<tool>(.*?)</tool>`)
			if toolMatches := toolRegex.FindStringSubmatch(inner); len(toolMatches) > 1 {
				tc.Args["tool"] = strings.TrimSpace(toolMatches[1])
			}
			return tc
		}
		// If it's a partial help block (unclosed </help>), parse it anyway
		if strings.Contains(lowerContent, "<help>") {
			tc := &ToolCall{
				Name: "help",
				Args: make(map[string]string),
			}
			toolRegex := regexp.MustCompile(`(?i)<tool>(.*?)</tool>`)
			if toolMatches := toolRegex.FindStringSubmatch(content); len(toolMatches) > 1 {
				tc.Args["tool"] = strings.TrimSpace(toolMatches[1])
			} else {
				// check for unclosed <tool>
				if idx := strings.Index(strings.ToLower(content), "<tool>"); idx >= 0 {
					partialTool := content[idx+6:]
					if brIdx := strings.Index(partialTool, "<"); brIdx >= 0 {
						partialTool = partialTool[:brIdx]
					}
					tc.Args["tool"] = strings.TrimSpace(partialTool)
				}
			}
			return tc
		}
	}

	// Isolate the tool call block
	tcBlock := content
	if idx := strings.Index(strings.ToLower(content), "<tool_call>"); idx >= 0 {
		tcBlock = content[idx:]
		if closeIdx := strings.Index(strings.ToLower(tcBlock), "</tool_call>"); closeIdx >= 0 {
			tcBlock = tcBlock[:closeIdx+12]
		}
	}

	tc := &ToolCall{
		Args: make(map[string]string),
	}

	// Extract <name> — case-insensitive, trims surrounding whitespace.
	nameRegex := regexp.MustCompile(`(?i)<name>(.*?)</name>`)
	if matches := nameRegex.FindStringSubmatch(tcBlock); len(matches) > 1 {
		tc.Name = strings.TrimSpace(matches[1])
	}

	// Extract <body> — case-insensitive, multiline-safe (s flag) using greedy matching to allow nested tags.
	bodyRegex := regexp.MustCompile(`(?is)<body>([\s\S]*)</body>`)
	if matches := bodyRegex.FindStringSubmatch(tcBlock); len(matches) > 1 {
		tc.Body = strings.TrimSpace(matches[1])
	} else {
		// Fallback for unclosed/streaming body: extract everything from <body> to end of tcBlock
		if bodyStartIdx := strings.Index(strings.ToLower(tcBlock), "<body>"); bodyStartIdx >= 0 {
			tc.Body = strings.TrimSpace(tcBlock[bodyStartIdx+6:])
			if closeIdx := strings.Index(strings.ToLower(tc.Body), "</tool_call>"); closeIdx >= 0 {
				tc.Body = strings.TrimSpace(tc.Body[:closeIdx])
			}
		}
	}

	// Extract <args> block then individual key/value tags within it.
	argsRegex := regexp.MustCompile(`(?is)<args>([\s\S]*?)</args>`)
	if matches := argsRegex.FindStringSubmatch(tcBlock); len(matches) > 1 {
		argsBlock := matches[1]
		// Match any <key>value</key> pair; closing tag is intentionally lenient.
		tagRegex := regexp.MustCompile(`(?i)<([^>/\s]+)>(.*?)</[^>]+>`)
		for _, tagMatch := range tagRegex.FindAllStringSubmatch(argsBlock, -1) {
			if len(tagMatch) > 2 {
				tc.Args[strings.TrimSpace(tagMatch[1])] = strings.TrimSpace(tagMatch[2])
			}
		}
	}

	if tc.Name == "" {
		return nil
	}
	return tc
}

// parseAttributes extracts XML-like attribute key-value pairs (quoted or unquoted).
func parseAttributes(attrStr string) map[string]string {
	args := make(map[string]string)
	re := regexp.MustCompile(`(\w+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	for _, match := range re.FindAllStringSubmatch(attrStr, -1) {
		if len(match) > 1 {
			key := match[1]
			val := ""
			if match[2] != "" {
				val = match[2]
			} else if match[3] != "" {
				val = match[3]
			} else if match[4] != "" {
				val = match[4]
			}
			args[key] = val
		}
	}
	return args
}
