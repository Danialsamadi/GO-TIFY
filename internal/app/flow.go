package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/danielsamadi/playlistify/internal/database"
	"github.com/danielsamadi/playlistify/internal/spotify"
	"github.com/danielsamadi/playlistify/internal/telegram"
)

// Config holds application configuration
type Config struct {
	ChannelUsername     string
	SimilarityThreshold float64
	WorkerCount         int
	DBPath              string
}

// RunFlow executes the scrape and/or playlist creation flow
func RunFlow(ctx context.Context, cfg Config, logger telegram.Logger, authHandler telegram.AuthInputHandler, doScrape bool, doPlaylist bool) error {
	// --- Scrape Phase ---
	if doScrape {
		if logger != nil {
			logger.Log("Starting Telegram Scraper...", "info")
		}

		// Get Telegram credentials
		apiID, err := strconv.Atoi(os.Getenv("TELEGRAM_API_ID"))
		if err != nil {
			return fmt.Errorf("TELEGRAM_API_ID not set or invalid")
		}

		apiHash := os.Getenv("TELEGRAM_API_HASH")
		if apiHash == "" {
			return fmt.Errorf("TELEGRAM_API_HASH not set")
		}

		phone := os.Getenv("TELEGRAM_PHONE")
		if phone == "" {
			return fmt.Errorf("TELEGRAM_PHONE not set")
		}

		// Initialize database
		db, err := database.New(cfg.DBPath)
		if err != nil {
			return fmt.Errorf("failed to initialize database: %w", err)
		}

		// Create scraper
		scraper := telegram.NewScraper(apiID, apiHash, phone, db)

		// Set auth handler if provided
		if authHandler != nil {
			scraper.SetAuthHandler(authHandler)
		}

		scrapeCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()

		if err := scraper.ScrapeChannel(scrapeCtx, cfg.ChannelUsername, logger); err != nil {
			db.Close()
			return fmt.Errorf("scraping failed: %w", err)
		}

		db.Close() // Close DB connection from scraping

		if logger != nil {
			logger.Log("Scraping finished", "success")
		}
		time.Sleep(1 * time.Second)
	}

	// --- Playlist Phase ---
	if doPlaylist {
		if logger != nil {
			logger.Log("Starting Playlist Creation...", "info")
		}

		// Get Spotify credentials
		clientID := os.Getenv("SPOTIFY_CLIENT_ID")
		if clientID == "" {
			return fmt.Errorf("SPOTIFY_CLIENT_ID not set")
		}

		clientSecret := os.Getenv("SPOTIFY_CLIENT_SECRET")
		if clientSecret == "" {
			return fmt.Errorf("SPOTIFY_CLIENT_SECRET not set")
		}

		redirectURI := os.Getenv("SPOTIFY_REDIRECT_URI")
		if redirectURI == "" {
			redirectURI = "http://127.0.0.1:8080/callback"
		}

		// Initialize database (re-open)
		db, err := database.New(cfg.DBPath)
		if err != nil {
			return fmt.Errorf("failed to initialize database: %w", err)
		}
		defer db.Close()

		// Get channel from database
		channel, err := db.GetChannelByUsername(cfg.ChannelUsername)
		if err != nil {
			return fmt.Errorf("failed to get channel: %w", err)
		}
		if channel == nil {
			return fmt.Errorf("channel '%s' not found. Run 'scrape' first", cfg.ChannelUsername)
		}

		if logger != nil {
			logger.Log(fmt.Sprintf("Processing channel: %s", channel.Title), "info")
		}

		// Get tracks
		tracks, err := db.GetTracksWithoutSpotify(channel.ID)
		if err != nil {
			return fmt.Errorf("failed to get tracks: %w", err)
		}

		if logger != nil {
			logger.Log(fmt.Sprintf("Found %d tracks to search", len(tracks)), "info")
		}

		// Create Spotify client
		if logger != nil {
			logger.Log("Connecting to Spotify...", "info")
		}
		// Pass logger here!
		spotifyClient, err := spotify.NewClient(ctx, clientID, clientSecret, redirectURI, logger)
		if err != nil {
			return fmt.Errorf("failed to create Spotify client: %w", err)
		}

		// Get user ID
		userID, err := spotifyClient.GetUserID(ctx)
		if err != nil {
			return fmt.Errorf("failed to get user ID: %w", err)
		}

		if logger != nil {
			logger.Log(fmt.Sprintf("Logged in as: %s", userID), "success")
		}

		// Search for tracks
		config := spotify.SearchConfig{
			Threshold:  cfg.SimilarityThreshold,
			Workers:    cfg.WorkerCount,
			RateLimit:  100 * time.Millisecond,
			MaxRetries: 3,
		}

		// Get all tracks for playlist (including already matched ones)
		allTracks, err := db.GetTracksForPlaylist(channel.ID)
		if err != nil {
			return fmt.Errorf("failed to get all tracks: %w", err)
		}

		// Search new tracks
		if len(tracks) > 0 {
			if logger != nil {
				logger.Progress(0, "Starting search...")
			}

			uris, results, err := spotifyClient.SearchAndMatch(ctx, tracks, config, func(processed, total, found, notFound, errors int, currentTrack string) {
				if logger != nil {
					pct := float64(processed) / float64(total)

					// Truncate track name
					if len(currentTrack) > 30 {
						currentTrack = currentTrack[:27] + "..."
					}

					msg := fmt.Sprintf("Searching: %s", currentTrack)
					logger.Progress(pct, msg)
				}
			})

			if err != nil {
				return fmt.Errorf("failed to search tracks: %w", err)
			}

			if logger != nil {
				logger.Progress(1.0, "Search complete")
				logger.Log(fmt.Sprintf("Search complete! Found: %d, Missed: %d", len(uris), len(tracks)-len(uris)), "success")
			}

			// Update database with Spotify info
			for _, result := range results {
				if result.Found {
					err := db.UpdateTrackSpotifyInfo(result.Track.ID, result.SpotifyURI, result.SimilarityScore)
					if err != nil {
						if logger != nil {
							logger.Log(fmt.Sprintf("Failed to update track %d: %v", result.Track.ID, err), "error")
						}
					}
				}
			}

			// Refresh allTracks
			allTracks, err = db.GetTracksForPlaylist(channel.ID)
			if err != nil {
				return fmt.Errorf("failed to refresh tracks: %w", err)
			}
		} else {
			if logger != nil {
				logger.Log("No new tracks to search", "info")
			}
		}

		// Get all Spotify URIs
		var allURIs []string
		for _, t := range allTracks {
			if t.SpotifyURI.Valid && t.SpotifyURI.String != "" {
				allURIs = append(allURIs, t.SpotifyURI.String)
			}
		}

		if logger != nil {
			logger.Log(fmt.Sprintf("Total tracks for playlist: %d", len(allURIs)), "info")
		}

		// Check existing playlist
		existingPlaylist, err := db.GetPlaylistByChannelID(channel.ID)
		if err != nil {
			return fmt.Errorf("failed to check existing playlist: %w", err)
		}

		var existingPlaylistID string
		if existingPlaylist != nil {
			existingPlaylistID = existingPlaylist.SpotifyPlaylistID
		}

		// Create/update playlist
		playlistConfig := spotify.PlaylistConfig{
			Name:        fmt.Sprintf("🎵 %s", channel.Title),
			Description: fmt.Sprintf("Music from @%s | Created by Playlistify", cfg.ChannelUsername),
			Public:      true,
			ImagePath:   channel.ProfilePicturePath,
		}

		if logger != nil {
			logger.Log("Updating playlist...", "info")
		}

		playlistID, err := spotifyClient.CreateOrUpdatePlaylist(ctx, userID, existingPlaylistID, playlistConfig, allURIs)
		if err != nil {
			return fmt.Errorf("failed to create playlist: %w", err)
		}

		// Save record
		if existingPlaylist == nil {
			_, err = db.CreatePlaylistRecord(channel.ID, playlistID, playlistConfig.Name, playlistConfig.Description)
			if err != nil {
				if logger != nil {
					logger.Log(fmt.Sprintf("Warning: Could not save playlist record: %v", err), "error")
				}
			}
		} else {
			err = db.UpdatePlaylistTimestamp(playlistID)
			if err != nil {
				if logger != nil {
					logger.Log(fmt.Sprintf("Warning: Could not update playlist timestamp: %v", err), "error")
				}
			}
		}

		if logger != nil {
			logger.Log(fmt.Sprintf("Playlist URL: https://open.spotify.com/playlist/%s", playlistID), "success")
		}
	}

	return nil
}
