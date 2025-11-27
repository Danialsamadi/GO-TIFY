# Playlistify

Create Spotify playlists from Telegram music channels.

Playlistify scrapes audio metadata from Telegram channels and automatically creates curated Spotify playlists with matching tracks.

## Features

- **Telegram Scraping**: Extract audio metadata from any Telegram channel
- **Incremental Updates**: Only process new messages on subsequent runs
- **Smart Matching**: Fuzzy string matching with configurable similarity threshold
- **Concurrent Search**: Parallel Spotify searches with rate limiting
- **Local Storage**: SQLite database for offline data persistence
- **Cover Art**: Automatically uses channel profile picture as playlist cover
- **Statistics**: View detailed channel and playlist statistics
- **Interactive TUI**: Full terminal user interface with menus and settings management
- **2FA Support**: Handles Telegram two-factor authentication

## Prerequisites

- Go 1.21 or later
- Telegram API credentials (get from [my.telegram.org](https://my.telegram.org/apps))
- Spotify Developer credentials (get from [developer.spotify.com](https://developer.spotify.com/dashboard))

## Installation

### From Source

```bash
# Clone the repository
git clone https://github.com/danielsamadi/playlistify.git
cd playlistify

# Install dependencies
go mod download

# Build the application
go build -o playlistify ./cmd/main.go
```

### CGO Note

This project uses `go-sqlite3` which requires CGO. Make sure you have a C compiler installed:

- **macOS**: `xcode-select --install`
- **Linux**: `sudo apt install gcc` or equivalent
- **Windows**: Install MinGW-w64

## Configuration

1. Copy the example environment file:

```bash
cp .env.example .env
```

2. Edit `.env` with your credentials:

```env
# Telegram credentials
TELEGRAM_API_ID=12345678
TELEGRAM_API_HASH=your_api_hash_here
TELEGRAM_PHONE=+1234567890

# Spotify credentials
SPOTIFY_CLIENT_ID=your_client_id
SPOTIFY_CLIENT_SECRET=your_client_secret
SPOTIFY_REDIRECT_URI=http://127.0.0.1:8080/callback
```

### Getting Telegram Credentials

1. Go to [my.telegram.org](https://my.telegram.org/apps)
2. Log in with your phone number
3. Create a new application
4. Copy the `api_id` and `api_hash`

### Getting Spotify Credentials

1. Go to [Spotify Developer Dashboard](https://developer.spotify.com/dashboard)
2. Create a new application
3. Add `http://127.0.0.1:8080/callback` to Redirect URIs
4. Copy the Client ID and Client Secret

## Usage

### Interactive Mode

Simply run without arguments to launch the interactive TUI:

```bash
./playlistify
```

This opens a menu where you can:
- Sync (scrape + create playlist)
- Scrape only
- Create playlist only
- View statistics
- Manage settings (Spotify/Telegram credentials)

### Command Line Mode

#### Scrape a Telegram Channel

```bash
./playlistify scrape --channel myMusicChannel
```

On first run, you will be prompted to authenticate with Telegram via SMS code (and 2FA password if enabled).

#### Create Spotify Playlist

```bash
./playlistify playlist --channel myMusicChannel
```

On first run, a browser window will open for Spotify OAuth authentication.

#### All-in-One Sync

```bash
./playlistify sync --channel myMusicChannel
```

This scrapes the channel and creates/updates the playlist in one command.

#### View Statistics

```bash
./playlistify stats --channel myMusicChannel
```

### Command Options

```
Flags:
  -c, --channel string     Telegram channel username
  -d, --db string          Path to SQLite database (default "data/playlistify.db")
  -t, --threshold float    Similarity threshold for matching (default 0.6)
  -w, --workers int        Number of concurrent Spotify search workers (default 5)
```

## Project Structure

```
playlistify/
├── cmd/
│   └── main.go              # CLI entry point and TUI
├── internal/
│   ├── app/
│   │   ├── flow.go          # Core business logic
│   │   └── env.go           # Environment file management
│   ├── database/
│   │   ├── sqlite.go        # Database connection and migrations
│   │   └── operations.go    # CRUD operations
│   ├── telegram/
│   │   └── scraper.go       # Telegram MTProto client
│   ├── spotify/
│   │   ├── auth.go          # OAuth authentication
│   │   ├── search.go        # Track search with similarity
│   │   └── playlist.go      # Playlist management
│   └── models/
│       └── models.go        # Data structures
├── pkg/
│   ├── similarity/
│   │   └── matcher.go       # String similarity algorithms
│   └── ui/
│       ├── menu.go          # TUI menu component
│       ├── progress.go      # TUI progress component
│       ├── input.go         # TUI input component
│       └── form.go          # TUI form component
├── data/
│   └── playlistify.db       # SQLite database (auto-created)
├── .env                     # Environment variables
├── .env.example             # Example configuration
├── go.mod
├── go.sum
└── README.md
```

## Database Schema

The application uses SQLite with the following tables:

- **channels**: Telegram channel metadata
- **music_tracks**: Scraped audio track information
- **playlists**: Spotify playlist records
- **track_duplicates**: Detected duplicate relationships

## How It Works

1. **Scraping**: Connects to Telegram using MTProto protocol and iterates through channel messages
2. **Metadata Extraction**: Extracts artist, title, duration, and other audio metadata
3. **Duplicate Detection**: Uses string similarity to identify duplicate tracks
4. **Spotify Search**: Searches Spotify for each track using concurrent workers
5. **Fuzzy Matching**: Compares search results using Levenshtein distance algorithm
6. **Playlist Creation**: Creates or updates the Spotify playlist with matched tracks

## Similarity Threshold

The `--threshold` flag controls how strictly tracks are matched:

| Range | Description |
|-------|-------------|
| 0.9+  | Very strict, only near-exact matches |
| 0.7-0.9 | Balanced, good for most use cases |
| 0.5-0.7 | Lenient, may include some false positives |
| < 0.5 | Very lenient, not recommended |

Default is `0.6` which provides a good balance between accuracy and coverage.

## Output Files

| File | Description |
|------|-------------|
| `data/playlistify.db` | SQLite database with all scraped data |
| `musics.json` | JSON export for backward compatibility |
| `image.png` | Channel profile picture (used as playlist cover) |
| `.telegram_session` | Cached Telegram session |
| `.spotify_cache` | Cached Spotify OAuth token |

## Troubleshooting

### FLOOD_WAIT from Telegram

This means you are sending too many requests. The application automatically handles this with backoff, but you may need to wait.

### Spotify 429 Too Many Requests

The application implements exponential backoff. If you still see issues, try reducing the `--workers` count.

### No matches found on Spotify

- Check that the track metadata (artist/title) is correct
- Try lowering the `--threshold` value
- Some tracks may not be available on Spotify

### CGO / SQLite errors

Ensure you have a C compiler installed. On macOS: `xcode-select --install`

### AUTH_RESTART from Telegram

Delete the `.telegram_session` file and try again:

```bash
rm .telegram_session
```

### Port 8080 is busy

Another process is using port 8080. Kill it or close other applications:

```bash
lsof -t -i:8080 | xargs kill -9
```

## Dependencies

- [gotd/td](https://github.com/gotd/td) - Telegram MTProto client
- [zmb3/spotify](https://github.com/zmb3/spotify) - Spotify Web API wrapper
- [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) - Terminal UI framework
- [charmbracelet/bubbles](https://github.com/charmbracelet/bubbles) - TUI components
- [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) - Terminal styling
- [spf13/cobra](https://github.com/spf13/cobra) - CLI framework
- [mattn/go-sqlite3](https://github.com/mattn/go-sqlite3) - SQLite driver

## License

MIT License - see [LICENSE](LICENSE) for details.
