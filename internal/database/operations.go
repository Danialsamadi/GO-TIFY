package database

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/danielsamadi/gotify/internal/models"
	"github.com/danielsamadi/gotify/pkg/similarity"
)

// GetOrCreateChannel gets an existing channel or creates a new one
func (db *DB) GetOrCreateChannel(info models.ChannelInfo) (int64, error) {
	// Try to get existing channel
	var id int64
	err := db.QueryRow(
		"SELECT id FROM channels WHERE telegram_id = ? OR username = ?",
		info.TelegramID, info.Username,
	).Scan(&id)

	if err == nil {
		// Update existing channel
		_, updateErr := db.Exec(`
			UPDATE channels 
			SET title = ?, description = ?, subscribers = ?, profile_picture_path = ?
			WHERE id = ?`,
			info.Title, info.Description, info.Subscribers, info.ProfilePicturePath, id,
		)
		if updateErr != nil {
			return 0, fmt.Errorf("failed to update channel: %w", updateErr)
		}
		return id, nil
	}

	if err != sql.ErrNoRows {
		return 0, fmt.Errorf("failed to query channel: %w", err)
	}

	// Create new channel
	result, err := db.Exec(`
		INSERT INTO channels (telegram_id, username, title, description, subscribers, profile_picture_path)
		VALUES (?, ?, ?, ?, ?, ?)`,
		info.TelegramID, info.Username, info.Title, info.Description, info.Subscribers, info.ProfilePicturePath,
	)
	if err != nil {
		return 0, fmt.Errorf("failed to insert channel: %w", err)
	}

	return result.LastInsertId()
}

// GetLastMessageID returns the last processed message ID for a channel
func (db *DB) GetLastMessageID(channelID int64) (int64, error) {
	var messageID sql.NullInt64
	err := db.QueryRow(
		"SELECT MAX(message_id) FROM music_tracks WHERE channel_id = ?",
		channelID,
	).Scan(&messageID)

	if err != nil {
		return 0, fmt.Errorf("failed to get last message ID: %w", err)
	}

	if !messageID.Valid {
		return 0, nil
	}

	return messageID.Int64, nil
}

// InsertMusicTracks inserts multiple tracks, skipping duplicates
func (db *DB) InsertMusicTracks(channelID int64, tracks []models.Track) (int, error) {
	if len(tracks) == 0 {
		return 0, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT OR IGNORE INTO music_tracks 
		(channel_id, message_id, artist, title, file_name, duration_seconds, file_size_mb, mime_type, caption, date)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return 0, fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	inserted := 0
	for _, track := range tracks {
		result, err := stmt.Exec(
			channelID, track.MessageID, track.Artist, track.Title, track.FileName,
			track.DurationSeconds, track.FileSizeMB, track.MimeType, track.Caption, track.Date,
		)
		if err != nil {
			return inserted, fmt.Errorf("failed to insert track: %w", err)
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected > 0 {
			inserted++
		}
	}

	// Update last scraped timestamp
	_, err = tx.Exec(
		"UPDATE channels SET last_scraped_at = ? WHERE id = ?",
		time.Now(), channelID,
	)
	if err != nil {
		return 0, fmt.Errorf("failed to update channel timestamp: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return inserted, nil
}

// GetTracksForPlaylist returns all non-duplicate tracks for playlist creation
func (db *DB) GetTracksForPlaylist(channelID int64) ([]models.Track, error) {
	rows, err := db.Query(`
		SELECT id, channel_id, message_id, artist, title, file_name, 
		       duration_seconds, file_size_mb, mime_type, caption, date,
		       spotify_uri, similarity_score, is_duplicate, created_at
		FROM music_tracks 
		WHERE channel_id = ? AND is_duplicate = FALSE
		ORDER BY message_id ASC`,
		channelID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks: %w", err)
	}
	defer rows.Close()

	var tracks []models.Track
	for rows.Next() {
		var t models.Track
		err := rows.Scan(
			&t.ID, &t.ChannelID, &t.MessageID, &t.Artist, &t.Title, &t.FileName,
			&t.DurationSeconds, &t.FileSizeMB, &t.MimeType, &t.Caption, &t.Date,
			&t.SpotifyURI, &t.SimilarityScore, &t.IsDuplicate, &t.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan track: %w", err)
		}
		tracks = append(tracks, t)
	}

	return tracks, rows.Err()
}

// GetAllTracks returns all tracks for a channel (including duplicates)
func (db *DB) GetAllTracks(channelID int64) ([]models.Track, error) {
	rows, err := db.Query(`
		SELECT id, channel_id, message_id, artist, title, file_name, 
		       duration_seconds, file_size_mb, mime_type, caption, date,
		       spotify_uri, similarity_score, is_duplicate, created_at
		FROM music_tracks 
		WHERE channel_id = ?
		ORDER BY message_id ASC`,
		channelID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks: %w", err)
	}
	defer rows.Close()

	var tracks []models.Track
	for rows.Next() {
		var t models.Track
		err := rows.Scan(
			&t.ID, &t.ChannelID, &t.MessageID, &t.Artist, &t.Title, &t.FileName,
			&t.DurationSeconds, &t.FileSizeMB, &t.MimeType, &t.Caption, &t.Date,
			&t.SpotifyURI, &t.SimilarityScore, &t.IsDuplicate, &t.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan track: %w", err)
		}
		tracks = append(tracks, t)
	}

	return tracks, rows.Err()
}

// DetectDuplicates finds and marks duplicate tracks based on similarity threshold
func (db *DB) DetectDuplicates(channelID int64, threshold float64) (int, error) {
	tracks, err := db.GetAllTracks(channelID)
	if err != nil {
		return 0, err
	}

	// Track which tracks are duplicates
	duplicates := make(map[int64]int64) // duplicate -> original

	for i := 0; i < len(tracks); i++ {
		if _, isDup := duplicates[tracks[i].ID]; isDup {
			continue
		}

		for j := i + 1; j < len(tracks); j++ {
			if _, isDup := duplicates[tracks[j].ID]; isDup {
				continue
			}

			// Compare artist + title
			s1 := strings.ToLower(tracks[i].Artist + " " + tracks[i].Title)
			s2 := strings.ToLower(tracks[j].Artist + " " + tracks[j].Title)

			score := similarity.Calculate(s1, s2)
			if score >= threshold {
				duplicates[tracks[j].ID] = tracks[i].ID
			}
		}
	}

	if len(duplicates) == 0 {
		return 0, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Mark duplicates
	updateStmt, err := tx.Prepare("UPDATE music_tracks SET is_duplicate = TRUE WHERE id = ?")
	if err != nil {
		return 0, err
	}
	defer updateStmt.Close()

	insertStmt, err := tx.Prepare(`
		INSERT OR IGNORE INTO track_duplicates (original_track_id, duplicate_track_id, similarity_score)
		VALUES (?, ?, ?)
	`)
	if err != nil {
		return 0, err
	}
	defer insertStmt.Close()

	for dupID, origID := range duplicates {
		if _, err := updateStmt.Exec(dupID); err != nil {
			return 0, err
		}

		// Calculate similarity score for record
		var origTrack, dupTrack models.Track
		for _, t := range tracks {
			if t.ID == origID {
				origTrack = t
			} else if t.ID == dupID {
				dupTrack = t
			}
		}
		s1 := strings.ToLower(origTrack.Artist + " " + origTrack.Title)
		s2 := strings.ToLower(dupTrack.Artist + " " + dupTrack.Title)
		score := similarity.Calculate(s1, s2)

		if _, err := insertStmt.Exec(origID, dupID, score); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit: %w", err)
	}

	return len(duplicates), nil
}

// UpdateTrackSpotifyInfo updates a track with Spotify information
func (db *DB) UpdateTrackSpotifyInfo(trackID int64, spotifyURI string, similarityScore float64) error {
	_, err := db.Exec(`
		UPDATE music_tracks 
		SET spotify_uri = ?, similarity_score = ?
		WHERE id = ?`,
		spotifyURI, similarityScore, trackID,
	)
	if err != nil {
		return fmt.Errorf("failed to update track spotify info: %w", err)
	}
	return nil
}

// CreatePlaylistRecord creates a new playlist record
func (db *DB) CreatePlaylistRecord(channelID int64, spotifyID, name, description string) (int64, error) {
	result, err := db.Exec(`
		INSERT INTO playlists (channel_id, spotify_playlist_id, playlist_name, description)
		VALUES (?, ?, ?, ?)`,
		channelID, spotifyID, name, description,
	)
	if err != nil {
		return 0, fmt.Errorf("failed to create playlist record: %w", err)
	}
	return result.LastInsertId()
}

// GetPlaylistByChannelID returns the playlist for a channel if it exists
func (db *DB) GetPlaylistByChannelID(channelID int64) (*models.Playlist, error) {
	var p models.Playlist
	err := db.QueryRow(`
		SELECT id, channel_id, spotify_playlist_id, playlist_name, description, created_at, last_updated_at
		FROM playlists
		WHERE channel_id = ?`,
		channelID,
	).Scan(&p.ID, &p.ChannelID, &p.SpotifyPlaylistID, &p.PlaylistName, &p.Description, &p.CreatedAt, &p.LastUpdatedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get playlist: %w", err)
	}
	return &p, nil
}

// UpdatePlaylistTimestamp updates the last_updated_at timestamp for a playlist
func (db *DB) UpdatePlaylistTimestamp(spotifyPlaylistID string) error {
	_, err := db.Exec(
		"UPDATE playlists SET last_updated_at = ? WHERE spotify_playlist_id = ?",
		time.Now(), spotifyPlaylistID,
	)
	if err != nil {
		return fmt.Errorf("failed to update playlist timestamp: %w", err)
	}
	return nil
}

// GetChannelStats returns statistics for a channel
func (db *DB) GetChannelStats(channelID int64) (models.ChannelStats, error) {
	var stats models.ChannelStats

	// Total tracks
	err := db.QueryRow(
		"SELECT COUNT(*) FROM music_tracks WHERE channel_id = ?",
		channelID,
	).Scan(&stats.TotalTracks)
	if err != nil {
		return stats, err
	}

	// Unique artists
	err = db.QueryRow(
		"SELECT COUNT(DISTINCT artist) FROM music_tracks WHERE channel_id = ?",
		channelID,
	).Scan(&stats.UniqueArtists)
	if err != nil {
		return stats, err
	}

	// Total duration
	err = db.QueryRow(
		"SELECT COALESCE(SUM(duration_seconds), 0) FROM music_tracks WHERE channel_id = ?",
		channelID,
	).Scan(&stats.TotalDuration)
	if err != nil {
		return stats, err
	}

	// Tracks with Spotify URI
	err = db.QueryRow(
		"SELECT COUNT(*) FROM music_tracks WHERE channel_id = ? AND spotify_uri IS NOT NULL AND spotify_uri != ''",
		channelID,
	).Scan(&stats.TracksWithSpotify)
	if err != nil {
		return stats, err
	}

	// Duplicate count
	err = db.QueryRow(
		"SELECT COUNT(*) FROM music_tracks WHERE channel_id = ? AND is_duplicate = TRUE",
		channelID,
	).Scan(&stats.DuplicateCount)
	if err != nil {
		return stats, err
	}

	// Last scraped
	err = db.QueryRow(
		"SELECT last_scraped_at FROM channels WHERE id = ?",
		channelID,
	).Scan(&stats.LastScrapedAt)
	if err != nil && err != sql.ErrNoRows {
		return stats, err
	}

	return stats, nil
}

// GetChannelByUsername returns a channel by its username
func (db *DB) GetChannelByUsername(username string) (*models.ChannelInfo, error) {
	var c models.ChannelInfo
	err := db.QueryRow(`
		SELECT id, telegram_id, username, title, description, subscribers, 
		       profile_picture_path, last_scraped_at, created_at
		FROM channels
		WHERE username = ?`,
		username,
	).Scan(&c.ID, &c.TelegramID, &c.Username, &c.Title, &c.Description,
		&c.Subscribers, &c.ProfilePicturePath, &c.LastScrapedAt, &c.CreatedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get channel: %w", err)
	}
	return &c, nil
}

// GetAllChannels returns all channels in the database
func (db *DB) GetAllChannels() ([]models.ChannelInfo, error) {
	rows, err := db.Query(`
		SELECT id, telegram_id, username, title, description, subscribers, 
		       profile_picture_path, last_scraped_at, created_at
		FROM channels
		ORDER BY title ASC`)
	if err != nil {
		return nil, fmt.Errorf("failed to query channels: %w", err)
	}
	defer rows.Close()

	var channels []models.ChannelInfo
	for rows.Next() {
		var c models.ChannelInfo
		err := rows.Scan(&c.ID, &c.TelegramID, &c.Username, &c.Title, &c.Description,
			&c.Subscribers, &c.ProfilePicturePath, &c.LastScrapedAt, &c.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan channel: %w", err)
		}
		channels = append(channels, c)
	}

	return channels, rows.Err()
}

// GetTopArtists returns the top N artists by track count for a channel
func (db *DB) GetTopArtists(channelID int64, limit int) ([]models.ArtistStats, error) {
	rows, err := db.Query(`
		SELECT artist, COUNT(*) as track_count, SUM(duration_seconds) as total_duration
		FROM music_tracks 
		WHERE channel_id = ? AND artist != '' AND is_duplicate = FALSE
		GROUP BY artist 
		ORDER BY track_count DESC 
		LIMIT ?`,
		channelID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query top artists: %w", err)
	}
	defer rows.Close()

	var artists []models.ArtistStats
	for rows.Next() {
		var a models.ArtistStats
		err := rows.Scan(&a.Name, &a.TrackCount, &a.TotalDuration)
		if err != nil {
			return nil, fmt.Errorf("failed to scan artist: %w", err)
		}
		artists = append(artists, a)
	}

	return artists, rows.Err()
}

// GetTracksWithoutSpotify returns tracks that haven't been matched on Spotify yet
func (db *DB) GetTracksWithoutSpotify(channelID int64) ([]models.Track, error) {
	rows, err := db.Query(`
		SELECT id, channel_id, message_id, artist, title, file_name, 
		       duration_seconds, file_size_mb, mime_type, caption, date,
		       spotify_uri, similarity_score, is_duplicate, created_at
		FROM music_tracks 
		WHERE channel_id = ? AND is_duplicate = FALSE 
		      AND (spotify_uri IS NULL OR spotify_uri = '')
		ORDER BY message_id ASC`,
		channelID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks: %w", err)
	}
	defer rows.Close()

	var tracks []models.Track
	for rows.Next() {
		var t models.Track
		err := rows.Scan(
			&t.ID, &t.ChannelID, &t.MessageID, &t.Artist, &t.Title, &t.FileName,
			&t.DurationSeconds, &t.FileSizeMB, &t.MimeType, &t.Caption, &t.Date,
			&t.SpotifyURI, &t.SimilarityScore, &t.IsDuplicate, &t.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan track: %w", err)
		}
		tracks = append(tracks, t)
	}

	return tracks, rows.Err()
}
