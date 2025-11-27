package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type FormField struct {
	Label string
	Key   string // The environment variable key (e.g. "SPOTIFY_CLIENT_ID")
	Input textinput.Model
}

type FormModel struct {
	Title      string
	Fields     []FormField
	FocusIndex int
	Done       bool
	Quitting   bool
	Values     map[string]string
}

func NewFormModel(title string, fields []FormField) FormModel {
	m := FormModel{
		Title:  title,
		Fields: fields,
		Values: make(map[string]string),
	}
	
	if len(m.Fields) > 0 {
		m.Fields[0].Input.Focus()
		m.FocusIndex = 0
	}
	
	return m
}

func (m FormModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m FormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.Quitting = true
			return m, nil // Return to parent (menu) instead of quitting app
			
		case "tab", "shift+tab", "enter", "up", "down":
			s := msg.String()

			// Did the user press enter on the last field?
			if s == "enter" && m.FocusIndex == len(m.Fields)-1 {
				m.Done = true
				// Collect values
				for _, f := range m.Fields {
					m.Values[f.Key] = f.Input.Value()
				}
				return m, nil
			}

			// Cycle indexes
			if s == "up" || s == "shift+tab" {
				m.FocusIndex--
			} else {
				m.FocusIndex++
			}

			if m.FocusIndex > len(m.Fields)-1 {
				m.FocusIndex = 0
			} else if m.FocusIndex < 0 {
				m.FocusIndex = len(m.Fields) - 1
			}

			cmds := make([]tea.Cmd, len(m.Fields))
			for i := 0; i <= len(m.Fields)-1; i++ {
				if i == m.FocusIndex {
					// Set focused state
					cmds[i] = m.Fields[i].Input.Focus()
					m.Fields[i].Input.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
					m.Fields[i].Input.TextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
				} else {
					// Remove focused state
					m.Fields[i].Input.Blur()
					m.Fields[i].Input.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
					m.Fields[i].Input.TextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
				}
			}

			return m, tea.Batch(cmds...)
		}
	}

	// Handle character input and blinking
	cmd := m.updateInputs(msg)

	return m, cmd
}

func (m *FormModel) updateInputs(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, len(m.Fields))

	// Only update the focused input
	for i := range m.Fields {
		m.Fields[i].Input, cmds[i] = m.Fields[i].Input.Update(msg)
	}

	return tea.Batch(cmds...)
}

func (m FormModel) View() string {
	var b strings.Builder

	// Title
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("63")).
		Padding(0, 1)
		
	b.WriteString(fmt.Sprintf("\n%s\n\n", titleStyle.Render(m.Title)))

	// Fields
	for i, f := range m.Fields {
		b.WriteString(fmt.Sprintf(
			"%s\n%s\n\n",
			lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(f.Label),
			f.Input.View(),
		))
		
		// Button mock for last item
		if i == len(m.Fields)-1 {
			btnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
			if m.FocusIndex == i {
				btnStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")) // Pinkish active
			}
			b.WriteString(btnStyle.Render("(Press Enter to Save)"))
		}
	}
	
	b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("\n\nEsc: Cancel"))

	return docStyle.Render(b.String())
}

