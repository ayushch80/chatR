package mock

import (
	"context"
	"strings"
	"time"

	"chatR/internal/chat"
)

// MockProvider is a simulated chat backend that streams responses and creates mock tool calls.
type MockProvider struct{}

// NewProvider instantiates a new MockProvider.
func NewProvider() *MockProvider {
	return &MockProvider{}
}

// Name returns the provider identification name.
func (p *MockProvider) Name() string {
	return "Mock"
}

// SendMessage streams responses back via a channel, simulating latency and model reasoning.
func (p *MockProvider) SendMessage(ctx context.Context, messages []chat.Message) (<-chan chat.ResponseChunk, error) {
	ch := make(chan chat.ResponseChunk, 100)

	// Determine last message to generate context-specific mock response
	var lastMsg chat.Message
	if len(messages) > 0 {
		lastMsg = messages[len(messages)-1]
	}

	go func() {
		defer close(ch)

		// Simulate initial network latency
		select {
		case <-ctx.Done():
			ch <- chat.ResponseChunk{Error: ctx.Err()}
			return
		case <-time.After(600 * time.Millisecond):
		}

		var fullContent string
		var toolCall *chat.ToolCall

		if lastMsg.Role == "tool" {
			fullContent = "I have successfully run the requested operation and verified the output. Everything looks perfect!"
		} else {
			promptLower := strings.ToLower(lastMsg.Content)
			if strings.Contains(promptLower, "build") || strings.Contains(promptLower, "run") || strings.Contains(promptLower, "test") {
				fullContent = "I will execute the requested command for you. Spawning bash to run it..."
				toolCall = &chat.ToolCall{
					Name: "run-command",
					Body: lastMsg.Content,
				}
			} else if strings.Contains(promptLower, "file") || strings.Contains(promptLower, "read") || strings.Contains(promptLower, "write") {
				fullContent = "I can read and write files to your project workspace. Tell me which file you would like to create or edit!"
			} else {
				responses := []string{
					"I'm ChatGPT, operating through chatR! I don't require any API keys. How can I help you code today?",
					"I can help you build, debug, and design your applications. Try asking me code questions or explaining your project setup.",
					"Because we are using your authenticated browser session, my context limits are identical to what you get on chatgpt.com!",
				}
				// Deterministically pick a response based on prompt length
				idx := len(lastMsg.Content) % len(responses)
				fullContent = responses[idx]
			}
		}

		// Stream content word by word to feel premium and dynamic
		words := strings.Split(fullContent, " ")
		for i, word := range words {
			delta := word
			if i > 0 {
				delta = " " + word
			}

			select {
			case <-ctx.Done():
				ch <- chat.ResponseChunk{Error: ctx.Err()}
				return
			case <-time.After(30 * time.Millisecond):
			}

			ch <- chat.ResponseChunk{ContentDelta: delta}
		}

		// Stream the tool call if any
		if toolCall != nil {
			select {
			case <-ctx.Done():
				ch <- chat.ResponseChunk{Error: ctx.Err()}
				return
			case <-time.After(100 * time.Millisecond):
			}
			ch <- chat.ResponseChunk{ToolCall: toolCall}
		}

		// Send final done chunk
		ch <- chat.ResponseChunk{Done: true}
	}()

	return ch, nil
}
