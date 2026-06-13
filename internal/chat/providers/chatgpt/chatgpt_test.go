package chatgpt

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"chatR/internal/chat"

	"golang.org/x/net/websocket"
)

// startTestProvider creates a provider on a random OS-assigned port and
// registers cleanup to shut it down when the test ends.
func startTestProvider(t *testing.T) *ChatGPTProvider {
	t.Helper()
	p := newProvider("127.0.0.1:0") // OS picks a free port
	<-p.ready
	if p.listener == nil {
		t.Fatal("Server failed to start (listener is nil)")
	}
	t.Cleanup(func() { p.Close() })
	return p
}

// dialWS connects a Go WebSocket client to the provider's /ws endpoint.
func dialWS(t *testing.T, addr string) *websocket.Conn {
	t.Helper()
	url := fmt.Sprintf("ws://%s/ws", addr)
	ws, err := websocket.Dial(url, "", "http://localhost")
	if err != nil {
		t.Fatalf("websocket.Dial(%s) failed: %v", url, err)
	}
	t.Cleanup(func() { ws.Close() })
	return ws
}

// dialWSWithOrigin connects with a custom Origin header (simulates extension).
func dialWSWithOrigin(t *testing.T, addr, origin string) *websocket.Conn {
	t.Helper()
	url := fmt.Sprintf("ws://%s/ws", addr)
	ws, err := websocket.Dial(url, "", origin)
	if err != nil {
		t.Fatalf("websocket.Dial(%s) with origin %q failed: %v", url, origin, err)
	}
	t.Cleanup(func() { ws.Close() })
	return ws
}

// -------------------------------------------------------------------
// Server lifecycle tests
// -------------------------------------------------------------------

func TestServerStartsAndHealthEndpoint(t *testing.T) {
	p := startTestProvider(t)

	resp, err := http.Get(fmt.Sprintf("http://%s/health", p.Addr()))
	if err != nil {
		t.Fatalf("Health request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "ok" {
		t.Fatalf("Expected body 'ok', got %q", string(body))
	}
}

func TestServerListensOnCorrectAddr(t *testing.T) {
	p := startTestProvider(t)
	addr := p.Addr()
	if addr == "" {
		t.Fatal("Addr() returned empty string")
	}
	t.Logf("Server listening on %s", addr)
}

// -------------------------------------------------------------------
// WebSocket connection tests
// -------------------------------------------------------------------

func TestWebSocketConnects(t *testing.T) {
	p := startTestProvider(t)

	if p.IsConnected() {
		t.Fatal("IsConnected should be false before any client connects")
	}

	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond) // let handleWS goroutine set wsConn

	if !p.IsConnected() {
		t.Fatal("IsConnected should be true after client connects")
	}

	ws.Close()
	time.Sleep(50 * time.Millisecond)

	if p.IsConnected() {
		t.Fatal("IsConnected should be false after client disconnects")
	}
}

func TestWebSocketAcceptsExtensionOrigin(t *testing.T) {
	p := startTestProvider(t)

	// Simulate a Firefox extension origin — this was rejected by the
	// default websocket.Handler origin check before our fix.
	ws := dialWSWithOrigin(t, p.Addr(), "moz-extension://abcdef12-3456-7890-abcd-ef1234567890")
	time.Sleep(50 * time.Millisecond)

	if !p.IsConnected() {
		t.Fatal("Server should accept connections from moz-extension:// origins")
	}
	ws.Close()
}

func TestWebSocketAcceptsChromeExtensionOrigin(t *testing.T) {
	p := startTestProvider(t)

	ws := dialWSWithOrigin(t, p.Addr(), "chrome-extension://abcdef1234567890")
	time.Sleep(50 * time.Millisecond)

	if !p.IsConnected() {
		t.Fatal("Server should accept connections from chrome-extension:// origins")
	}
	ws.Close()
}

// -------------------------------------------------------------------
// Message exchange tests (extension → provider)
// -------------------------------------------------------------------

func TestReceiveTokenDelta(t *testing.T) {
	p := startTestProvider(t)
	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond)

	msg := BridgeMessage{Event: "token_delta", Text: "Hello"}
	if err := websocket.JSON.Send(ws, msg); err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	select {
	case chunk := <-p.chunkChan:
		if chunk.ContentDelta != "Hello" {
			t.Fatalf("Expected delta 'Hello', got %q", chunk.ContentDelta)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timed out waiting for token_delta chunk")
	}
}

func TestReceiveDone(t *testing.T) {
	p := startTestProvider(t)
	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond)

	msg := BridgeMessage{Event: "done"}
	if err := websocket.JSON.Send(ws, msg); err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	select {
	case chunk := <-p.chunkChan:
		if !chunk.Done {
			t.Fatal("Expected Done=true")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timed out waiting for done chunk")
	}
}

func TestReceiveError(t *testing.T) {
	p := startTestProvider(t)
	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond)

	msg := BridgeMessage{Event: "error", Message: "something broke"}
	if err := websocket.JSON.Send(ws, msg); err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	select {
	case chunk := <-p.chunkChan:
		if chunk.Error == nil {
			t.Fatal("Expected non-nil error")
		}
		if chunk.Error.Error() != "something broke" {
			t.Fatalf("Expected 'something broke', got %q", chunk.Error.Error())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timed out waiting for error chunk")
	}
}

func TestReceiveMultipleTokenDeltas(t *testing.T) {
	p := startTestProvider(t)
	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond)

	words := []string{"Hello", " world", "!"}
	for _, w := range words {
		msg := BridgeMessage{Event: "token_delta", Text: w}
		if err := websocket.JSON.Send(ws, msg); err != nil {
			t.Fatalf("Send failed: %v", err)
		}
	}

	var got string
	for i := 0; i < len(words); i++ {
		select {
		case chunk := <-p.chunkChan:
			got += chunk.ContentDelta
		case <-time.After(2 * time.Second):
			t.Fatalf("Timed out after %d chunks", i)
		}
	}
	if got != "Hello world!" {
		t.Fatalf("Expected 'Hello world!', got %q", got)
	}
}

// -------------------------------------------------------------------
// Message exchange tests (provider → extension via SendMessage)
// -------------------------------------------------------------------

func TestSendMessageRelaysPromptToClient(t *testing.T) {
	p := startTestProvider(t)
	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond)

	// Start reading from the client side in a goroutine
	received := make(chan BridgeMessage, 1)
	go func() {
		var msg BridgeMessage
		if err := websocket.JSON.Receive(ws, &msg); err != nil {
			return
		}
		received <- msg
	}()

	messages := []chat.Message{
		{Role: "user", Content: "build something cool"},
	}
	ch, err := p.SendMessage(context.Background(), messages)
	if err != nil {
		t.Fatalf("SendMessage failed: %v", err)
	}
	_ = ch

	select {
	case msg := <-received:
		if msg.Event != "send_prompt" {
			t.Fatalf("Expected event 'send_prompt', got %q", msg.Event)
		}
		if msg.Prompt != "build something cool" {
			t.Fatalf("Expected prompt 'build something cool', got %q", msg.Prompt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timed out waiting for prompt relay")
	}
}

func TestSendMessageFailsWhenDisconnected(t *testing.T) {
	p := startTestProvider(t)

	messages := []chat.Message{
		{Role: "user", Content: "hello"},
	}
	_, err := p.SendMessage(context.Background(), messages)
	if err == nil {
		t.Fatal("Expected error when no extension is connected")
	}
}

func TestSendMessageUsesLastMessage(t *testing.T) {
	p := startTestProvider(t)
	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond)

	received := make(chan BridgeMessage, 1)
	go func() {
		var msg BridgeMessage
		if err := websocket.JSON.Receive(ws, &msg); err != nil {
			return
		}
		received <- msg
	}()

	messages := []chat.Message{
		{Role: "user", Content: "first message"},
		{Role: "assistant", Content: "response"},
		{Role: "user", Content: "follow up question"},
	}
	_, err := p.SendMessage(context.Background(), messages)
	if err != nil {
		t.Fatalf("SendMessage failed: %v", err)
	}

	select {
	case msg := <-received:
		if msg.Prompt != "follow up question" {
			t.Fatalf("Expected last message 'follow up question', got %q", msg.Prompt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timed out")
	}
}

// -------------------------------------------------------------------
// Full round-trip test (send prompt → receive streaming response)
// -------------------------------------------------------------------

func TestFullRoundTrip(t *testing.T) {
	p := startTestProvider(t)
	ws := dialWS(t, p.Addr())
	time.Sleep(50 * time.Millisecond)

	// 1. Start listening for the prompt on the client side
	promptReceived := make(chan BridgeMessage, 1)
	go func() {
		var msg BridgeMessage
		if err := websocket.JSON.Receive(ws, &msg); err != nil {
			return
		}
		promptReceived <- msg
	}()

	// 2. Provider sends a message
	messages := []chat.Message{
		{Role: "user", Content: "ping"},
	}
	ch, err := p.SendMessage(context.Background(), messages)
	if err != nil {
		t.Fatalf("SendMessage failed: %v", err)
	}

	// 3. Verify client received the prompt
	select {
	case msg := <-promptReceived:
		if msg.Event != "send_prompt" || msg.Prompt != "ping" {
			t.Fatalf("Unexpected prompt message: %+v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timed out waiting for prompt")
	}

	// 4. Client (extension) streams back a response
	tokens := []string{"pong", " received", " successfully"}
	for _, tok := range tokens {
		reply := BridgeMessage{Event: "token_delta", Text: tok}
		if err := websocket.JSON.Send(ws, reply); err != nil {
			t.Fatalf("Client send failed: %v", err)
		}
	}
	done := BridgeMessage{Event: "done"}
	if err := websocket.JSON.Send(ws, done); err != nil {
		t.Fatalf("Client send done failed: %v", err)
	}

	// 5. Read all chunks from the streaming channel
	var fullResponse string
	for {
		select {
		case chunk := <-ch:
			if chunk.Done {
				goto verify
			}
			fullResponse += chunk.ContentDelta
		case <-time.After(2 * time.Second):
			t.Fatal("Timed out waiting for streaming response")
		}
	}

verify:
	expected := "pong received successfully"
	if fullResponse != expected {
		t.Fatalf("Expected %q, got %q", expected, fullResponse)
	}
}

// -------------------------------------------------------------------
// Edge case tests
// -------------------------------------------------------------------

func TestProviderName(t *testing.T) {
	p := startTestProvider(t)
	if p.Name() != "ChatGPT" {
		t.Fatalf("Expected 'ChatGPT', got %q", p.Name())
	}
}

func TestCloseProvider(t *testing.T) {
	p := newProvider("127.0.0.1:0")
	<-p.ready
	if p.listener == nil {
		t.Fatal("Server failed to start")
	}

	if err := p.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// After closing, health endpoint should fail
	resp, err := http.Get(fmt.Sprintf("http://%s/health", p.addr))
	if err == nil {
		resp.Body.Close()
		t.Fatal("Expected connection error after Close, but request succeeded")
	}
}
