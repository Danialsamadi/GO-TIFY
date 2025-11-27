package ui

import (
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type MenuItem struct {
	title       string
	description string
	id          string
}

func (i MenuItem) Title() string       { return i.title }
func (i MenuItem) Description() string { return i.description }
func (i MenuItem) FilterValue() string { return i.title }

// KeyMap defines keybindings for the menu
type MenuKeyMap struct {
	Up    key.Binding
	Down  key.Binding
	Enter key.Binding
	Help  key.Binding
	Quit  key.Binding
}

// ShortHelp returns keybindings to be shown in the mini help view
func (k MenuKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Enter, k.Quit, k.Help}
}

// FullHelp returns keybindings for the expanded help view
func (k MenuKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Enter},
		{k.Quit, k.Help},
	}
}

var menuKeys = MenuKeyMap{
	Up: key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "move up"),
	),
	Down: key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "move down"),
	),
	Enter: key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "select"),
	),
	Help: key.NewBinding(
		key.WithKeys("?"),
		key.WithHelp("?", "toggle help"),
	),
	Quit: key.NewBinding(
		key.WithKeys("q", "ctrl+c"),
		key.WithHelp("q", "quit"),
	),
}

type MenuModel struct {
	List     list.Model
	Help     help.Model
	Keys     MenuKeyMap
	Selected string
	Quitting bool
}

func NewMenuModel() MenuModel {
	items := []list.Item{
		MenuItem{title: "Sync", description: "Scrape channel and update playlist", id: "sync"},
		MenuItem{title: "Scrape", description: "Only scrape Telegram channel", id: "scrape"},
		MenuItem{title: "Playlist", description: "Only update Spotify playlist", id: "playlist"},
		MenuItem{title: "Stats", description: "View channel statistics", id: "stats"},
	}

	delegate := list.NewDefaultDelegate()
	
	// Custom styles
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.Foreground(lipgloss.Color("63")).BorderForeground(lipgloss.Color("63"))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.Foreground(lipgloss.Color("247")).BorderForeground(lipgloss.Color("63"))

	l := list.New(items, delegate, 0, 0)
	l.Title = "🎵 Playlistify"
	l.Styles.Title = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Background(lipgloss.Color("63")).Padding(0, 1)
	l.SetShowHelp(false) // We use our own help
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false) // Disable filtering for simple menu

	h := help.New()
	h.Styles.ShortKey = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	h.Styles.ShortDesc = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	return MenuModel{
		List: l,
		Help: h,
		Keys: menuKeys,
	}
}

func (m MenuModel) Init() tea.Cmd {
	return nil
}

func (m MenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		h, v := docStyle.GetFrameSize()
		m.List.SetWidth(msg.Width - h)
		m.List.SetHeight(msg.Height - v - 3) // Leave room for help
		m.Help.Width = msg.Width - h
		return m, nil

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.Keys.Quit):
			m.Quitting = true
			return m, tea.Quit
		case key.Matches(msg, m.Keys.Help):
			m.Help.ShowAll = !m.Help.ShowAll
			m.List.SetHeight(m.List.Height() - 1) // Adjust if needed, but keeping simple for now
		case key.Matches(msg, m.Keys.Enter):
			if i, ok := m.List.SelectedItem().(MenuItem); ok {
				m.Selected = i.id
				return m, nil
			}
		}
	}

	var cmd tea.Cmd
	m.List, cmd = m.List.Update(msg)
	return m, cmd
}

func (m MenuModel) View() string {
	return docStyle.Render(
		m.List.View() + "\n" + m.Help.View(m.Keys),
	)
}
