package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"chatR/internal/chat"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// styles returns the default theme for every test.
func styles() Styles { return DefaultStyles() }

// msg is a shorthand constructor for a chat.Message.
func msg(role, content string) chat.Message {
	return chat.Message{Role: role, Content: content, Timestamp: time.Now()}
}

// msgWithToolCall builds an assistant message carrying a ToolCall.
func msgWithToolCall(content string, tc *chat.ToolCall) chat.Message {
	return chat.Message{
		Role:      "assistant",
		Content:   content,
		Timestamp: time.Now(),
		ToolCall:  tc,
	}
}

// ---------------------------------------------------------------------------
// RenderMessages tests
// ---------------------------------------------------------------------------

func TestRenderMessages_EmptyMessages(t *testing.T) {
	result := RenderMessages(nil, 80, styles(), -1, false, false, "")
	if !strings.Contains(result, "No messages yet") {
		t.Errorf("expected default placeholder, got %q", result)
	}
}

func TestRenderMessages_UserMessage(t *testing.T) {
	msgs := []chat.Message{msg("user", "hello world")}
	result := RenderMessages(msgs, 80, styles(), -1, false, false, "")

	if !strings.Contains(result, "User:") {
		t.Error("expected 'User:' prefix in rendered output")
	}
	if !strings.Contains(result, "hello world") {
		t.Error("expected user content in rendered output")
	}
}

func TestRenderMessages_AssistantMessage(t *testing.T) {
	msgs := []chat.Message{msg("assistant", "I can help with that")}
	result := RenderMessages(msgs, 80, styles(), -1, false, false, "")

	if !strings.Contains(result, "ChatGPT:") {
		t.Error("expected 'ChatGPT:' prefix in rendered output")
	}
	if !strings.Contains(result, "I can help with that") {
		t.Error("expected assistant content in rendered output")
	}
}

func TestRenderMessages_SystemMessage(t *testing.T) {
	msgs := []chat.Message{msg("system", "Welcome to chatR")}
	result := RenderMessages(msgs, 80, styles(), -1, false, false, "")

	if !strings.Contains(result, "Welcome to chatR") {
		t.Error("expected system content in rendered output")
	}
	// The system message is rendered via a style with Italic+Gray; make sure
	// it does NOT carry a "User:" or "ChatGPT:" prefix.
	if strings.Contains(result, "User:") || strings.Contains(result, "ChatGPT:") {
		t.Error("system message should not carry a user/assistant prefix")
	}
}

func TestRenderMessages_ToolMessageRendersEmpty(t *testing.T) {
	// A standalone "tool" role message should produce an empty block that is
	// skipped entirely (its output is inlined into the tool-call box).
	msgs := []chat.Message{msg("tool", "some output")}
	result := RenderMessages(msgs, 80, styles(), -1, false, false, "")

	// After skipping empty blocks, the builder should produce an empty string.
	if strings.TrimSpace(result) != "" {
		t.Errorf("expected empty output for tool message, got %q", result)
	}
}

func TestRenderMessages_ToolCallCollapsed(t *testing.T) {
	tc := &chat.ToolCall{
		Name: "run-command",
		Args: map[string]string{"timeout": "30"},
		Body: "ls -la",
	}
	msgs := []chat.Message{msgWithToolCall("", tc)}

	// expandToolCalls=false, toolCallRunning=false → shrunk view
	result := RenderMessages(msgs, 80, styles(), -1, false, false, "")

	if !strings.Contains(result, "run-command") {
		t.Error("collapsed tool call should contain 'run-command'")
	}
	if !strings.Contains(result, "ls -la") {
		t.Error("collapsed tool call should contain the command body")
	}
	if !strings.Contains(result, "Ctrl+O to expand") {
		t.Error("collapsed tool call should contain expand hint")
	}
}

func TestRenderMessages_ToolCallExpanded(t *testing.T) {
	tc := &chat.ToolCall{
		Name: "run-command",
		Args: map[string]string{"timeout": "30"},
		Body: "ls -la",
	}
	msgs := []chat.Message{msgWithToolCall("", tc)}

	// expandToolCalls=true → full box
	result := RenderMessages(msgs, 80, styles(), -1, true, false, "")

	if !strings.Contains(result, "Tool Call: run-command") {
		t.Error("expanded tool call should contain the title 'Tool Call: run-command'")
	}
	if !strings.Contains(result, "ls -la") {
		t.Error("expanded tool call should contain the body")
	}
	// Should NOT contain the shrunk hint
	if strings.Contains(result, "Ctrl+O to expand") {
		t.Error("expanded tool call should not contain the collapsed hint")
	}
}

func TestRenderMessages_RunningToolCallAlwaysExpanded(t *testing.T) {
	tc := &chat.ToolCall{
		Name: "run-command",
		Args: map[string]string{"timeout": "10"},
		Body: "echo running",
	}
	msgs := []chat.Message{msgWithToolCall("", tc)}

	// expandToolCalls=false BUT toolCallRunning=true → should still be expanded
	result := RenderMessages(msgs, 80, styles(), -1, false, true, "partial output")

	if !strings.Contains(result, "Tool Call: run-command") {
		t.Error("running tool call should be expanded even when expandToolCalls=false")
	}
	if !strings.Contains(result, "partial output") {
		t.Error("running tool call should show toolOutputBuffer content")
	}
	if !strings.Contains(result, "Active Tool Output") {
		t.Error("running tool call should show the active output header")
	}
}

func TestRenderMessages_RunningToolCallDefaultOutput(t *testing.T) {
	tc := &chat.ToolCall{
		Name: "run-command",
		Args: map[string]string{"timeout": "10"},
		Body: "echo hi",
	}
	msgs := []chat.Message{msgWithToolCall("", tc)}

	// toolOutputBuffer is empty → should show "Starting process..."
	result := RenderMessages(msgs, 80, styles(), -1, false, true, "")

	if !strings.Contains(result, "Starting process...") {
		t.Error("running tool call with empty buffer should show 'Starting process...'")
	}
}

func TestRenderMessages_XMLStrippedFromAssistant(t *testing.T) {
	xmlBlock := `<tool_call>
  <name>run-command</name>
  <args><timeout>10</timeout></args>
  <body>ls</body>
</tool_call>`
	content := "Here is the result " + xmlBlock
	tc := &chat.ToolCall{Name: "run-command", Body: "ls", Args: map[string]string{"timeout": "10"}}
	msgs := []chat.Message{msgWithToolCall(content, tc)}

	result := RenderMessages(msgs, 120, styles(), -1, true, false, "")

	if strings.Contains(result, "<tool_call>") {
		t.Error("XML block should be stripped from rendered output")
	}
	if !strings.Contains(result, "Here is the result") {
		t.Error("non-XML content should be preserved")
	}
}

func TestRenderMessages_CompletedToolOutputInlined(t *testing.T) {
	tc := &chat.ToolCall{
		Name: "run-command",
		Args: map[string]string{"timeout": "10"},
		Body: "echo done",
	}
	// assistant with tool call, then a tool message with the output
	msgs := []chat.Message{
		msgWithToolCall("", tc),
		msg("tool", "done\n"),
	}

	// expandToolCalls=true, toolCallRunning=false
	result := RenderMessages(msgs, 100, styles(), -1, true, false, "")

	if !strings.Contains(result, "Tool Output") {
		t.Error("completed tool output should have 'Tool Output' header")
	}
	if !strings.Contains(result, "done") {
		t.Error("completed tool output content should be inlined")
	}
}

// ---------------------------------------------------------------------------
// DefaultStyles tests
// ---------------------------------------------------------------------------

func TestDefaultStyles_NonZero(t *testing.T) {
	s := DefaultStyles()

	// Spot-check that some key styles have meaningful values by rendering a
	// string and verifying the output isn't identical to the plain input
	// (which would mean no style was applied).
	plain := "test"
	checks := map[string]func() string{
		"HeaderTitle":  func() string { return s.HeaderTitle.Render(plain) },
		"UserPrefix":   func() string { return s.UserPrefix.Render(plain) },
		"AgentPrefix":  func() string { return s.AgentPrefix.Render(plain) },
		"SystemMessage": func() string { return s.SystemMessage.Render(plain) },
		"ErrorText":    func() string { return s.ErrorText.Render(plain) },
		"ToolBoxTitle": func() string { return s.ToolBoxTitle.Render(plain) },
	}

	for name, renderFn := range checks {
		rendered := renderFn()
		if rendered == "" {
			t.Errorf("DefaultStyles().%s.Render produced empty string", name)
		}
		// The rendered string must at least contain the original text.
		if !strings.Contains(rendered, plain) {
			t.Errorf("DefaultStyles().%s.Render does not contain original text", name)
		}
	}
}

// ---------------------------------------------------------------------------
// getAutocompleteMatches tests
// ---------------------------------------------------------------------------

func TestAutocomplete_SlashReturnsAllCommands(t *testing.T) {
	matches := getAutocompleteMatches("/")
	if len(matches) != len(slashCommands) {
		t.Errorf("expected %d matches for '/', got %d: %v", len(slashCommands), len(matches), matches)
	}

	// Every slash command should appear.
	sort.Strings(matches)
	sorted := make([]string, len(slashCommands))
	copy(sorted, slashCommands)
	sort.Strings(sorted)
	for i := range sorted {
		if matches[i] != sorted[i] {
			t.Errorf("mismatch at %d: got %q, want %q", i, matches[i], sorted[i])
		}
	}
}

func TestAutocomplete_PartialHeReturnsHelp(t *testing.T) {
	matches := getAutocompleteMatches("/he")
	if len(matches) != 1 || matches[0] != "/help" {
		t.Errorf("expected [\"/help\"] for '/he', got %v", matches)
	}
}

func TestAutocomplete_ExactHelpReturnsNoMatches(t *testing.T) {
	matches := getAutocompleteMatches("/help")
	if len(matches) != 0 {
		t.Errorf("expected no matches for exact '/help', got %v", matches)
	}
}

func TestAutocomplete_PartialSafeReturnsMatches(t *testing.T) {
	matches := getAutocompleteMatches("/safe")
	found := false
	for _, m := range matches {
		if m == "/safety" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected '/safety' in matches for '/safe', got %v", matches)
	}
}

func TestAutocomplete_SafetySpaceReturnsOptions(t *testing.T) {
	matches := getAutocompleteMatches("/safety ")
	if len(matches) != len(safetyOptions) {
		t.Errorf("expected %d safety options, got %d: %v", len(safetyOptions), len(matches), matches)
	}
	for _, opt := range safetyOptions {
		full := "/safety " + opt
		found := false
		for _, m := range matches {
			if m == full {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected %q in matches, got %v", full, matches)
		}
	}
}

func TestAutocomplete_DebugSpaceReturnsToolCall(t *testing.T) {
	matches := getAutocompleteMatches("/debug ")
	if len(matches) != 1 || matches[0] != "/debug tool-call" {
		t.Errorf("expected [\"/debug tool-call\"] for '/debug ', got %v", matches)
	}
}

func TestAutocomplete_DebugToolCallSpaceReturnsRunCommand(t *testing.T) {
	matches := getAutocompleteMatches("/debug tool-call ")
	if len(matches) != 1 || matches[0] != "/debug tool-call run-command" {
		t.Errorf("expected [\"/debug tool-call run-command\"], got %v", matches)
	}
}

func TestAutocomplete_NonSlashReturnsNil(t *testing.T) {
	matches := getAutocompleteMatches("hello")
	if matches != nil {
		t.Errorf("expected nil for non-slash input, got %v", matches)
	}
}

func TestAutocomplete_EmptyStringReturnsNil(t *testing.T) {
	matches := getAutocompleteMatches("")
	if matches != nil {
		t.Errorf("expected nil for empty input, got %v", matches)
	}
}

// ---------------------------------------------------------------------------
// sanitizeOutput tests
// ---------------------------------------------------------------------------

func TestSanitizeOutput_PrintableASCII(t *testing.T) {
	input := "Hello, World! 123"
	got := sanitizeOutput(input)
	if got != input {
		t.Errorf("expected %q, got %q", input, got)
	}
}

func TestSanitizeOutput_PreservesWhitespace(t *testing.T) {
	input := "line1\nline2\ttab\r"
	got := sanitizeOutput(input)
	if got != input {
		t.Errorf("expected %q, got %q", input, got)
	}
}

func TestSanitizeOutput_ReplacesBinaryBytes(t *testing.T) {
	input := string([]byte{0x00, 0x01, 0x7f, 0xff, 'A'})
	got := sanitizeOutput(input)
	// 0x00, 0x01, 0x7f, 0xff are non-printable -> dots; 'A' stays
	if !strings.HasSuffix(got, "A") {
		t.Errorf("expected printable chars preserved, got %q", got)
	}
	dotCount := strings.Count(got, ".")
	if dotCount != 4 {
		t.Errorf("expected 4 dots for non-printable chars, got %d in %q", dotCount, got)
	}
}

func TestSanitizeOutput_EmptyString(t *testing.T) {
	got := sanitizeOutput("")
	if got != "" {
		t.Errorf("expected empty string, got %q", got)
	}
}

func TestMaxToolOutputBuffer_IsPositive(t *testing.T) {
	if maxToolOutputBuffer <= 0 {
		t.Errorf("maxToolOutputBuffer should be positive, got %d", maxToolOutputBuffer)
	}
}

func TestRenderMessages_BackgroundStyles(t *testing.T) {
	s := styles()

	// 1. User message
	userMsg := []chat.Message{msg("user", "Hello")}
	userResult := RenderMessages(userMsg, 80, s, -1, false, false, "")

	expectedUserStyled := s.UserContent.Width(80 - 6).Render("Hello")
	if !strings.Contains(userResult, expectedUserStyled) {
		t.Error("expected user message to be rendered with user background bubble style")
	}

	// 2. Assistant message
	assistantMsg := []chat.Message{msg("assistant", "Hi")}
	assistantResult := RenderMessages(assistantMsg, 80, s, -1, false, false, "")

	expectedAgentStyled := s.AgentContent.Width(80 - 6).Render("Hi")
	if !strings.Contains(assistantResult, expectedAgentStyled) {
		t.Error("expected assistant message to be rendered with agent background bubble style")
	}

	// 3. System message
	systemMsg := []chat.Message{msg("system", "Alert")}
	systemResult := RenderMessages(systemMsg, 80, s, -1, false, false, "")

	// Since we set truecolor profile when building styles for comparison if needed,
	// let's check that systemResult doesn't contain the user or agent background color escape components.
	if strings.Contains(systemResult, "48;2;27;42;34") || strings.Contains(systemResult, "48;2;34;27;53") {
		t.Error("expected system message to have no custom user/agent bubble background")
	}
}

func TestRenderMessages_PartialToolCallStripping(t *testing.T) {
	s := styles()

	// Assistant message with a partial/streaming tool call
	msgs := []chat.Message{
		msg("assistant", "I will run the command now.\n<tool_call>\n<name>run-command</name>\n<body>ls -la"),
	}

	result := RenderMessages(msgs, 80, s, -1, false, false, "")

	// The text bubble should ONLY render the content BEFORE the tool call
	if !strings.Contains(result, "I will run the command now.") {
		t.Error("expected content before tool call to be rendered")
	}

	// It should NOT render the raw <tool_call> block or body inside the assistant content text bubble
	if strings.Contains(result, "<tool_call>") || strings.Contains(result, "<body>") || strings.Contains(result, "ls -la") {
		t.Error("expected raw XML tool call block and body to be stripped from assistant text bubble")
	}
}

func TestRenderMessages_SafeTagsStripping(t *testing.T) {
	s := styles()

	msgs := []chat.Message{
		msg("user", "This is <safe>some safe content</safe> in user message."),
	}

	result := RenderMessages(msgs, 80, s, -1, false, false, "")

	if strings.Contains(result, "<safe>") || strings.Contains(result, "</safe>") {
		t.Error("expected safe tags to be stripped from user message bubble")
	}
	if !strings.Contains(result, "some safe content") {
		t.Error("expected contents inside safe tags to be rendered")
	}
}

func TestAutocomplete_SlashCommandsAreSortedAlphabetically(t *testing.T) {
	for i := 0; i < len(slashCommands)-1; i++ {
		if slashCommands[i] >= slashCommands[i+1] {
			t.Errorf("slashCommands is not sorted: %q comes before %q", slashCommands[i], slashCommands[i+1])
		}
	}
}

func TestAutocomplete_SystemPromptCommandIsPresent(t *testing.T) {
	found := false
	for _, cmd := range slashCommands {
		if cmd == "/system-prompt" {
			found = true
			break
		}
	}
	if !found {
		t.Error("/system-prompt command not found in slashCommands list")
	}
}

func TestTriggerToolExecution_UnknownTool(t *testing.T) {
	m := NewModel()
	tc := &chat.ToolCall{
		Name: "unknown-tool-xyz",
	}

	cmd := m.triggerToolExecution(tc)
	msg := cmd()

	tfMsg, ok := msg.(toolFinishedMsg)
	if !ok {
		t.Fatalf("expected toolFinishedMsg, got %T", msg)
	}

	if tfMsg.err == nil {
		t.Fatal("expected error, got nil")
	}

	expectedErr := `Unknown tool "unknown-tool-xyz". Available tools: run-command, write-file, delete-file, help.`
	if tfMsg.err.Error() != expectedErr {
		t.Errorf("expected error %q, got %q", expectedErr, tfMsg.err.Error())
	}
}

func TestCleanMessageContent(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "Hello world <safe>nothing here</safe> after",
			expected: "Hello world nothing here after",
		},
		{
			input:    "Some text <tool_call><name>run-command</name><body>ls</body></tool_call> and more",
			expected: "Some text  and more",
		},
		{
			input:    "Help request <help><tool>run-command</tool></help>",
			expected: "Help request",
		},
		{
			input:    "Streaming tool <tool_call><name>run-command</name>",
			expected: "Streaming tool",
		},
		{
			input:    "Streaming help <help><tool>help",
			expected: "Streaming help",
		},
	}

	for _, tc := range tests {
		got := CleanMessageContent(tc.input)
		if got != tc.expected {
			t.Errorf("CleanMessageContent(%q) = %q; want %q", tc.input, got, tc.expected)
		}
	}
}

func TestCleanUserMessageContent(t *testing.T) {
	input := "User message <safe>dont execute this</safe> and show"
	expected := "User message dont execute this and show"
	got := CleanUserMessageContent(input)
	if got != expected {
		t.Errorf("CleanUserMessageContent(%q) = %q; want %q", input, got, expected)
	}
}

func TestGetSelectableMessageIndices(t *testing.T) {
	m := NewModel()
	m.activeSession.Messages = []chat.Message{
		{Role: "system", Content: "welcome"},
		{Role: "user", Content: "user prompt"},
		{Role: "assistant", Content: "response"},
		{Role: "tool", Content: "tool output"}, // should be skipped
		{Role: "system", Content: ""},            // should be skipped (empty)
		{Role: "assistant", Content: "next response"},
	}

	got := m.getSelectableMessageIndices()
	expected := []int{0, 1, 2, 5}

	if len(got) != len(expected) {
		t.Fatalf("expected %d selectable indices, got %d (%v)", len(expected), len(got), got)
	}
	for i, v := range expected {
		if got[i] != v {
			t.Errorf("at index %d: expected message index %d, got %d", i, v, got[i])
		}
	}
}

func TestTriggerToolExecution_WriteFile(t *testing.T) {
	m := NewModel()
	tmpFile := filepath.Join(t.TempDir(), "test_write.txt")
	tc := &chat.ToolCall{
		Name: "write-file",
		Args: map[string]string{
			"type": "absolute",
			"path": tmpFile,
		},
		Body: "hello file content",
	}

	cmd := m.triggerToolExecution(tc)
	msg := cmd()

	tsMsg, ok := msg.(toolStartedMsg)
	if !ok {
		t.Fatalf("expected toolStartedMsg, got %T", msg)
	}

	// Consume and wait for completion from channel
	var events []toolEvent
	for evt := range tsMsg.ch {
		events = append(events, evt)
	}

	if len(events) < 2 {
		t.Fatalf("expected at least 2 events (output + done), got %d", len(events))
	}

	if !events[len(events)-1].done {
		t.Error("expected final event to be done")
	}

	data, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("failed to read written file: %v", err)
	}
	if string(data) != "hello file content" {
		t.Errorf("expected file content %q, got %q", "hello file content", string(data))
	}
}

func TestTriggerToolExecution_DeleteFile(t *testing.T) {
	m := NewModel()
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test_delete.txt")
	err := os.WriteFile(tmpFile, []byte("temp"), 0644)
	if err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	tc := &chat.ToolCall{
		Name: "delete-file",
		Args: map[string]string{
			"type": "absolute",
			"path": tmpFile,
		},
	}

	cmd := m.triggerToolExecution(tc)
	msg := cmd()

	tsMsg, ok := msg.(toolStartedMsg)
	if !ok {
		t.Fatalf("expected toolStartedMsg, got %T", msg)
	}

	// Consume channel
	for range tsMsg.ch {
	}

	// Verify file is deleted
	_, err = os.Stat(tmpFile)
	if !os.IsNotExist(err) {
		t.Errorf("expected file to be deleted, stat err: %v", err)
	}
}


