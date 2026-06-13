package chat

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Settings represents the structure of user preferences stored on disk.
type Settings struct {
	SafetyMode string `json:"safety_mode"`
	Provider   string `json:"provider"`
}

// GetSettingsPath retrieves the absolute path to ~/.chatr/settings.json.
func GetSettingsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatr", "settings.json"), nil
}

// DefaultSettings returns the fallback settings when no configuration exists.
func DefaultSettings() *Settings {
	return &Settings{
		SafetyMode: string(SafetyBalanced),
		Provider:   "ChatGPT",
	}
}

// LoadSettings attempts to load the configuration from ~/.chatr/settings.json.
// If the file does not exist, it returns default settings.
func LoadSettings() (*Settings, error) {
	path, err := GetSettingsPath()
	if err != nil {
		return DefaultSettings(), err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return DefaultSettings(), nil
		}
		return DefaultSettings(), err
	}

	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return DefaultSettings(), err
	}

	// Sanity checking loaded values
	if s.SafetyMode == "" {
		s.SafetyMode = string(SafetyBalanced)
	}
	if s.Provider == "" {
		s.Provider = "ChatGPT"
	}

	return &s, nil
}

// SaveSettings writes the provided configuration to ~/.chatr/settings.json.
func SaveSettings(s *Settings) error {
	path, err := GetSettingsPath()
	if err != nil {
		return err
	}

	// Ensure ~/.chatr directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
