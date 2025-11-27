package ui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type InputModel struct {
	TextInput textinput.Model
	Done      bool
	Value     string
	Quitting  bool
}

func NewInputModel() InputModel {
	ti := textinput.New()
	ti.Placeholder = "Telegram Channel Username"
	ti.Focus()
	ti.CharLimit = 156
	ti.Width = 30
	ti.Prompt = "Channel: @"

	return InputModel{
		TextInput: ti,
	}
}

func (m InputModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m InputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEnter:
			m.Done = true
			m.Value = m.TextInput.Value()
			return m, nil
		case tea.KeyCtrlC, tea.KeyEsc:
			m.Quitting = true
			return m, tea.Quit
		}
	}

	var cmd tea.Cmd
	m.TextInput, cmd = m.TextInput.Update(msg)
	return m, cmd
}

func (m InputModel) View() string {
	var b string
	
	// Title
	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("63")).
		Padding(0, 1).
		Render("Enter Channel Username")
		
	b += "\n" + title + "\n\n"
	b += m.TextInput.View() + "\n\n"
	b += lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("Press Enter to continue, Esc to quit") + "\n"
	
	return docStyle.Render(b)
}

