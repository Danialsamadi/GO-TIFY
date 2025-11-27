package models

import (
	"database/sql"
	"time"
)

// ChannelInfo represents Telegram channel metadata
type ChannelInfo struct {
	ID                 int64
	TelegramID         int64
	Username           string
	Title              string
	Description        string
	Subscribers        int
	ProfilePicturePath string
	LastScrapedAt      sql.NullTime
	CreatedAt          time.Time
}

// Track represents a music track scraped from Telegram
type Track struct {
	ID              int64
	ChannelID       int64
	MessageID       int64
	Artist          string
	Title           string
	FileName        string
	DurationSeconds int
	FileSizeMB      float64
	MimeType        string
	Caption         string
	Date            string
	SpotifyURI      sql.NullString
	SimilarityScore sql.NullFloat64
	IsDuplicate     bool
	CreatedAt       time.Time
}

// Playlist represents a Spotify playlist record
type Playlist struct {
	ID                int64
	ChannelID         int64
	SpotifyPlaylistID string
	PlaylistName      string
	Description       string
	CreatedAt         time.Time
	LastUpdatedAt     time.Time
}

// TrackDuplicate represents a duplicate track relationship
type TrackDuplicate struct {
	ID               int64
	OriginalTrackID  int64
	DuplicateTrackID int64
	SimilarityScore  float64
	CreatedAt        time.Time
}

// ChannelStats contains statistics for a channel
type ChannelStats struct {
	TotalTracks       int
	UniqueArtists     int
	TotalDuration     int // in seconds
	TracksWithSpotify int
	DuplicateCount    int
	LastScrapedAt     sql.NullTime
}

// ArtistStats contains statistics for an artist
type ArtistStats struct {
	Name          string
	TrackCount    int
	TotalDuration int // in seconds
}

// SearchResult represents the result of a Spotify search
type SearchResult struct {
	TrackID         int64
	SpotifyURI      string
	SimilarityScore float64
	Found           bool
	Error           error
}

// SpotifyTrackInfo contains simplified Spotify track information
type SpotifyTrackInfo struct {
	URI      string
	Name     string
	Artist   string
	Album    string
	Duration int
}

// JSONTrack represents a track in the musics.json format
type JSONTrack struct {
	Artist          string  `json:"artist"`
	Title           string  `json:"title"`
	FileName        string  `json:"file_name"`
	DurationSeconds int     `json:"duration_seconds"`
	FileSizeMB      float64 `json:"file_size_mb"`
	MimeType        string  `json:"mime_type"`
	MessageID       int64   `json:"message_id"`
	Date            string  `json:"date"`
	Caption         string  `json:"caption,omitempty"`
}

// Config holds all application configuration
type Config struct {
	// Telegram settings
	TelegramAPIID       int
	TelegramAPIHash     string
	TelegramPhone       string
	TelegramChannel     string
	
	// Spotify settings
	SpotifyClientID     string
	SpotifyClientSecret string
	SpotifyRedirectURI  string
	
	// Proxy settings
	HTTPProxy           string
	HTTPSProxy          string
	
	// App settings
	SimilarityThreshold float64
	WorkerCount         int
	DatabasePath        string
}

// DefaultConfig returns a Config with default values
func DefaultConfig() *Config {
	return &Config{
		SimilarityThreshold: 0.6,
		WorkerCount:         5,
		DatabasePath:        "data/playlistify.db",
		SpotifyRedirectURI:  "http://127.0.0.1:8080/callback",
	}
}

