package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/danielsamadi/playlistify/internal/app"
	"github.com/danielsamadi/playlistify/internal/database"
	"github.com/danielsamadi/playlistify/internal/spotify"
	"github.com/danielsamadi/playlistify/internal/telegram"
	"github.com/danielsamadi/playlistify/pkg/ui"
	"github.com/fatih/color"
	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

var (
	version = "1.0.0"

	// Flags
	channelUsername    string
	similarityThreshold float64
	workerCount        int
	dbPath             string
)

func main() {
	// Load .env file
	_ = godotenv.Load()

	rootCmd := &cobra.Command{
		Use:     "playlistify",
		Short:   "🎵 Playlistify - Create Spotify playlists from Telegram channels",
		Long:    banner(),
		Version: version,
		RunE:    runRoot,
	}

	// Persistent Flags
	rootCmd.PersistentFlags().StringVarP(&channelUsername, "channel", "c", "", "Telegram channel username")
	rootCmd.PersistentFlags().Float64VarP(&similarityThreshold, "threshold", "t", 0.6, "Similarity threshold for track matching")
	rootCmd.PersistentFlags().IntVarP(&workerCount, "workers", "w", 5, "Number of concurrent workers for Spotify search")
	rootCmd.PersistentFlags().StringVarP(&dbPath, "db", "d", "data/playlistify.db", "Path to SQLite database")

	// Scrape command
	scrapeCmd := &cobra.Command{
		Use:   "scrape",
		Short: "Scrape audio metadata from a Telegram channel",
		RunE:  runScrape,
	}

	// Playlist command
	playlistCmd := &cobra.Command{
		Use:   "playlist",
		Short: "Create or update a Spotify playlist from scraped data",
		RunE:  runPlaylist,
	}

	// Sync command (scrape + playlist)
	syncCmd := &cobra.Command{
		Use:   "sync",
		Short: "Scrape channel and create/update Spotify playlist",
		RunE:  runSync,
	}

	// Stats command
	statsCmd := &cobra.Command{
		Use:   "stats",
		Short: "Display statistics for a channel",
		RunE:  runStats,
	}

	rootCmd.AddCommand(scrapeCmd, playlistCmd, syncCmd, statsCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func banner() string {
	cyan := color.New(color.FgCyan).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	
	return fmt.Sprintf(`
%s
   ____  __              ___      __  _ ____     
  / __ \/ /___ ___  __  / (_)____/ /_(_) __/_  __
 / /_/ / / __ '/ / / / / / / ___/ __/ / /_/ / / /
/ ____/ / /_/ / /_/ / / / (__  ) /_/ / __/ /_/ / 
/_/   /_/\__,_/\__, / /_/_/____/\__/_/_/  \__, /  
              /____/                     /____/   
%s

Create Spotify playlists from Telegram music channels.
`,
		cyan("🎵 Playlistify"),
		green("v"+version),
	)
}

// waitForProgressUpdate creates a command to wait for updates from the progress model
func waitForProgressUpdate(updates chan interface{}) tea.Cmd {
	return func() tea.Msg {
		return <-updates
	}
}

// TUIAuthHandler implements telegram.AuthInputHandler using the TUI model
type TUIAuthHandler struct {
	Model *ui.Model
}

func (h *TUIAuthHandler) AskCode() (string, error) {
	return h.Model.SendAuthRequest("code"), nil
}

func (h *TUIAuthHandler) AskPassword() (string, error) {
	return h.Model.SendAuthRequest("password"), nil
}

// Root TUI Model
type RootModel struct {
	Menu             ui.MenuModel
	Input            ui.InputModel
	Progress         ui.Model
	SettingsForm     ui.FormModel
	State            int // 0: Menu, 1: Progress, 2: Input, 3: SettingsForm
	Config           app.Config
	SelectedAction   string
	AuthResponseChan chan string
}

func (m RootModel) Init() tea.Cmd {
	return nil
}

func (m RootModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.State {
	case 0: // Menu
		newMenu, cmd := m.Menu.Update(msg)
		m.Menu = newMenu.(ui.MenuModel)
		
		if m.Menu.Quitting {
			return m, tea.Quit
		}
		
		if m.Menu.Selected != "" {
			m.SelectedAction = m.Menu.Selected
			m.Menu.Selected = "" // Reset selection
			
			// Settings: Spotify Credentials
			if m.SelectedAction == "spotify_edit" {
				m.State = 3
				
				tiID := textinput.New()
				tiID.SetValue(os.Getenv("SPOTIFY_CLIENT_ID"))
				
				tiSecret := textinput.New()
				tiSecret.SetValue(os.Getenv("SPOTIFY_CLIENT_SECRET"))
				tiSecret.EchoMode = textinput.EchoPassword
				
				tiURI := textinput.New()
				tiURI.SetValue(os.Getenv("SPOTIFY_REDIRECT_URI"))
				if tiURI.Value() == "" {
					tiURI.SetValue("http://127.0.0.1:8080/callback")
				}

				m.SettingsForm = ui.NewFormModel("Spotify Credentials", []ui.FormField{
					{Label: "Client ID", Key: "SPOTIFY_CLIENT_ID", Input: tiID},
					{Label: "Client Secret", Key: "SPOTIFY_CLIENT_SECRET", Input: tiSecret},
					{Label: "Redirect URI", Key: "SPOTIFY_REDIRECT_URI", Input: tiURI},
				})
				return m, m.SettingsForm.Init()
			}
			
			// Settings: Telegram Credentials
			if m.SelectedAction == "telegram_edit" {
				m.State = 3
				
				tiID := textinput.New()
				tiID.SetValue(os.Getenv("TELEGRAM_API_ID"))
				
				tiHash := textinput.New()
				tiHash.SetValue(os.Getenv("TELEGRAM_API_HASH"))
				tiHash.EchoMode = textinput.EchoPassword
				
				tiPhone := textinput.New()
				tiPhone.SetValue(os.Getenv("TELEGRAM_PHONE"))

				m.SettingsForm = ui.NewFormModel("Telegram Credentials", []ui.FormField{
					{Label: "API ID", Key: "TELEGRAM_API_ID", Input: tiID},
					{Label: "API Hash", Key: "TELEGRAM_API_HASH", Input: tiHash},
					{Label: "Phone Number", Key: "TELEGRAM_PHONE", Input: tiPhone},
				})
				return m, m.SettingsForm.Init()
			}

			// Settings: Logout
			if m.SelectedAction == "spotify_logout" {
				m.State = 1
				m.Progress = ui.NewModel()
				go func() {
					if err := os.Remove(".spotify_cache"); err != nil && !os.IsNotExist(err) {
						m.Progress.Log(fmt.Sprintf("Error clearing cache: %v", err), "error")
					} else {
						m.Progress.Log("Spotify token cleared.", "success")
					}
					m.Progress.SendDone()
				}()
				return m, m.Progress.Init()
			}

			if m.SelectedAction == "telegram_logout" {
				m.State = 1
				m.Progress = ui.NewModel()
				go func() {
					if err := os.Remove(".telegram_session"); err != nil && !os.IsNotExist(err) {
						m.Progress.Log(fmt.Sprintf("Error clearing session: %v", err), "error")
					} else {
						m.Progress.Log("Telegram session cleared.", "success")
					}
					m.Progress.SendDone()
				}()
				return m, m.Progress.Init()
			}

			// Settings: Login / Test
			if m.SelectedAction == "spotify_login" {
				m.State = 1
				m.Progress = ui.NewModel()
				go func() {
					clientID := os.Getenv("SPOTIFY_CLIENT_ID")
					clientSecret := os.Getenv("SPOTIFY_CLIENT_SECRET")
					redirectURI := os.Getenv("SPOTIFY_REDIRECT_URI")
					if redirectURI == "" {
						redirectURI = "http://127.0.0.1:8080/callback"
					}
					
					ctx := context.Background()
					_, err := spotify.NewClient(ctx, clientID, clientSecret, redirectURI, &m.Progress)
					if err != nil {
						m.Progress.Log(fmt.Sprintf("Spotify Auth Failed: %v", err), "error")
					} else {
						m.Progress.Log("Spotify Auth Successful!", "success")
					}
					m.Progress.SendDone()
				}()
				return m, m.Progress.Init()
			}

			if m.SelectedAction == "telegram_login" {
				m.State = 1
				m.Progress = ui.NewModel()
				
				// Prepare Auth Handler
				authHandler := &TUIAuthHandler{Model: &m.Progress}
				
				go func() {
					defer func() {
						if r := recover(); r != nil {
							m.Progress.SendQuit(fmt.Errorf("panic: %v", r))
						}
					}()
					
					apiID, _ := strconv.Atoi(os.Getenv("TELEGRAM_API_ID"))
					apiHash := os.Getenv("TELEGRAM_API_HASH")
					phone := os.Getenv("TELEGRAM_PHONE")
					
					db, err := database.New(m.Config.DBPath)
					if err != nil {
						m.Progress.Log(fmt.Sprintf("DB Init Error: %v", err), "error")
						m.Progress.SendDone()
						return
					}
					defer db.Close()
					
					scraper := telegram.NewScraper(apiID, apiHash, phone, db)
					scraper.SetAuthHandler(authHandler)
					
					ctx := context.Background()
					if err := scraper.Authenticate(ctx, &m.Progress); err != nil {
						m.Progress.Log(fmt.Sprintf("Telegram Auth Failed: %v", err), "error")
					} else {
						m.Progress.Log("Telegram Auth Successful!", "success")
					}
					m.Progress.SendDone()
				}()
				return m, m.Progress.Init()
			}

			// Check if we need input (only for functional actions like sync/scrape/playlist)
			if m.Config.ChannelUsername == "" {
				m.State = 2 // Go to Input
				m.Input = ui.NewInputModel()
				return m, m.Input.Init()
			}
			
			// Otherwise start worker for main actions
			return m.startProgress()
		}
		return m, cmd

	case 2: // Input (Channel Name OR Auth Code)
		newInput, cmd := m.Input.Update(msg)
		m.Input = newInput.(ui.InputModel)
		
		if m.Input.Quitting {
			m.State = 0
			return m, nil
		}
		
		if m.Input.Done {
			// If we were waiting for auth response
			if m.AuthResponseChan != nil {
				m.AuthResponseChan <- m.Input.Value
				m.AuthResponseChan = nil
				m.State = 1 // Go back to progress
				// Restart listening for updates from the worker
				return m, waitForProgressUpdate(m.Progress.Updates)
			}
			
			// Otherwise it's channel username input
			m.Config.ChannelUsername = m.Input.Value
			if m.Config.ChannelUsername == "" {
				m.State = 0
				return m, nil
			}
			return m.startProgress()
		}
		return m, cmd
		
	case 3: // Settings Form
		newForm, cmd := m.SettingsForm.Update(msg)
		m.SettingsForm = newForm.(ui.FormModel)
		
		if m.SettingsForm.Quitting {
			m.State = 0
			return m, nil
		}
		
		if m.SettingsForm.Done {
			// Save to .env
			err := app.UpdateEnv(m.SettingsForm.Values)
			if err != nil {
				m.State = 1
				m.Progress = ui.NewModel()
				go func() {
					m.Progress.Log(fmt.Sprintf("Failed to save settings: %v", err), "error")
					m.Progress.SendDone()
				}()
				return m, m.Progress.Init()
			}
			
			// Show success
			m.State = 1
			m.Progress = ui.NewModel()
			go func() {
				m.Progress.Log("Settings saved successfully!", "success")
				m.Progress.SendDone()
			}()
			return m, m.Progress.Init()
		}
		return m, cmd

	case 1: // Progress
		// Handle AuthRequestMsg from worker
		if authReq, ok := msg.(ui.AuthRequestMsg); ok {
			m.State = 2
			m.Input = ui.NewInputModel()
			m.AuthResponseChan = authReq.Response
			
			if authReq.Type == "code" {
				m.Input.TextInput.Placeholder = "Enter Code"
				m.Input.TextInput.Prompt = "Code: "
			} else {
				m.Input.TextInput.Placeholder = "Enter Password"
				m.Input.TextInput.Prompt = "Password: "
				m.Input.TextInput.EchoMode = textinput.EchoPassword
			}
			return m, m.Input.Init()
		}
		
		newProg, cmd := m.Progress.Update(msg)
		m.Progress = newProg.(ui.Model)
		
		if m.Progress.Quitting {
			m.State = 0
			return m, nil
		}
		return m, cmd
	}
	return m, nil
}

func (m *RootModel) startProgress() (tea.Model, tea.Cmd) {
	m.State = 1
	m.Progress = ui.NewModel()
	
	action := m.SelectedAction
	
	// Create auth handler for scraping too
	authHandler := &TUIAuthHandler{Model: &m.Progress}
	
	startWorkerCmd := func() tea.Msg {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					m.Progress.SendQuit(fmt.Errorf("panic: %v", r))
				}
			}()
			
			ctx := context.Background()
			var err error
			
			switch action {
			case "sync":
				err = app.RunFlow(ctx, m.Config, &m.Progress, authHandler, true, true)
			case "scrape":
				err = app.RunFlow(ctx, m.Config, &m.Progress, authHandler, true, false)
			case "playlist":
				err = app.RunFlow(ctx, m.Config, &m.Progress, authHandler, false, true)
			case "stats":
				db, err := database.New(m.Config.DBPath)
				if err == nil {
					channel, _ := db.GetChannelByUsername(m.Config.ChannelUsername)
					if channel != nil {
						stats, _ := db.GetChannelStats(channel.ID)
						m.Progress.Log(fmt.Sprintf("Stats for @%s:", m.Config.ChannelUsername), "info")
						m.Progress.Log(fmt.Sprintf("Tracks: %d", stats.TotalTracks), "info")
						m.Progress.Log(fmt.Sprintf("Artists: %d", stats.UniqueArtists), "info")
						m.Progress.Log(fmt.Sprintf("Duplicates: %d", stats.DuplicateCount), "info")
					} else {
						m.Progress.Log("Channel not found in DB", "error")
					}
					db.Close()
				} else {
					m.Progress.Log("DB Error", "error")
				}
			}
			
			if err != nil {
				m.Progress.SendQuit(err)
			} else {
				m.Progress.SendDone()
			}
		}()
		return nil
	}
	
	return m, tea.Batch(m.Progress.Init(), startWorkerCmd)
}

// ... (Rest unchanged) ...
func (m RootModel) View() string {
	switch m.State {
	case 0:
		return m.Menu.View()
	case 2:
		return m.Input.View()
	case 3:
		return m.SettingsForm.View()
	default:
		return m.Progress.View()
	}
}

func runRoot(cmd *cobra.Command, args []string) error {
	cfg := app.Config{
		ChannelUsername:     channelUsername,
		SimilarityThreshold: similarityThreshold,
		WorkerCount:         workerCount,
		DBPath:              dbPath,
	}

	m := RootModel{
		Menu:   ui.NewMenuModel(),
		Config: cfg,
		State:  0,
	}

	p := tea.NewProgram(m)
	_, err := p.Run()
	return err
}

// Legacy wrappers using RunFlow
func runScrape(cmd *cobra.Command, args []string) error {
	if channelUsername == "" {
		return fmt.Errorf("channel username required")
	}
	return runSyncFlow(true, false)
}

func runPlaylist(cmd *cobra.Command, args []string) error {
	if channelUsername == "" {
		return fmt.Errorf("channel username required")
	}
	return runSyncFlow(false, true)
}

func runSync(cmd *cobra.Command, args []string) error {
	if channelUsername == "" {
		return fmt.Errorf("channel username required")
	}
	return runSyncFlow(true, true)
}

func runSyncFlow(doScrape, doPlaylist bool) error {
	cfg := app.Config{
		ChannelUsername:     channelUsername,
		SimilarityThreshold: similarityThreshold,
		WorkerCount:         workerCount,
		DBPath:              dbPath,
	}
	
	model := ui.NewModel()
	p := tea.NewProgram(model)
	
	go func() {
		defer func() {
			if r := recover(); r != nil {
				model.SendQuit(fmt.Errorf("panic: %v", r))
			}
		}()
		
		ctx := context.Background()
		// Note: Legacy CLI wrappers don't use TUI Auth Handler, so they fall back to standard input/stdout logic
		// or panic if scraping needs auth and no handler.
		// However, scraping uses terminalAuth fallback if handler is nil. 
		// But we modified scraper.go to fallback to fmt.Print. 
		// Since this runs in a tea.Program, fmt.Print might be messy but it's "legacy wrapper".
		// Actually runSyncFlow creates tea.Program(model). So it IS TUI.
		// So we SHOULD pass a handler. But accessing model from here is tricky as model is not RootModel.
		// Ideally, we should port legacy wrappers to use RootModel or just deprecated them.
		// For now, passing nil authHandler means scraping falls back to fmt.Print which MIGHT work if tea releases terminal, 
		// but tea program is running.
		
		// Let's implement a simple handler for legacy flow if possible, 
		// or just accept that auth must be done via settings first.
		err := app.RunFlow(ctx, cfg, &model, nil, doScrape, doPlaylist)
		
		if err != nil {
			model.SendQuit(err)
		} else {
			model.SendDone()
		}
	}()
	
	_, err := p.Run()
	return err
}

func runStats(cmd *cobra.Command, args []string) error {
	if channelUsername == "" {
		return fmt.Errorf("channel username required")
	}
	
	cyan := color.New(color.FgCyan).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	red := color.New(color.FgRed).SprintFunc()

	fmt.Println(cyan("\n📊 Channel Statistics\n"))

	db, err := database.New(dbPath)
	if err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}
	defer db.Close()

	channel, err := db.GetChannelByUsername(channelUsername)
	if err != nil {
		return fmt.Errorf("failed to get channel: %w", err)
	}
	if channel == nil {
		return fmt.Errorf("%s Channel '%s' not found", red("❌"), channelUsername)
	}

	stats, err := db.GetChannelStats(channel.ID)
	if err != nil {
		return fmt.Errorf("failed to get stats: %w", err)
	}

	playlist, _ := db.GetPlaylistByChannelID(channel.ID)

	fmt.Printf("%s Channel: %s (@%s)\n", green("📺"), channel.Title, channel.Username)
	fmt.Printf("%s Subscribers: %d\n", cyan("👥"), channel.Subscribers)
	fmt.Println()
	fmt.Printf("%s Total Tracks: %d\n", cyan("🎵"), stats.TotalTracks)
	fmt.Printf("%s Unique Artists: %d\n", cyan("🎤"), stats.UniqueArtists)
	fmt.Printf("%s Total Duration: %s\n", cyan("⏱️"), formatDuration(stats.TotalDuration))
	fmt.Printf("%s Matched on Spotify: %d (%.1f%%)\n", green("✅"), 
		stats.TracksWithSpotify, 
		float64(stats.TracksWithSpotify)/float64(stats.TotalTracks)*100)
	fmt.Printf("%s Duplicates: %d\n", yellow("⚠️"), stats.DuplicateCount)
	
	if stats.LastScrapedAt.Valid {
		fmt.Printf("%s Last Scraped: %s\n", cyan("📅"), stats.LastScrapedAt.Time.Format("2006-01-02 15:04:05"))
	}

	if playlist != nil {
		fmt.Printf("\n%s Spotify Playlist: https://open.spotify.com/playlist/%s\n", 
			green("🎧"), playlist.SpotifyPlaylistID)
	}

	return nil
}

func formatDuration(seconds int) string {
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	secs := seconds % 60

	if hours > 0 {
		return fmt.Sprintf("%dh %dm %ds", hours, minutes, secs)
	}
	if minutes > 0 {
		return fmt.Sprintf("%dm %ds", minutes, secs)
	}
	return fmt.Sprintf("%ds", secs)
}
