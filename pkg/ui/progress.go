package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	// Styles
	subtleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	infoStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("212")) // Pinkish
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("50")) // Greenish
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("196")) // Red
	
	// Layout
	docStyle = lipgloss.NewStyle().Margin(1, 2)
)

// Keys
type ProgressKeyMap struct {
	Quit key.Binding
}

func (k ProgressKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Quit}
}

func (k ProgressKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{{k.Quit}}
}

var progressKeys = ProgressKeyMap{
	Quit: key.NewBinding(
		key.WithKeys("q", "ctrl+c"),
		key.WithHelp("q", "quit"),
	),
}

// Messages
type ProgressMsg struct {
	Percentage float64
	Message    string
}

type LogMsg struct {
	Message string
	Type    string // "info", "success", "error"
}

type QuitMsg struct{
	Err error
}

type DoneMsg struct{}

type Model struct {
	spinner  spinner.Model
	progress progress.Model
	help     help.Model
	keys     ProgressKeyMap
	
	// State
	percent    float64
	message    string
	logs       []string
	err        error
	Quitting   bool 
	done       bool
	
	// External channel to receive updates
	Updates chan interface{}
}

func NewModel() Model {
	p := progress.New(
		progress.WithDefaultGradient(),
		progress.WithWidth(40),
		progress.WithoutPercentage(),
	)
	
	s := spinner.New()
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("63"))
	s.Spinner = spinner.Dot
	
	h := help.New()
	h.Styles.ShortKey = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	h.Styles.ShortDesc = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	return Model{
		spinner:  s,
		progress: p,
		help:     h,
		keys:     progressKeys,
		Updates:  make(chan interface{}),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		waitForUpdate(m.Updates),
	)
}

func waitForUpdate(updates chan interface{}) tea.Cmd {
	return func() tea.Msg {
		return <-updates
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.help.Width = msg.Width
		
	case tea.KeyMsg:
		if key.Matches(msg, m.keys.Quit) {
			m.Quitting = true
			return m, tea.Quit
		}
		
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case progress.FrameMsg:
		newModel, cmd := m.progress.Update(msg)
		if newModel, ok := newModel.(progress.Model); ok {
			m.progress = newModel
		}
		return m, cmd
		
	case ProgressMsg:
		var cmds []tea.Cmd
		m.percent = msg.Percentage
		m.message = msg.Message
		
		if msg.Percentage >= 1.0 {
			cmd := m.progress.SetPercent(1.0)
			cmds = append(cmds, cmd)
		} else {
			cmd := m.progress.SetPercent(msg.Percentage)
			cmds = append(cmds, cmd)
		}
		
		cmds = append(cmds, waitForUpdate(m.Updates))
		return m, tea.Batch(cmds...)
		
	case LogMsg:
		prefix := "•"
		style := subtleStyle
		
		switch msg.Type {
		case "success":
			prefix = "✓"
			style = successStyle
		case "error":
			prefix = "✗"
			style = errorStyle
		case "info":
			prefix = "ℹ"
			style = infoStyle
		}
		
		logLine := fmt.Sprintf("%s %s", style.Render(prefix), msg.Message)
		m.logs = append(m.logs, logLine)
		
		if len(m.logs) > 10 {
			m.logs = m.logs[len(m.logs)-10:]
		}
		
		return m, waitForUpdate(m.Updates)
		
	case DoneMsg:
		m.done = true
		m.message = "Done! Press 'q' to quit."
		// Update help text for quit if needed, but 'q' is already quit
		return m, nil
		
	case QuitMsg:
		m.Quitting = true
		m.err = msg.Err
		return m, tea.Quit
	}
	
	return m, nil
}

func (m Model) View() string {
	if m.err != nil {
		return fmt.Sprintf("\n%s %s\n\n", errorStyle.Render("ERROR:"), m.err.Error())
	}
	
	if m.Quitting {
		return "\n"
	}
	
	var b strings.Builder
	
	// Title / Header
	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("63")).
		Padding(0, 1).
		Render("Playlistify")
		
	b.WriteString(fmt.Sprintf("\n%s\n\n", title))
	
	// Logs area
	for _, log := range m.logs {
		b.WriteString("  " + log + "\n")
	}
	b.WriteString("\n")
	
	// Status line
	status := m.message
	if !m.done {
		status = fmt.Sprintf("%s %s", m.spinner.View(), m.message)
	} else {
		status = successStyle.Render("✨ " + m.message)
	}
	b.WriteString(fmt.Sprintf("  %s\n", status))
	
	// Progress bar
	b.WriteString("  " + m.progress.View() + "\n\n")
	
	// Help
	b.WriteString("  " + m.help.View(m.keys))
	
	return docStyle.Render(b.String())
}

// Helper methods to send updates

func (m *Model) SendProgress(percent float64, message string) {
	m.Updates <- ProgressMsg{
		Percentage: percent,
		Message:    message,
	}
}

func (m *Model) SendLog(message string, msgType string) {
	m.Updates <- LogMsg{
		Message: message,
		Type:    msgType,
	}
}

func (m *Model) SendQuit(err error) {
	m.Updates <- QuitMsg{Err: err}
}

func (m *Model) SendDone() {
	m.Updates <- DoneMsg{}
}

// Implement Logger interface
func (m *Model) Log(msg string, type_ string) {
	m.SendLog(msg, type_)
}

func (m *Model) Progress(percent float64, msg string) {
	m.SendProgress(percent, msg)
}
