package chat

import (
	"context"
)

// ResponseChunk represents a single chunk of data streamed from the provider.
type ResponseChunk struct {
	ContentDelta string    `json:"content_delta,omitempty"`
	FullText     string    `json:"full_text,omitempty"`
	ToolCall     *ToolCall `json:"tool_call,omitempty"`
	Error        error     `json:"-"`
	Done         bool      `json:"done"`
}

// Provider defines the interface for chat backends.
type Provider interface {
	Name() string
	SendMessage(ctx context.Context, messages []Message) (<-chan ResponseChunk, error)
}
