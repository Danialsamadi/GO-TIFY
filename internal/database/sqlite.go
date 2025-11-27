package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

// DB wraps the SQL database connection
type DB struct {
	*sql.DB
}

// New creates a new database connection and runs migrations
func New(dbPath string) (*DB, error) {
	// Ensure the data directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath+"?_foreign_keys=on&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Set connection pool settings
	db.SetMaxOpenConns(1) // SQLite only supports one writer
	db.SetMaxIdleConns(1)

	wrapper := &DB{db}

	// Run migrations
	if err := wrapper.migrate(); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	return wrapper, nil
}

// migrate runs all database migrations
func (db *DB) migrate() error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS channels (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			telegram_id INTEGER UNIQUE,
			username TEXT UNIQUE,
			title TEXT,
			description TEXT,
			subscribers INTEGER,
			profile_picture_path TEXT,
			last_scraped_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,

		`CREATE TABLE IF NOT EXISTS music_tracks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel_id INTEGER,
			message_id INTEGER,
			artist TEXT,
			title TEXT,
			file_name TEXT,
			duration_seconds INTEGER,
			file_size_mb REAL,
			mime_type TEXT,
			caption TEXT,
			date TEXT,
			spotify_uri TEXT,
			similarity_score REAL,
			is_duplicate BOOLEAN DEFAULT FALSE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (channel_id) REFERENCES channels(id),
			UNIQUE(channel_id, message_id)
		);`,

		`CREATE TABLE IF NOT EXISTS playlists (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel_id INTEGER,
			spotify_playlist_id TEXT UNIQUE,
			playlist_name TEXT,
			description TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			last_updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (channel_id) REFERENCES channels(id)
		);`,

		`CREATE TABLE IF NOT EXISTS track_duplicates (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			original_track_id INTEGER,
			duplicate_track_id INTEGER,
			similarity_score REAL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (original_track_id) REFERENCES music_tracks(id),
			FOREIGN KEY (duplicate_track_id) REFERENCES music_tracks(id)
		);`,

		// Indexes for better query performance
		`CREATE INDEX IF NOT EXISTS idx_tracks_channel ON music_tracks(channel_id);`,
		`CREATE INDEX IF NOT EXISTS idx_tracks_message ON music_tracks(message_id);`,
		`CREATE INDEX IF NOT EXISTS idx_tracks_artist ON music_tracks(artist);`,
		`CREATE INDEX IF NOT EXISTS idx_tracks_spotify ON music_tracks(spotify_uri);`,
		`CREATE INDEX IF NOT EXISTS idx_playlists_channel ON playlists(channel_id);`,
		`CREATE INDEX IF NOT EXISTS idx_duplicates_original ON track_duplicates(original_track_id);`,
	}

	for _, migration := range migrations {
		if _, err := db.Exec(migration); err != nil {
			return fmt.Errorf("migration failed: %w\nSQL: %s", err, migration)
		}
	}

	return nil
}

// Close closes the database connection
func (db *DB) Close() error {
	return db.DB.Close()
}
