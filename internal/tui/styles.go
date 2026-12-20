package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorAccent   = lipgloss.Color("#00D7FF") // k9s cyan
	colorBrand    = lipgloss.Color("#FFA500") // k9s orange
	colorMuted    = lipgloss.Color("#7C8594")
	colorBorder   = lipgloss.Color("#3A4252")
	colorSurface  = lipgloss.Color("#1E2430")
	colorText     = lipgloss.Color("#E6EDF3")
	colorGreen    = lipgloss.Color("#3FB950")
	colorYellow   = lipgloss.Color("#D29922")
	colorRed      = lipgloss.Color("#F85149")
	colorSelectBg = lipgloss.Color("#005F87")
	colorSelectFg = lipgloss.Color("#FFFFFF")

	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorBrand)

	styleDemoBadge = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(colorYellow).
			Padding(0, 1)

	styleLabel = lipgloss.NewStyle().
			Foreground(colorBrand).
			Bold(true)

	styleValue = lipgloss.NewStyle().
			Foreground(colorText)

	styleMuted = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleKey = lipgloss.NewStyle().
			Foreground(colorAccent).
			Bold(true)

	styleTabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(colorAccent).
			Padding(0, 1)

	styleTabInactive = lipgloss.NewStyle().
				Foreground(colorMuted).
				Background(colorSurface).
				Padding(0, 1)

	styleFrame = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder)

	styleErrorBanner = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(colorRed).
				Padding(0, 1).
				Bold(true)

	stylePromptBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorAccent).
			Padding(0, 1)

	styleStatusBar = lipgloss.NewStyle().
			Foreground(colorMuted).
			Padding(0, 1)

	styleHelpBox = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colorAccent).
			Padding(1, 2)
)
