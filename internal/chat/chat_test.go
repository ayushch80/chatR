package chat_test

import (
	"strings"
	"testing"

	"chatR/internal/chat"
)

// ---------------------------------------------------------------------------
// ParseToolCall tests
// ---------------------------------------------------------------------------

func TestParseToolCall_ValidFull(t *testing.T) {
	input := `<tool_call>
<name>run_command</name>
<args>
<dir>/home/user</dir>
<cmd>ls -la</cmd>
</args>
<body>some body content</body>
</tool_call>`

	tc := chat.ParseToolCall(input)
	if tc == nil {
		t.Fatal("expected non-nil ToolCall, got nil")
	}
	if tc.Name != "run_command" {
		t.Errorf("Name = %q, want %q", tc.Name, "run_command")
	}
	if tc.Body != "some body content" {
		t.Errorf("Body = %q, want %q", tc.Body, "some body content")
	}
	if len(tc.Args) != 2 {
		t.Fatalf("len(Args) = %d, want 2", len(tc.Args))
	}
	if tc.Args["dir"] != "/home/user" {
		t.Errorf("Args[dir] = %q, want %q", tc.Args["dir"], "/home/user")
	}
	if tc.Args["cmd"] != "ls -la" {
		t.Errorf("Args[cmd] = %q, want %q", tc.Args["cmd"], "ls -la")
	}
}

func TestParseToolCall_NameAndBodyOnly(t *testing.T) {
	input := `<tool_call>
<name>greet</name>
<body>Hello, world!</body>
</tool_call>`

	tc := chat.ParseToolCall(input)
	if tc == nil {
		t.Fatal("expected non-nil ToolCall, got nil")
	}
	if tc.Name != "greet" {
		t.Errorf("Name = %q, want %q", tc.Name, "greet")
	}
	if tc.Body != "Hello, world!" {
		t.Errorf("Body = %q, want %q", tc.Body, "Hello, world!")
	}
	if len(tc.Args) != 0 {
		t.Errorf("len(Args) = %d, want 0", len(tc.Args))
	}
}

func TestParseToolCall_NameAndArgsOnly(t *testing.T) {
	input := `<tool_call>
<name>search</name>
<args>
<query>Go testing</query>
</args>
</tool_call>`

	tc := chat.ParseToolCall(input)
	if tc == nil {
		t.Fatal("expected non-nil ToolCall, got nil")
	}
	if tc.Name != "search" {
		t.Errorf("Name = %q, want %q", tc.Name, "search")
	}
	if tc.Body != "" {
		t.Errorf("Body = %q, want empty string", tc.Body)
	}
	if tc.Args["query"] != "Go testing" {
		t.Errorf("Args[query] = %q, want %q", tc.Args["query"], "Go testing")
	}
}

func TestParseToolCall_MissingName(t *testing.T) {
	input := `<tool_call>
<args><key>value</key></args>
<body>some body</body>
</tool_call>`

	tc := chat.ParseToolCall(input)
	if tc != nil {
		t.Errorf("expected nil ToolCall when name is missing, got %+v", tc)
	}
}

func TestParseToolCall_NoToolCallTag(t *testing.T) {
	input := `<name>run_command</name><body>hi</body>`

	tc := chat.ParseToolCall(input)
	if tc != nil {
		t.Errorf("expected nil when <tool_call> tag is absent, got %+v", tc)
	}
}

func TestParseToolCall_EmptyString(t *testing.T) {
	tc := chat.ParseToolCall("")
	if tc != nil {
		t.Errorf("expected nil for empty input, got %+v", tc)
	}
}

func TestParseToolCall_MultipleArgs(t *testing.T) {
	input := `<tool_call>
<name>deploy</name>
<args>
<env>production</env>
<region>us-east-1</region>
<version>1.2.3</version>
</args>
</tool_call>`

	tc := chat.ParseToolCall(input)
	if tc == nil {
		t.Fatal("expected non-nil ToolCall, got nil")
	}

	expected := map[string]string{
		"env":     "production",
		"region":  "us-east-1",
		"version": "1.2.3",
	}
	if len(tc.Args) != len(expected) {
		t.Fatalf("len(Args) = %d, want %d", len(tc.Args), len(expected))
	}
	for k, want := range expected {
		if got := tc.Args[k]; got != want {
			t.Errorf("Args[%s] = %q, want %q", k, got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// SafetyMode.Next tests
// ---------------------------------------------------------------------------

func TestSafetyModeNext_Cycle(t *testing.T) {
	tests := []struct {
		start chat.SafetyMode
		want  chat.SafetyMode
	}{
		{chat.SafetySafe, chat.SafetyBalanced},
		{chat.SafetyBalanced, chat.SafetyAuto},
		{chat.SafetyAuto, chat.SafetySafe},
	}

	for _, tt := range tests {
		got := tt.start.Next()
		if got != tt.want {
			t.Errorf("SafetyMode(%q).Next() = %q, want %q", tt.start, got, tt.want)
		}
	}
}

func TestSafetyModeNext_InvalidDefaultsToBalanced(t *testing.T) {
	invalid := chat.SafetyMode("Unknown")
	got := invalid.Next()
	if got != chat.SafetyBalanced {
		t.Errorf("SafetyMode(%q).Next() = %q, want %q", invalid, got, chat.SafetyBalanced)
	}
}

// ---------------------------------------------------------------------------
// Session / GenerateSessionID tests
// ---------------------------------------------------------------------------

func TestNewSession_FieldsPopulated(t *testing.T) {
	s := chat.NewSession("Test Chat")

	if s.Title != "Test Chat" {
		t.Errorf("Title = %q, want %q", s.Title, "Test Chat")
	}
	if !strings.HasPrefix(s.ID, "chatr_chat_") {
		t.Errorf("ID = %q, want prefix %q", s.ID, "chatr_chat_")
	}
	if s.ID == "" {
		t.Error("ID should not be empty")
	}
	if s.CreatedAt.IsZero() {
		t.Error("CreatedAt should not be zero")
	}
	if s.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should not be zero")
	}
	if s.Messages == nil {
		t.Error("Messages should be initialized (not nil)")
	}
}

func TestGenerateSessionID_Unique(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		id := chat.GenerateSessionID()
		if seen[id] {
			t.Fatalf("duplicate ID detected: %s", id)
		}
		seen[id] = true
	}
}

func TestGenerateSessionID_HasPrefix(t *testing.T) {
	id := chat.GenerateSessionID()
	if !strings.HasPrefix(id, "chatr_chat_") {
		t.Errorf("GenerateSessionID() = %q, want prefix %q", id, "chatr_chat_")
	}
}

// ---------------------------------------------------------------------------
// Message struct default tests
// ---------------------------------------------------------------------------

func TestMessage_ToolCallNilByDefault(t *testing.T) {
	m := chat.Message{
		Role:    "user",
		Content: "hello",
	}
	if m.ToolCall != nil {
		t.Errorf("ToolCall = %+v, want nil by default", m.ToolCall)
	}
}

func TestParseToolCall_SafeBlockPrevention(t *testing.T) {
	// A tool call inside a fully-closed <safe> block should not be parsed
	inputClosed := `<safe>
<tool_call>
<name>run-command</name>
<body>ls -la</body>
</tool_call>
</safe>`
	tcClosed := chat.ParseToolCall(inputClosed)
	if tcClosed != nil {
		t.Errorf("expected tool call inside fully-closed <safe> block to be ignored, got %+v", tcClosed)
	}

	// A tool call inside an unclosed <safe> block to the end of content should not be parsed
	inputUnclosed := `Some text. <safe>
<tool_call>
<name>run-command</name>
<body>ls -la</body>
</tool_call>`
	tcUnclosed := chat.ParseToolCall(inputUnclosed)
	if tcUnclosed != nil {
		t.Errorf("expected tool call inside unclosed <safe> block to be ignored, got %+v", tcUnclosed)
	}

	// Tool call outside safe block should still be parsed normally
	inputMixed := `<safe>
<tool_call>
<name>ignored-command</name>
<body>ls</body>
</tool_call>
</safe>
<tool_call>
<name>run-command</name>
<body>ls -la</body>
</tool_call>`
	tcMixed := chat.ParseToolCall(inputMixed)
	if tcMixed == nil {
		t.Fatal("expected non-nil tool call outside safe block")
	}
	if tcMixed.Name != "run-command" {
		t.Errorf("expected Name = %q, got %q", "run-command", tcMixed.Name)
	}
}

func TestParseToolCall_HelpBlock(t *testing.T) {
	// 1. General help
	inputGeneral := `<help></help>`
	tcGeneral := chat.ParseToolCall(inputGeneral)
	if tcGeneral == nil {
		t.Fatal("expected non-nil tool call for general help block")
	}
	if tcGeneral.Name != "help" {
		t.Errorf("expected Name = %q, got %q", "help", tcGeneral.Name)
	}
	if len(tcGeneral.Args) != 0 {
		t.Errorf("expected len(Args) = 0, got %d", len(tcGeneral.Args))
	}

	// 2. Specific tool help
	inputSpecific := `<help><tool>run-command</tool></help>`
	tcSpecific := chat.ParseToolCall(inputSpecific)
	if tcSpecific == nil {
		t.Fatal("expected non-nil tool call for specific tool help block")
	}
	if tcSpecific.Name != "help" {
		t.Errorf("expected Name = %q, got %q", "help", tcSpecific.Name)
	}
	if tcSpecific.Args["tool"] != "run-command" {
		t.Errorf("expected Args[tool] = %q, got %q", "run-command", tcSpecific.Args["tool"])
	}
}

func TestParseToolCall_NestedBodyTags(t *testing.T) {
	input := `<tool_call>
  <name>run-command</name>
  <body>bash -lc "cat > index.html <<'EOF'
<!DOCTYPE html>
<html>
<head><title>Test</title></head>
<body>
  <h1>Hello World</h1>
</body>
</html>
EOF"</body>
</tool_call>`

	tc := chat.ParseToolCall(input)
	if tc == nil {
		t.Fatal("expected non-nil tool call for nested body tags")
	}
	if tc.Name != "run-command" {
		t.Errorf("expected Name = %q, got %q", "run-command", tc.Name)
	}

	expectedBody := `bash -lc "cat > index.html <<'EOF'
<!DOCTYPE html>
<html>
<head><title>Test</title></head>
<body>
  <h1>Hello World</h1>
</body>
</html>
EOF"`

	if tc.Body != expectedBody {
		t.Errorf("expected Body = %q, got %q", expectedBody, tc.Body)
	}
}

func TestParseToolCall_WriteFile(t *testing.T) {
	input := `<write-file type="relative" path="test.txt">
hello inside file
</write-file>`
	tc := chat.ParseToolCall(input)
	if tc == nil {
		t.Fatal("expected non-nil tool call for write-file tag")
	}
	if tc.Name != "write-file" {
		t.Errorf("expected Name = %q, got %q", "write-file", tc.Name)
	}
	if tc.Args["type"] != "relative" {
		t.Errorf("expected Args[type] = %q, got %q", "relative", tc.Args["type"])
	}
	if tc.Args["path"] != "test.txt" {
		t.Errorf("expected Args[path] = %q, got %q", "test.txt", tc.Args["path"])
	}
	if tc.Body != "hello inside file" {
		t.Errorf("expected Body = %q, got %q", "hello inside file", tc.Body)
	}
}

func TestParseToolCall_DeleteFile(t *testing.T) {
	inputSelf := `<delete-file type="absolute" path="/tmp/test.log" />`
	tcSelf := chat.ParseToolCall(inputSelf)
	if tcSelf == nil {
		t.Fatal("expected non-nil tool call for self-closing delete-file")
	}
	if tcSelf.Name != "delete-file" {
		t.Errorf("expected Name = %q, got %q", "delete-file", tcSelf.Name)
	}
	if tcSelf.Args["type"] != "absolute" {
		t.Errorf("expected Args[type] = %q, got %q", "absolute", tcSelf.Args["type"])
	}
	if tcSelf.Args["path"] != "/tmp/test.log" {
		t.Errorf("expected Args[path] = %q, got %q", "/tmp/test.log", tcSelf.Args["path"])
	}
}
