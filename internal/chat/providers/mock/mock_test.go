package mock_test

import (
	"context"
	"strings"
	"testing"

	"chatR/internal/chat"
	"chatR/internal/chat/providers/mock"
)

func TestMockProvider_Name(t *testing.T) {
	p := mock.NewProvider()
	if p.Name() != "Mock" {
		t.Errorf("expected provider name 'Mock', got %q", p.Name())
	}
}

func TestMockProvider_StreamRegularMessage(t *testing.T) {
	p := mock.NewProvider()
	messages := []chat.Message{
		{Role: "user", Content: "hello"},
	}

	ch, err := p.SendMessage(context.Background(), messages)
	if err != nil {
		t.Fatalf("failed to SendMessage: %v", err)
	}

	var content string
	var done bool
	var hasToolCall bool

	// Read chunks
	for chunk := range ch {
		if chunk.Error != nil {
			t.Fatalf("received unexpected error in stream chunk: %v", chunk.Error)
		}
		if chunk.ContentDelta != "" {
			content += chunk.ContentDelta
		}
		if chunk.ToolCall != nil {
			hasToolCall = true
		}
		if chunk.Done {
			done = true
		}
	}

	if !done {
		t.Error("expected Done chunk at the end of the stream")
	}
	if hasToolCall {
		t.Error("expected no tool call for regular message")
	}

	// The mock response is chosen deterministically based on prompt length % responses.
	// "hello" length is 5. 5 % 3 = 2. The 3rd response in list (idx 2) is:
	// "Because we are using your authenticated browser session, my context limits are identical to what you get on chatgpt.com!"
	expectedContent := "Because we are using your authenticated browser session, my context limits are identical to what you get on chatgpt.com!"
	if strings.TrimSpace(content) != expectedContent {
		t.Errorf("expected content %q, got %q", expectedContent, content)
	}
}

func TestMockProvider_StreamToolCallMessage(t *testing.T) {
	p := mock.NewProvider()
	messages := []chat.Message{
		{Role: "user", Content: "run build and test commands"},
	}

	ch, err := p.SendMessage(context.Background(), messages)
	if err != nil {
		t.Fatalf("failed to SendMessage: %v", err)
	}

	var content string
	var done bool
	var toolCall *chat.ToolCall

	for chunk := range ch {
		if chunk.Error != nil {
			t.Fatalf("received unexpected error in stream chunk: %v", chunk.Error)
		}
		if chunk.ContentDelta != "" {
			content += chunk.ContentDelta
		}
		if chunk.ToolCall != nil {
			toolCall = chunk.ToolCall
		}
		if chunk.Done {
			done = true
		}
	}

	if !done {
		t.Error("expected Done chunk at the end of the stream")
	}
	expectedContent := "I will execute the requested command for you. Spawning bash to run it..."
	if strings.TrimSpace(content) != expectedContent {
		t.Errorf("expected content %q, got %q", expectedContent, content)
	}
	if toolCall == nil {
		t.Fatal("expected tool call to be generated, got nil")
	}
	if toolCall.Name != "run-command" {
		t.Errorf("expected tool call name 'run-command', got %q", toolCall.Name)
	}
	if toolCall.Body != "run build and test commands" {
		t.Errorf("expected tool call body 'run build and test commands', got %q", toolCall.Body)
	}
}

func TestMockProvider_ToolResultMessage(t *testing.T) {
	p := mock.NewProvider()
	messages := []chat.Message{
		{Role: "user", Content: "run build"},
		{Role: "assistant", Content: "Spawning bash..."},
		{Role: "tool", Content: "Success"},
	}

	ch, err := p.SendMessage(context.Background(), messages)
	if err != nil {
		t.Fatalf("failed to SendMessage: %v", err)
	}

	var content string
	var done bool

	for chunk := range ch {
		if chunk.Error != nil {
			t.Fatalf("received unexpected error in stream chunk: %v", chunk.Error)
		}
		if chunk.ContentDelta != "" {
			content += chunk.ContentDelta
		}
		if chunk.Done {
			done = true
		}
	}

	if !done {
		t.Error("expected Done chunk at the end of the stream")
	}
	expectedContent := "I have successfully run the requested operation and verified the output. Everything looks perfect!"
	if strings.TrimSpace(content) != expectedContent {
		t.Errorf("expected content %q, got %q", expectedContent, content)
	}
}

func TestMockProvider_ContextCancellation(t *testing.T) {
	p := mock.NewProvider()
	messages := []chat.Message{
		{Role: "user", Content: "hello"},
	}

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel immediately before or during streaming
	cancel()

	ch, err := p.SendMessage(ctx, messages)
	if err != nil {
		t.Fatalf("failed to SendMessage: %v", err)
	}

	var hasError bool
	for chunk := range ch {
		if chunk.Error != nil {
			hasError = true
			if chunk.Error != context.Canceled {
				t.Errorf("expected context.Canceled, got %v", chunk.Error)
			}
		}
	}

	if !hasError {
		t.Error("expected error chunk due to cancelled context")
	}
}
