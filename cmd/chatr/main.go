package main

import (
	"fmt"
	"os"
	"path/filepath"

	"chatR/internal/ui"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	// Simple command line argument check for future scalability
	if len(os.Args) > 1 {
		arg := os.Args[1]
		switch arg {
		case "help", "-h", "--help":
			printHelp()
			return
		case "version", "-v", "--version":
			fmt.Println("chatR version 0.1.0-alpha")
			return
		case "--dangerously-master-cleanup":
			cleanupSettingsAndSessions()
			return
		}
	}

	// Start the interactive terminal UI
	// tea.WithAltScreen() starts the app in a full screen alternate buffer
	p := tea.NewProgram(ui.NewModel(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running chatR: %v\n", err)
		os.Exit(1)
	}
}

func cleanupSettingsAndSessions() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting home directory: %v\n", err)
		return
	}
	chatrDir := filepath.Join(home, ".chatr")

	if _, err := os.Stat(chatrDir); os.IsNotExist(err) {
		fmt.Println("No chatR settings or session directories found (already clean).")
		return
	}

	fmt.Println("Cleaning up ~/.chatr/ configuration and sessions...")
	err = os.RemoveAll(chatrDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error cleaning up directory: %v\n", err)
		return
	}
	fmt.Println("Successfully cleaned up all settings and session logs.")
}

func printHelp() {
	fmt.Println(`chatR - Terminal-based AI agent using web browser sessions

Usage:
  chatr [command]

Commands:
  (no command)                  Starts the interactive chat session
  version, -v                   Print the version number
  help, -h                      Show this help message
  --dangerously-master-cleanup  Deletes ~/.chatr/ containing settings & history

Keybindings in Chat:
  Ctrl+C                        Exit chatR (requires double press)
  Ctrl+N                        Start a new, isolated chat session
  Ctrl+S                        Toggle safety mode (Safe / Balanced / Auto)
  Ctrl+H                        Toggle chat history and session switcher
  Ctrl+K                        Toggle message selection/copy mode`)
}
