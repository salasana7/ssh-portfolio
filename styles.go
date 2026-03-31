package main

import "github.com/charmbracelet/lipgloss"

type appStyles struct {
	name   lipgloss.Style
	bio    lipgloss.Style
	accent lipgloss.Style
	link   lipgloss.Style
	hint   lipgloss.Style
}

func styles(width int) appStyles {
	return appStyles{
		name: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")),

		bio: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")),

		accent: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#E05050")),

		link: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#888888")),

		hint: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#444444")).
			Italic(true),
	}
}
