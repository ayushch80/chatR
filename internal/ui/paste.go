package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// findInsertion finds the first contiguous substring inserted into oldStr to make newStr.
// It returns the inserted text and the start index in newStr.
func findInsertion(oldStr, newStr string) (string, int) {
	if len(newStr) <= len(oldStr) {
		return "", -1
	}
	prefixLen := 0
	for prefixLen < len(oldStr) && prefixLen < len(newStr) && oldStr[prefixLen] == newStr[prefixLen] {
		prefixLen++
	}
	suffixLen := 0
	for suffixLen < len(oldStr)-prefixLen && suffixLen < len(newStr)-prefixLen && oldStr[len(oldStr)-1-suffixLen] == newStr[len(newStr)-1-suffixLen] {
		suffixLen++
	}
	insertStart := prefixLen
	insertEnd := len(newStr) - suffixLen
	if insertEnd > insertStart {
		return newStr[insertStart:insertEnd], insertStart
	}
	return "", -1
}

// stylePlaceholders renders active placeholder text in blue in the value string.
func (m *Model) stylePlaceholders(val string) string {
	for ph := range m.activePlaceholders {
		if strings.Contains(val, ph) {
			styled := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorBlue)).Bold(true).Render(ph)
			val = strings.ReplaceAll(val, ph, styled)
		}
	}
	return val
}
