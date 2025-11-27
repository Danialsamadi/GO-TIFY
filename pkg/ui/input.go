package ui

import (
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type InputKeyMap struct {
	Enter key.Binding
	Quit  key.Binding
}

func (k InputKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Enter, k.Quit}
}

func (k InputKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{{k.Enter, k.Quit}}
}

var inputKeys = InputKeyMap{
	Enter: key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "submit"),
	),
	Quit: key.NewBinding(
		key.WithKeys("esc", "ctrl+c"),
		key.WithHelp("esc", "quit"),
	),
}

type InputModel struct {
	TextInput textinput.Model
	Help      help.Model
	Keys      InputKeyMap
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

	h := help.New()
	h.Styles.ShortKey = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	h.Styles.ShortDesc = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	return InputModel{
		TextInput: ti,
		Help:      h,
		Keys:      inputKeys,
	}
}

func (m InputModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m InputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Help.Width = msg.Width
		
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.Keys.Enter):
			m.Done = true
			m.Value = m.TextInput.Value()
			return m, nil
		case key.Matches(msg, m.Keys.Quit):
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
	b += m.Help.View(m.Keys)
	
	return docStyle.Render(b)
}
