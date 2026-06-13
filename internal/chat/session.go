package chat

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// SafetyMode defines the agent's autonomy and user-approval prompt settings.
type SafetyMode string

const (
	SafetySafe     SafetyMode = "Safe"     // Ask before every action
	SafetyBalanced SafetyMode = "Balanced" // Ask before dangerous actions
	SafetyAuto     SafetyMode = "Auto"     // Fully autonomous
)

// Next toggles safety modes in a loop.
func (s SafetyMode) Next() SafetyMode {
	switch s {
	case SafetySafe:
		return SafetyBalanced
	case SafetyBalanced:
		return SafetyAuto
	case SafetyAuto:
		return SafetySafe
	default:
		return SafetyBalanced
	}
}

// ToolCall represents a structured tool call parsed from an XML-like block.
type ToolCall struct {
	Name string
	Args map[string]string
	Body string
}

// Message represents a single chat entry.
type Message struct {
	Role      string    // "user", "assistant", "system", "tool"
	Content   string    // The text content of the message
	Timestamp time.Time
	ToolCall  *ToolCall // Populated if the message contains or represents a tool call
}

// Session represents an isolated chat conversation with ChatGPT.
type Session struct {
	ID        string
	Title     string
	Messages  []Message
	CreatedAt time.Time
	UpdatedAt time.Time
}

// GenerateSessionID creates a unique identifier for a chat session to avoid mixing with web chats.
func GenerateSessionID() string {
	b := make([]byte, 6)
	_, err := rand.Read(b)
	if err != nil {
		return fmt.Sprintf("chatr_chat_%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("chatr_chat_%s", hex.EncodeToString(b))
}

// NewSession instantiates a new chat session with a system message or a default layout.
func NewSession(title string) *Session {
	now := time.Now()
	return &Session{
		ID:        GenerateSessionID(),
		Title:     title,
		Messages:  []Message{},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// GetSessionsDir retrieves the absolute path to ~/.chatr/sessions.
func GetSessionsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatr", "sessions"), nil
}

// SaveSession writes the session data to ~/.chatr/sessions/<id>/session.json.
func SaveSession(s *Session) error {
	sessDir, err := GetSessionsDir()
	if err != nil {
		return err
	}

	dir := filepath.Join(sessDir, s.ID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, "session.json"), data, 0644)
}

// LoadAllSessions retrieves all stored sessions from disk and returns them sorted by UpdatedAt descending.
func LoadAllSessions() ([]*Session, error) {
	sessDir, err := GetSessionsDir()
	if err != nil {
		return nil, err
	}

	// Read dir contents
	entries, err := os.ReadDir(sessDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*Session{}, nil
		}
		return nil, err
	}

	var sessions []*Session
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		sessionFilePath := filepath.Join(sessDir, entry.Name(), "session.json")
		data, err := os.ReadFile(sessionFilePath)
		if err != nil {
			continue // Skip corrupted or missing session files
		}

		var s Session
		if err := json.Unmarshal(data, &s); err != nil {
			continue
		}
		sessions = append(sessions, &s)
	}

	// Sort sessions by UpdatedAt descending
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})

	return sessions, nil
}
