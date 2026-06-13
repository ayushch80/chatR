# chatR WebSocket Extension Bridge & Relay Protocol

This document describes the design, architecture, and WebSocket protocol used by `chatR` to bridge the terminal TUI with the ChatGPT web interface.

---

## Architecture Overview

Instead of directly querying OpenAI's private backend APIs (which are heavily protected by Cloudflare WAF, Turnstile challenges, and Proof-of-Work sentinel checks), `chatR` delegates session state, authentication, and request handling to your active browser tab via a local WebSocket bridge.

```mermaid
graph TD
    A[chatR CLI Terminal UI] <-->|Local WebSocket on port 3080| B[Browser Extension Relay]
    B <-->|DOM Input / Output Scraping| C[chatgpt.com Tab]
```

This approach allows `chatR` to work without storing credentials, managing API keys, or facing authentication blocks.

---

## WebSocket Native Bridge Relay Protocol

The CLI TUI acts as the WebSocket server (`127.0.0.1:3080/ws`) and the browser extension acts as the client.

### 1. Events Sent by CLI (Server) to Extension (Client)

#### `send_prompt`
Sent to trigger ChatGPT into submitting a prompt.
- **Payload**:
  ```json
  {
    "event": "send_prompt",
    "prompt": "The prompt contents here"
  }
  ```

---

### 2. Events Sent by Extension (Client) to CLI (Server)

#### `token_delta`
Dispatched in real-time as ChatGPT streams the response.
- **Payload**:
  ```json
  {
    "event": "token_delta",
    "text": " token delta string"
  }
  ```

#### `correction`
Dispatched when a structural update/mismatch is detected in the DOM rendering, or if a non-prefix change is made mid-stream.
- **Payload**:
  ```json
  {
    "event": "correction",
    "text": "The full corrected text so far"
  }
  ```

#### `done`
Dispatched when the message generation completes. It includes the final verified text.
- **Payload**:
  ```json
  {
    "event": "done",
    "text": "The final verified assistant response text"
  }
  ```

#### `error`
Dispatched when the extension encounters an error (e.g. prompt textbox or send button not found on the page).
- **Payload**:
  ```json
  {
    "event": "error",
    "message": "Error details here"
  }
  ```
