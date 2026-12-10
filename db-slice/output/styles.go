package output

import "charm.land/lipgloss/v2"

// Styles shared by the commands. They carry no colour until rendered, and the
// writer strips it when the destination is not a terminal.
var (
	Success = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	Error   = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
	Warning = lipgloss.NewStyle().Foreground(lipgloss.Color("11")).Bold(true)
	Info    = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	Dim     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	Bold    = lipgloss.NewStyle().Bold(true)
)

// Symbols used in progress lines.
var (
	Check = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Inline(true)
	Cross = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Inline(true)
)
