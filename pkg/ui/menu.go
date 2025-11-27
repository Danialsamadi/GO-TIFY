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
	Back  key.Binding
}

// ShortHelp returns keybindings to be shown in the mini help view
func (k MenuKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Enter, k.Back, k.Quit, k.Help}
}

// FullHelp returns keybindings for the expanded help view
func (k MenuKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Enter},
		{k.Back, k.Quit, k.Help},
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
	Back: key.NewBinding(
		key.WithKeys("esc", "backspace"),
		key.WithHelp("esc", "back"),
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

const (
	MenuMain = iota
	MenuSettings
	MenuSettingsSpotify
	MenuSettingsTelegram
)

type MenuModel struct {
	List       list.Model
	Help       help.Model
	Keys       MenuKeyMap
	Selected   string
	Quitting   bool
	menuState  int
	width      int
	height     int
}

func NewMenuModel() MenuModel {
	// Main Menu Items
	items := []list.Item{
		MenuItem{title: "Sync", description: "Scrape channel and update playlist", id: "sync"},
		MenuItem{title: "Scrape", description: "Only scrape Telegram channel", id: "scrape"},
		MenuItem{title: "Playlist", description: "Only update Spotify playlist", id: "playlist"},
		MenuItem{title: "Stats", description: "View channel statistics", id: "stats"},
		MenuItem{title: "Settings", description: "Configure application", id: "settings"},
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
	l.SetFilteringEnabled(false) 

	h := help.New()
	h.Styles.ShortKey = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	h.Styles.ShortDesc = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	return MenuModel{
		List:      l,
		Help:      h,
		Keys:      menuKeys,
		menuState: MenuMain,
	}
}

func (m MenuModel) Init() tea.Cmd {
	return nil
}

func (m MenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		h, v := docStyle.GetFrameSize()
		m.List.SetWidth(msg.Width - h)
		m.List.SetHeight(msg.Height - v - 3)
		m.Help.Width = msg.Width - h
		return m, nil

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.Keys.Quit):
			m.Quitting = true
			return m, tea.Quit
			
		case key.Matches(msg, m.Keys.Back):
			if m.menuState == MenuSettings {
				m.setMainMenu()
				return m, nil
			} else if m.menuState == MenuSettingsSpotify || m.menuState == MenuSettingsTelegram {
				m.setSettingsMenu()
				return m, nil
			}
			
		case key.Matches(msg, m.Keys.Help):
			m.Help.ShowAll = !m.Help.ShowAll
			
		case key.Matches(msg, m.Keys.Enter):
			if i, ok := m.List.SelectedItem().(MenuItem); ok {
				if m.menuState == MenuMain {
					if i.id == "settings" {
						m.setSettingsMenu()
						return m, nil
					}
					// Return selection to parent
					m.Selected = i.id
					return m, nil
				} else if m.menuState == MenuSettings {
					if i.id == "back" {
						m.setMainMenu()
						return m, nil
					}
					if i.id == "settings_spotify" {
						m.setSpotifySettingsMenu()
						return m, nil
					}
					if i.id == "settings_telegram" {
						m.setTelegramSettingsMenu()
						return m, nil
					}
					// Should not happen
					m.Selected = i.id
					return m, nil
				} else if m.menuState == MenuSettingsSpotify || m.menuState == MenuSettingsTelegram {
					if i.id == "back" {
						m.setSettingsMenu()
						return m, nil
					}
					m.Selected = i.id
					return m, nil
				}
			}
		}
	}

	var cmd tea.Cmd
	m.List, cmd = m.List.Update(msg)
	return m, cmd
}

func (m *MenuModel) setMainMenu() {
	items := []list.Item{
		MenuItem{title: "Sync", description: "Scrape channel and update playlist", id: "sync"},
		MenuItem{title: "Scrape", description: "Only scrape Telegram channel", id: "scrape"},
		MenuItem{title: "Playlist", description: "Only update Spotify playlist", id: "playlist"},
		MenuItem{title: "Stats", description: "View channel statistics", id: "stats"},
		MenuItem{title: "Settings", description: "Configure application", id: "settings"},
	}
	m.List.SetItems(items)
	m.List.Title = "🎵 Playlistify"
	m.menuState = MenuMain
	m.List.ResetSelected()
}

func (m *MenuModel) setSettingsMenu() {
	items := []list.Item{
		MenuItem{title: "Spotify", description: "Configure Spotify credentials", id: "settings_spotify"},
		MenuItem{title: "Telegram", description: "Configure Telegram credentials", id: "settings_telegram"},
		MenuItem{title: "Return", description: "Go back to main menu", id: "back"},
	}
	m.List.SetItems(items)
	m.List.Title = "⚙️ Settings"
	m.menuState = MenuSettings
	m.List.ResetSelected()
}

func (m *MenuModel) setSpotifySettingsMenu() {
	items := []list.Item{
		MenuItem{title: "Edit Credentials", description: "Set Client ID and Secret", id: "spotify_edit"},
		MenuItem{title: "Login / Test", description: "Authenticate and test connection", id: "spotify_login"},
		MenuItem{title: "Logout", description: "Clear cached token", id: "spotify_logout"},
		MenuItem{title: "Return", description: "Go back", id: "back"},
	}
	m.List.SetItems(items)
	m.List.Title = "🟢 Spotify Settings"
	m.menuState = MenuSettingsSpotify
	m.List.ResetSelected()
}

func (m *MenuModel) setTelegramSettingsMenu() {
	items := []list.Item{
		MenuItem{title: "Edit Credentials", description: "Set API ID, Hash, Phone", id: "telegram_edit"},
		MenuItem{title: "Login / Test", description: "Authenticate and test connection", id: "telegram_login"},
		MenuItem{title: "Logout", description: "Clear session file", id: "telegram_logout"},
		MenuItem{title: "Return", description: "Go back", id: "back"},
	}
	m.List.SetItems(items)
	m.List.Title = "🔵 Telegram Settings"
	m.menuState = MenuSettingsTelegram
	m.List.ResetSelected()
}

func (m MenuModel) View() string {
	return docStyle.Render(
		m.List.View() + "\n" + m.Help.View(m.Keys),
	)
}
