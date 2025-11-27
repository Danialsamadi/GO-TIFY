package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/danielsamadi/gotify/internal/database"
	"github.com/danielsamadi/gotify/internal/models"
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("212")).
			MarginBottom(1)

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("99")).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(lipgloss.Color("240"))

	statLabelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			Width(20)

	statValueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("255")).
			Bold(true)

	successValueStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("42")).
				Bold(true)

	warningValueStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("214")).
				Bold(true)

	artistStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212"))

	countStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("63")).
			Padding(1, 2).
			MarginTop(1)
)

// RunStatsViewer shows an interactive stats viewer using huh forms
func RunStatsViewer(db *database.DB) error {
	// Get all channels
	channels, err := db.GetAllChannels()
	if err != nil {
		return fmt.Errorf("failed to get channels: %w", err)
	}

	if len(channels) == 0 {
		var ok bool = true
		noChannelsForm := huh.NewForm(
			huh.NewGroup(
				huh.NewNote().
					Title("No Channels Found").
					Description("Run 'gotify sync --channel <name>' to scrape a channel first."),
				huh.NewConfirm().
					Title("Continue").
					Affirmative("OK").
					Negative("Cancel").
					Value(&ok),
			),
		).WithTheme(huh.ThemeDracula())

		err := noChannelsForm.Run()
		if err != nil {
			return err
		}
		return nil
	}

	// Build channel options
	options := make([]huh.Option[int64], len(channels))
	for i, ch := range channels {
		label := ch.Title
		if ch.Username != "" {
			label = fmt.Sprintf("%s (@%s)", ch.Title, ch.Username)
		}
		options[i] = huh.NewOption(label, ch.ID)
	}

	var selectedChannelID int64

	// Channel selection form
	selectForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[int64]().
				Title("Select Channel").
				Description("Choose a channel to view statistics").
				Options(options...).
				Value(&selectedChannelID),
		),
	).WithTheme(huh.ThemeDracula())

	err = selectForm.Run()
	if err != nil {
		return err
	}

	// Get channel info
	var channel *models.ChannelInfo
	for _, ch := range channels {
		if ch.ID == selectedChannelID {
			channel = &ch
			break
		}
	}

	if channel == nil {
		return fmt.Errorf("channel not found")
	}

	// Get stats
	stats, err := db.GetChannelStats(selectedChannelID)
	if err != nil {
		return fmt.Errorf("failed to get stats: %w", err)
	}

	// Get playlist info
	playlist, _ := db.GetPlaylistByChannelID(selectedChannelID)

	// Get top artists
	topArtists, _ := db.GetTopArtists(selectedChannelID, 10)

	// Display stats
	displayStats(channel, stats, playlist, topArtists)

	// Show action menu
	var action string
	actionForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Actions").
				Options(
					huh.NewOption("View Another Channel", "another"),
					huh.NewOption("Return to Main Menu", "return"),
				).
				Value(&action),
		),
	).WithTheme(huh.ThemeDracula())

	err = actionForm.Run()
	if err != nil {
		return err
	}

	if action == "another" {
		return RunStatsViewer(db)
	}

	return nil
}

func displayStats(channel *models.ChannelInfo, stats models.ChannelStats, playlist *models.Playlist, topArtists []models.ArtistStats) {
	var b strings.Builder

	// Title
	b.WriteString(titleStyle.Render(fmt.Sprintf("Statistics for %s", channel.Title)))
	b.WriteString("\n\n")

	// Channel Info Section
	b.WriteString(headerStyle.Render("Channel Information"))
	b.WriteString("\n\n")
	b.WriteString(formatStat("Title", channel.Title))
	b.WriteString(formatStat("Username", "@"+channel.Username))
	b.WriteString(formatStat("Subscribers", fmt.Sprintf("%d", channel.Subscribers)))
	if channel.LastScrapedAt.Valid {
		b.WriteString(formatStat("Last Scraped", channel.LastScrapedAt.Time.Format("2006-01-02 15:04")))
	}
	b.WriteString("\n")

	// Track Stats Section
	b.WriteString(headerStyle.Render("Track Statistics"))
	b.WriteString("\n\n")
	b.WriteString(formatStat("Total Tracks", fmt.Sprintf("%d", stats.TotalTracks)))
	b.WriteString(formatStat("Unique Artists", fmt.Sprintf("%d", stats.UniqueArtists)))
	b.WriteString(formatStat("Total Duration", formatDuration(stats.TotalDuration)))
	b.WriteString(formatStat("Duplicates", warningValueStyle.Render(fmt.Sprintf("%d", stats.DuplicateCount))))

	// Spotify Match Stats
	if stats.TotalTracks > 0 {
		matchRate := float64(stats.TracksWithSpotify) / float64(stats.TotalTracks) * 100
		matchStr := fmt.Sprintf("%d / %d (%.1f%%)", stats.TracksWithSpotify, stats.TotalTracks, matchRate)
		b.WriteString(formatStatStyled("Spotify Matches", successValueStyle.Render(matchStr)))
	}
	b.WriteString("\n")

	// Playlist Info
	if playlist != nil {
		b.WriteString(headerStyle.Render("Spotify Playlist"))
		b.WriteString("\n\n")
		b.WriteString(formatStat("Playlist Name", playlist.PlaylistName))
		b.WriteString(formatStat("Playlist URL", fmt.Sprintf("https://open.spotify.com/playlist/%s", playlist.SpotifyPlaylistID)))
		b.WriteString(formatStat("Last Updated", playlist.LastUpdatedAt.Format("2006-01-02 15:04")))
		b.WriteString("\n")
	}

	// Top Artists
	if len(topArtists) > 0 {
		b.WriteString(headerStyle.Render("Top Artists"))
		b.WriteString("\n\n")
		for i, artist := range topArtists {
			rank := fmt.Sprintf("%2d.", i+1)
			name := artistStyle.Render(truncate(artist.Name, 30))
			count := countStyle.Render(fmt.Sprintf("(%d tracks, %s)", artist.TrackCount, formatDuration(artist.TotalDuration)))
			b.WriteString(fmt.Sprintf("  %s %s %s\n", rank, name, count))
		}
	}

	fmt.Println(boxStyle.Render(b.String()))
}

func formatStat(label, value string) string {
	return fmt.Sprintf("  %s %s\n", statLabelStyle.Render(label+":"), statValueStyle.Render(value))
}

func formatStatStyled(label, styledValue string) string {
	return fmt.Sprintf("  %s %s\n", statLabelStyle.Render(label+":"), styledValue)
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

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

