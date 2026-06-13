# chatR

`chatR` is a powerful Go-based Terminal User Interface (TUI) client for ChatGPT that connects directly to your active browser tab via a WebSocket extension bridge. It supports rich message bubble styling, multi-line prompts, safety-controlled tool call execution, and interactive shell and file operations.

> [!WARNING]
> This project is 100% vibecoded, so it is expected to have bugs! Please use with care.

---

## Key Features

- **Rich Terminal UI**: Beautiful, styled viewport built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lipgloss](https://github.com/charmbracelet/lipgloss). Features dark-theme message bubbles, styled headers, and active state indicators.
- **WebSocket Extension Bridge**: Bridges the CLI directly to your browser's active ChatGPT tab securely, bypassing API key requirements and Cloudflare WAF issues.
- **Real-Time Message Alignment**: Automatically compares streamed text to final browser-rendered text, applying instant corrections for structural/formatting updates.
- **Integrated Tool Execution**:
  - `run-command`: Run shell commands on your local system with interactive terminal inputs (`Ctrl+T`) and process abort support (`Ctrl+C`).
  - `write-file`: Create and write contents directly to relative or absolute file paths (automatically creating parent directories).
  - `delete-file`: Remove files securely on the local system.
  - `help`: Retrieve detailed command specifications and guidelines.
- **Safety Modes**: Control tool execution with `/safety` toggle configurations (`safe`, `balanced`, or `auto` autonomous mode).
- **Textarea Input**: Multi-line input area supporting alt+enter for linebreaks and robust clipboard pasting.
- **Message Selection Mode**: Press `Ctrl+K` to select, highlight, and copy clean text bubbles (excluding XML execution tags) to the system clipboard.
- **Slash Commands**: Autocomplete-equipped slash commands sorted alphabetically for provider changing, safety configuration, title editing, and system prompt synchronization.

---

## Project Structure

```
chatR/
├── cmd/chatr/          # CLI entrypoint
│   └── main.go
├── extension/          # Browser extension bridge files
│   ├── background.js
│   ├── content.js
│   └── manifest.json
├── internal/
│   ├── chat/           # Data models, XML parser, and provider interfaces
│   │   ├── providers/  # Extended ChatGPT and mock backends
│   │   ├── parser.go
│   │   ├── provider.go
│   │   ├── session.go
│   │   └── settings.go
│   └── ui/             # Terminal layout, updates, styling, and viewport rendering
│       ├── autocomplete.go
│       ├── layout.go
│       ├── model.go
│       ├── paste.go
│       ├── styles.go
│       ├── system_prompt.go
│       └── viewport.go
├── go.mod
├── go.sum
└── README.md
```

---

## Getting Started

### 1. Build the Binary
Ensure you have Go installed (version 1.18+ recommended). Run the build command from the root folder:
```bash
go build -o chatr.exe ./cmd/chatr
```

### 2. Load the Browser Extension
The extension relays prompts and scrapes outputs from `chatgpt.com`.
1. Open your browser's extension management page:
   - **Chrome**: `chrome://extensions/`
   - **Firefox**: `about:debugging#/runtime/this-firefox`
2. Enable **Developer Mode**.
3. Load the extension:
   - **Chrome**: Click **Load unpacked** and select the `extension` folder.
   - **Firefox**: Click **Load Temporary Add-on** and select `extension/manifest.json`.

### 3. Open ChatGPT
Go to [https://chatgpt.com/](https://chatgpt.com/) and make sure you are logged in. The extension will automatically establish a connection with the local `chatR` bridge server.

### 4. Run chatR
Run the compiled executable to start the TUI:
```bash
./chatr.exe
```

---

## Using chatR

- **Normal Prompting**: Type your message and press `Enter` to submit. Press `Alt+Enter` to add a new line inside the prompt box.
- **Slash Commands**: Type `/` to show the autocomplete dropdown. Use arrow keys to select, and `Tab` to autocomplete:
  - `/auto`: Toggle safety mode to Auto (automatic approval of all tool execution commands).
  - `/help`: Show general help.
  - `/history`: Toggle the conversation session history sidebar.
  - `/provider [chatgpt|mock]`: Switch the backend provider.
  - `/safety [safe|balanced|auto]`: Set the tool safety level.
  - `/system-prompt`: Send instructions to the provider instructing it on the tool format and wait for `OK` verification.
  - `/title [new title]`: Rename the active chat session.
- **Copy Message**: Press `Ctrl+K` to enter selection mode. Navigate messages using `Up/Down` or `j/k`, and press `c` or `Enter` to copy the selected message's clean text content. Press `Esc` to return to typing.
- **Interactive Terminal**: When a command tool runs, press `Ctrl+T` to enter interactive terminal mode to send inputs (such as passwords or menu selections) directly to the process. Press `Esc` to return.
- **Expand Outputs**: Press `Ctrl+O` to toggle between compact collapsed command headers and fully expanded outputs in the history view.

---

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.