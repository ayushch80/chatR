# AGENTS.md — Guidelines for AI Agents Working on chatR

## File Size & Maintainability

- **If a file exceeds 1000 lines of code, split it into smaller, focused files when possible.**
  - Each file should have a clear, single responsibility.
  - Group related functions, types, and constants together.
  - Use descriptive filenames that reflect what the file contains (e.g., `autocomplete.go`, `keybindings.go`, `layout.go`).
  - Shared types and constants can live in a dedicated file (e.g., `types.go`, `constants.go`).
  - This keeps the codebase readable, reviewable, and maintainable as features grow.

## Project Structure

```
chatR/
├── cmd/chatr/          # CLI entrypoint
│   └── main.go
├── internal/
│   ├── chat/           # Session, settings, and data models
│   │   ├── providers/  # Extensible chat provider backends
│   │   │   ├── chatgpt/# ChatGPT provider folder
│   │   │   │   └── chatgpt.go
│   │   │   └── mock/   # Mock provider folder
│   │   │       └── mock.go
│   │   ├── parser.go   # XML tool call parsing functions
│   │   ├── provider.go # Provider interface and streaming types
│   │   ├── session.go
│   │   └── settings.go
│   └── ui/             # Terminal UI (Bubble Tea)
│       ├── autocomplete.go # Slash commands and completion options
│       ├── layout.go    # UI frame size calculations
│       ├── model.go     # Main model, Update loop, keybindings
│       ├── paste.go     # Large clipboard paste management
│       ├── styles.go    # Lipgloss color tokens and style definitions
│       ├── system_prompt.go # System prompt instructions constant
│       └── viewport.go  # Message rendering and viewport helpers
├── go.mod
├── go.sum
└── AGENTS.md           # This file
```

## Code Style

- Use Go conventions (`gofmt`, `go vet`).
- Keep functions short and focused.
- Preserve all existing comments and docstrings unrelated to your changes.
- When adding new features, consider whether they belong in an existing file or warrant a new one.
