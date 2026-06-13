// Standalone connectivity test for the chatR WebSocket server.
// Start chatR first, then run: go run cmd/wstest/main.go
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"golang.org/x/net/websocket"
)

func main() {
	addr := "127.0.0.1:3080"

	fmt.Println("=== chatR WebSocket Connectivity Test ===")
	fmt.Println()

	// Test 1: TCP port reachable
	fmt.Printf("[1/4] TCP dial to %s ... ", addr)
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		fmt.Println("\n  The chatR WebSocket server is NOT running.")
		fmt.Println("  Start chatR first, then re-run this test.")
		os.Exit(1)
	}
	conn.Close()
	fmt.Println("OK")

	// Test 2: HTTP health endpoint
	fmt.Printf("[2/4] HTTP GET /health ... ")
	resp, err := http.Get(fmt.Sprintf("http://%s/health", addr))
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		os.Exit(1)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "ok" {
		fmt.Printf("FAIL: status=%d body=%q\n", resp.StatusCode, body)
		os.Exit(1)
	}
	fmt.Println("OK")

	// Test 3: WebSocket connection with localhost origin
	fmt.Printf("[3/4] WebSocket connect (origin: http://localhost) ... ")
	ws, err := websocket.Dial(fmt.Sprintf("ws://%s/ws", addr), "", "http://localhost")
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		os.Exit(1)
	}
	ws.Close()
	fmt.Println("OK")

	// Test 4: WebSocket connection with moz-extension origin
	fmt.Printf("[4/4] WebSocket connect (origin: moz-extension://test) ... ")
	ws2, err := websocket.Dial(fmt.Sprintf("ws://%s/ws", addr), "", "moz-extension://test-uuid")
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
		fmt.Println("\n  Origin checking is still rejecting extension connections!")
		os.Exit(1)
	}
	ws2.Close()
	fmt.Println("OK")

	fmt.Println()
	fmt.Println("=== All connectivity tests passed! ===")
	fmt.Println()
	fmt.Println("The Go WebSocket server accepts ws:// connections from any origin.")
	fmt.Println()
	fmt.Println("If LibreWolf still shows 'wss://' in its error logs, the browser's")
	fmt.Println("HTTPS-Only mode is upgrading ws:// to wss:// BEFORE the request")
	fmt.Println("reaches the server. To fix this in LibreWolf:")
	fmt.Println("  1. Go to about:config")
	fmt.Println("  2. Set dom.security.https_only_mode.upgrade_local to false")
}
