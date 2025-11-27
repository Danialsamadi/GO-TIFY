package spotify

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // Register PNG decoder
	"os"
	"strings"

	"github.com/nfnt/resize"
	"github.com/zmb3/spotify/v2"
)

// PlaylistConfig holds configuration for playlist creation
type PlaylistConfig struct {
	Name        string
	Description string
	Public      bool
	ImagePath   string
}

// CreateOrUpdatePlaylist creates a new playlist or updates an existing one
func (c *Client) CreateOrUpdatePlaylist(ctx context.Context, userID string, existingPlaylistID string, config PlaylistConfig, trackURIs []string) (string, error) {
	var playlistID spotify.ID

	if existingPlaylistID != "" {
		// Use existing playlist
		playlistID = spotify.ID(existingPlaylistID)
		
		// Update playlist details
		err := c.ChangePlaylistName(ctx, playlistID, config.Name)
		if err != nil {
			return "", fmt.Errorf("could not update playlist name: %w", err)
		}

		err = c.ChangePlaylistDescription(ctx, playlistID, config.Description)
		if err != nil {
			return "", fmt.Errorf("could not update playlist description: %w", err)
		}
	} else {
		// Create new playlist
		playlist, err := c.CreatePlaylistForUser(ctx, userID, config.Name, config.Description, config.Public, false)
		if err != nil {
			return "", fmt.Errorf("failed to create playlist: %w", err)
		}

		playlistID = playlist.ID
	}

	// Upload cover image if provided
	if config.ImagePath != "" {
		// We ignore errors here as it's not critical
		_ = c.uploadPlaylistImage(ctx, playlistID, config.ImagePath)
	}

	// Add tracks to playlist
	if len(trackURIs) > 0 {
		if err := c.addTracksToPlaylist(ctx, playlistID, trackURIs); err != nil {
			return "", fmt.Errorf("failed to add tracks: %w", err)
		}
	}

	return string(playlistID), nil
}

// addTracksToPlaylist adds tracks to a playlist in batches
func (c *Client) addTracksToPlaylist(ctx context.Context, playlistID spotify.ID, trackURIs []string) error {
	// First, get current tracks to avoid duplicates
	existingURIs, err := c.getPlaylistTrackURIs(ctx, playlistID)
	if err != nil {
		return fmt.Errorf("failed to get existing tracks: %w", err)
	}

	// Create set of existing URIs
	existingSet := make(map[string]bool)
	for _, uri := range existingURIs {
		existingSet[uri] = true
	}

	// Filter out existing tracks
	var newURIs []string
	for _, uri := range trackURIs {
		if !existingSet[uri] {
			newURIs = append(newURIs, uri)
		}
	}

	if len(newURIs) == 0 {
		return nil
	}

	// Add tracks in batches of 100
	batchSize := 100
	for i := 0; i < len(newURIs); i += batchSize {
		end := i + batchSize
		if end > len(newURIs) {
			end = len(newURIs)
		}

		batch := newURIs[i:end]
		spotifyURIs := make([]spotify.ID, len(batch))
		for j, uri := range batch {
			// Extract track ID from URI (spotify:track:xxx)
			parts := strings.Split(uri, ":")
			if len(parts) == 3 {
				spotifyURIs[j] = spotify.ID(parts[2])
			} else {
				spotifyURIs[j] = spotify.ID(uri)
			}
		}

		_, err := c.AddTracksToPlaylist(ctx, playlistID, spotifyURIs...)
		if err != nil {
			return fmt.Errorf("failed to add batch: %w", err)
		}
	}

	return nil
}

// getPlaylistTrackURIs returns all track URIs in a playlist
func (c *Client) getPlaylistTrackURIs(ctx context.Context, playlistID spotify.ID) ([]string, error) {
	var uris []string

	// Paginate through all tracks
	offset := 0
	limit := 100

	for {
		tracks, err := c.GetPlaylistItems(ctx, playlistID, spotify.Offset(offset), spotify.Limit(limit))
		if err != nil {
			return nil, err
		}

		for _, item := range tracks.Items {
			if item.Track.Track != nil {
				uris = append(uris, string(item.Track.Track.URI))
			}
		}

		if len(tracks.Items) < limit {
			break
		}

		offset += limit
	}

	return uris, nil
}

// uploadPlaylistImage uploads a cover image to a playlist
func (c *Client) uploadPlaylistImage(ctx context.Context, playlistID spotify.ID, imagePath string) error {
	// Open image file
	file, err := os.Open(imagePath)
	if err != nil {
		return fmt.Errorf("failed to open image: %w", err)
	}
	defer file.Close()

	// Decode image
	img, _, err := image.Decode(file)
	if err != nil {
		return fmt.Errorf("failed to decode image: %w", err)
	}

	// Resize image (Spotify recommends 300x300, max 256KB)
	// We'll resize to 500x500 to be safe but good quality
	m := resize.Resize(500, 0, img, resize.Lanczos3)

	// Encode as JPEG into buffer
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, m, &jpeg.Options{Quality: 85})
	if err != nil {
		return fmt.Errorf("failed to encode jpeg: %w", err)
	}

	// Check size
	if buf.Len() > 256*1024 {
		// Try lower quality if still too big
		buf.Reset()
		err = jpeg.Encode(&buf, m, &jpeg.Options{Quality: 60})
		if err != nil {
			return fmt.Errorf("failed to re-encode jpeg: %w", err)
		}
	}

	if buf.Len() > 256*1024 {
		return fmt.Errorf("image too large even after compression: %d bytes", buf.Len())
	}

	// Encode to base64
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())

	// Upload image
	return c.SetPlaylistImage(ctx, playlistID, bytes.NewReader([]byte(encoded)))
}

// ReplacePlaylistTracks replaces all tracks in a playlist
func (c *Client) ReplacePlaylistTracks(ctx context.Context, playlistID spotify.ID, trackURIs []string) error {
	// Convert URIs to spotify.URI type
	uris := make([]spotify.URI, len(trackURIs))
	for i, uri := range trackURIs {
		uris[i] = spotify.URI(uri)
	}

	// Replace tracks in batches (Spotify only allows 100 at a time for replace)
	// First batch replaces, subsequent batches add
	if len(uris) > 0 {
		firstBatch := uris
		if len(firstBatch) > 100 {
			firstBatch = uris[:100]
		}

		_, err := c.Client.ReplacePlaylistItems(ctx, playlistID, firstBatch...)
		if err != nil {
			return fmt.Errorf("failed to replace tracks: %w", err)
		}

		// Add remaining tracks - convert URIs back to IDs for AddTracksToPlaylist
		for i := 100; i < len(uris); i += 100 {
			end := i + 100
			if end > len(uris) {
				end = len(uris)
			}

			batch := trackURIs[i:end]
			batchIDs := make([]spotify.ID, len(batch))
			for j, uri := range batch {
				parts := strings.Split(uri, ":")
				if len(parts) == 3 {
					batchIDs[j] = spotify.ID(parts[2])
				} else {
					batchIDs[j] = spotify.ID(uri)
				}
			}
			_, err := c.AddTracksToPlaylist(ctx, playlistID, batchIDs...)
			if err != nil {
				return fmt.Errorf("failed to add batch: %w", err)
			}
		}
	} else {
		// Clear playlist
		_, err := c.Client.ReplacePlaylistItems(ctx, playlistID)
		if err != nil {
			return fmt.Errorf("failed to clear playlist: %w", err)
		}
	}

	return nil
}

// GetPlaylistInfo returns information about a playlist
func (c *Client) GetPlaylistInfo(ctx context.Context, playlistID string) (*spotify.FullPlaylist, error) {
	return c.GetPlaylist(ctx, spotify.ID(playlistID))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
