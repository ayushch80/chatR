package chatgpt

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"

	"chatR/internal/chat"

	"golang.org/x/net/websocket"
)

// BridgeMessage represents messages exchanged over the WebSocket bridge with the browser extension.
type BridgeMessage struct {
	Event   string `json:"event"`
	Prompt  string `json:"prompt,omitempty"`
	Text    string `json:"text,omitempty"`
	Message string `json:"message,omitempty"`
}

// ChatGPTProvider bridges the terminal UI to a ChatGPT browser tab via WebSocket.
type ChatGPTProvider struct {
	wsConn    *websocket.Conn
	connMutex sync.RWMutex
	chunkChan chan chat.ResponseChunk
	addr      string       // listen address (e.g. "127.0.0.1:3080" or ":0")
	listener  net.Listener // the active TCP listener, if any
	ready     chan struct{} // closed once the server is accepting connections
}

var (
	providerInstance *ChatGPTProvider
	once             sync.Once
)

// NewProvider instantiates a new ChatGPTProvider and starts the WebSocket server bridge.
func NewProvider() *ChatGPTProvider {
	once.Do(func() {
		providerInstance = newProvider("127.0.0.1:3080")
	})
	return providerInstance
}

// newProvider creates a ChatGPTProvider bound to the given address.
// Used internally and by tests (with ":0" for a random free port).
func newProvider(addr string) *ChatGPTProvider {
	p := &ChatGPTProvider{
		chunkChan: make(chan chat.ResponseChunk, 100),
		addr:      addr,
		ready:     make(chan struct{}),
	}
	go p.startServer()
	return p
}

// Name returns the provider identification name.
func (p *ChatGPTProvider) Name() string {
	return "ChatGPT"
}

// IsConnected returns whether the browser extension is currently connected.
func (p *ChatGPTProvider) IsConnected() bool {
	p.connMutex.RLock()
	defer p.connMutex.RUnlock()
	return p.wsConn != nil
}

// Addr blocks until the server is ready and returns the actual listen address.
// Useful in tests where the OS assigns a random port.
func (p *ChatGPTProvider) Addr() string {
	<-p.ready
	return p.addr
}

// Close shuts down the WebSocket server listener.
func (p *ChatGPTProvider) Close() error {
	if p.listener != nil {
		return p.listener.Close()
	}
	return nil
}

func (p *ChatGPTProvider) startServer() {
	mux := http.NewServeMux()

	// Use websocket.Server with a permissive Handshake so that connections
	// from any origin are accepted. The default websocket.Handler performs
	// origin checking which rejects browser-extension origins
	// (moz-extension://, chrome-extension://) — that was a root cause of
	// the "connection refused" behaviour reported by the user.
	wsServer := &websocket.Server{
		Handler: websocket.Handler(p.handleWS),
		Handshake: func(config *websocket.Config, req *http.Request) error {
			return nil // accept all origins for the local bridge
		},
	}
	mux.Handle("/ws", wsServer)

	// Health endpoint for easy connectivity verification
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	listener, err := net.Listen("tcp", p.addr)
	if err != nil {
		close(p.ready)
		return
	}
	p.listener = listener
	p.addr = listener.Addr().String() // update with the OS-assigned address
	close(p.ready)

	server := &http.Server{Handler: mux}
	_ = server.Serve(listener) // blocks until listener is closed
}

func (p *ChatGPTProvider) handleWS(ws *websocket.Conn) {
	p.connMutex.Lock()
	p.wsConn = ws
	p.connMutex.Unlock()

	defer func() {
		p.connMutex.Lock()
		if p.wsConn == ws {
			p.wsConn = nil
		}
		p.connMutex.Unlock()
		ws.Close()
	}()

	// Read loop to receive streaming tokens and done signals from browser content script
	for {
		var msg BridgeMessage
		err := websocket.JSON.Receive(ws, &msg)
		if err != nil {
			// Connection closed or broken
			break
		}

		switch msg.Event {
		case "token_delta":
			p.chunkChan <- chat.ResponseChunk{ContentDelta: msg.Text}
		case "correction":
			p.chunkChan <- chat.ResponseChunk{FullText: msg.Text}
		case "done":
			p.chunkChan <- chat.ResponseChunk{Done: true, FullText: msg.Text}
		case "error":
			p.chunkChan <- chat.ResponseChunk{Error: errors.New(msg.Message)}
		}
	}
}

// SendMessage sends the prompt to the browser extension via WebSocket and returns the streaming channel.
func (p *ChatGPTProvider) SendMessage(ctx context.Context, messages []chat.Message) (<-chan chat.ResponseChunk, error) {
	p.connMutex.RLock()
	ws := p.wsConn
	p.connMutex.RUnlock()

	if ws == nil {
		return nil, errors.New("browser extension is not connected. Please open https://chatgpt.com/ and verify the chatR Bridge extension is running")
	}

	// Determine the last message content to send as prompt (user message or tool output)
	var lastPrompt string
	if len(messages) > 0 {
		lastPrompt = messages[len(messages)-1].Content
	}

	// Re-create the chunk channel for this streaming session
	p.chunkChan = make(chan chat.ResponseChunk, 1000)

	// Send prompt to browser extension
	cmd := BridgeMessage{
		Event:  "send_prompt",
		Prompt: lastPrompt,
	}

	err := websocket.JSON.Send(ws, cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to transmit prompt to extension: %w", err)
	}

	return p.chunkChan, nil
}
