package ui

import (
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

type MenuModel struct {
	List     list.Model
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
	l.SetShowHelp(false)

	return MenuModel{
		List: l,
	}
}

func (m MenuModel) Init() tea.Cmd {
	return nil
}

func (m MenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.List.SetWidth(msg.Width)
		m.List.SetHeight(msg.Height)
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.Quitting = true
			return m, tea.Quit
		case "enter":
			if i, ok := m.List.SelectedItem().(MenuItem); ok {
				m.Selected = i.id
				return m, nil // Parent model will handle the switch
			}
		}
	}

	var cmd tea.Cmd
	m.List, cmd = m.List.Update(msg)
	return m, cmd
}

func (m MenuModel) View() string {
	return m.List.View()
}

