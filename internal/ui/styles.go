package ui

import "github.com/charmbracelet/lipgloss"

// Theme colors
const (
	ColorLavender   = "#cba6f7"
	ColorBlue       = "#89b4fa"
	ColorGreen      = "#a6e3a1"
	ColorCyan       = "#89dceb"
	ColorYellow     = "#f9e2af"
	ColorRed        = "#f38ba8"
	ColorBaseText   = "#cdd6f4"
	ColorSubText    = "#a6adc8"
	ColorGray       = "#585b70"
	ColorDarkGray   = "#313244"
	ColorBackground = "#1e1e2e"
	ColorUserBg      = "#1b2a22"
	ColorAgentBg     = "#221b35"
)

// Styles bundles lipgloss styles for the UI components.
type Styles struct {
	// Header styles
	HeaderTitle  lipgloss.Style
	HeaderSession lipgloss.Style
	HeaderStatus lipgloss.Style
	HeaderSafetySafe     lipgloss.Style
	HeaderSafetyBalanced lipgloss.Style
	HeaderSafetyAuto     lipgloss.Style

	// Message styling
	UserPrefix     lipgloss.Style
	UserContent    lipgloss.Style
	AgentPrefix    lipgloss.Style
	AgentContent   lipgloss.Style
	SystemMessage  lipgloss.Style

	// Tool call rendering
	ToolBoxTitle      lipgloss.Style
	ToolCallBox       lipgloss.Style
	ToolResultBox     lipgloss.Style
	ToolSafetyWarning lipgloss.Style

	// Input and overall layout
	InputPrefix  lipgloss.Style
	InputFocused lipgloss.Style
	FooterHelp   lipgloss.Style

	// Error & Selection styling
	ErrorText                lipgloss.Style
	SelectedMessageBlock     lipgloss.Style
	SelectedBrowserHighlight lipgloss.Style
}

// DefaultStyles returns the default Lipgloss theme for chatR.
func DefaultStyles() Styles {
	return Styles{
		HeaderTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorLavender)).
			Padding(0, 1),

		HeaderSession: lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorBlue)).
			Padding(0, 1),

		HeaderStatus: lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorSubText)),

		HeaderSafetySafe: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorCyan)).
			Padding(0, 1),

		HeaderSafetyBalanced: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorYellow)).
			Padding(0, 1),

		HeaderSafetyAuto: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorRed)).
			Padding(0, 1),

		UserPrefix: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorGreen)),

		UserContent: lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorBaseText)).
			Background(lipgloss.Color(ColorUserBg)).
			Padding(0, 1),

		AgentPrefix: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorLavender)),

		AgentContent: lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorBaseText)).
			Background(lipgloss.Color(ColorAgentBg)).
			Padding(0, 1),

		SystemMessage: lipgloss.NewStyle().
			Italic(true).
			Foreground(lipgloss.Color(ColorGray)),

		ToolBoxTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorYellow)),

		ToolCallBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorYellow)).
			Padding(0, 1).
			Margin(0, 0, 1, 0),

		ToolResultBox: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(ColorGray)).
			Foreground(lipgloss.Color(ColorSubText)).
			Padding(0, 1).
			Margin(0, 0, 1, 0),

		ToolSafetyWarning: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorRed)).
			Padding(0, 1),

		InputPrefix: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorLavender)),

		InputFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ColorLavender)),

		FooterHelp: lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorGray)),

		ErrorText: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(ColorRed)),

		SelectedMessageBlock: lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(lipgloss.Color(ColorLavender)).
			Padding(0, 1),

		SelectedBrowserHighlight: lipgloss.NewStyle().
			Background(lipgloss.Color(ColorLavender)).
			Foreground(lipgloss.Color("#1e1e2e")),
	}
}
