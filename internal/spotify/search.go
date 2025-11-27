package spotify

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/danielsamadi/playlistify/internal/models"
	"github.com/danielsamadi/playlistify/pkg/similarity"
	"github.com/zmb3/spotify/v2"
)

// SearchConfig holds configuration for track searching
type SearchConfig struct {
	Threshold   float64
	Workers     int
	RateLimit   time.Duration
	MaxRetries  int
	BatchSize   int
}

// DefaultSearchConfig returns the default search configuration
func DefaultSearchConfig() SearchConfig {
	return SearchConfig{
		Threshold:  0.6,
		Workers:    5,
		RateLimit:  100 * time.Millisecond,
		MaxRetries: 3,
		BatchSize:  100,
	}
}

// SearchResult contains the result of a track search
type SearchResult struct {
	Track           models.Track
	SpotifyURI      string
	SpotifyName     string
	SpotifyArtist   string
	SimilarityScore float64
	Found           bool
	Error           error
}

// ProgressCallback is a function that receives progress updates
type ProgressCallback func(processed, total, found, notFound, errors int, currentTrack string)

// SearchTracks searches for tracks on Spotify concurrently
func (c *Client) SearchTracks(ctx context.Context, tracks []models.Track, config SearchConfig, onProgress ProgressCallback) ([]SearchResult, error) {
	if len(tracks) == 0 {
		return nil, nil
	}

	results := make([]SearchResult, len(tracks))
	resultsMu := sync.Mutex{}

	// Create channels
	jobs := make(chan int, len(tracks))
	sem := make(chan struct{}, config.Workers)

	var wg sync.WaitGroup

	// Progress tracking
	var processed, found, notFound, errors int
	progressMu := sync.Mutex{}

	// Rate limiter
	rateLimiter := time.NewTicker(config.RateLimit)
	defer rateLimiter.Stop()

	// Start workers
	for i := 0; i < len(tracks); i++ {
		jobs <- i
	}
	close(jobs)

	for idx := range jobs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			sem <- struct{}{}        // Acquire semaphore
			defer func() { <-sem }() // Release semaphore

			// Wait for rate limiter
			<-rateLimiter.C

			track := tracks[i]
			result := c.searchTrackWithRetry(ctx, track, config)
			result.Track = track

			resultsMu.Lock()
			results[i] = result
			resultsMu.Unlock()

			progressMu.Lock()
			processed++
			if result.Error != nil {
				errors++
			} else if result.Found {
				found++
			} else {
				notFound++
			}
			
			if onProgress != nil {
				trackName := track.Title
				if track.Artist != "" {
					trackName = track.Artist + " - " + track.Title
				}
				onProgress(processed, len(tracks), found, notFound, errors, trackName)
			}
			progressMu.Unlock()
		}(idx)
	}

	wg.Wait()

	return results, nil
}

// searchTrackWithRetry searches for a track with retry logic
func (c *Client) searchTrackWithRetry(ctx context.Context, track models.Track, config SearchConfig) SearchResult {
	var lastErr error

	for attempt := 0; attempt < config.MaxRetries; attempt++ {
		result := c.searchTrack(ctx, track, config.Threshold)
		if result.Error == nil {
			return result
		}

		lastErr = result.Error

		// Check if it's a rate limit error
		if strings.Contains(result.Error.Error(), "429") {
			// Exponential backoff
			backoff := time.Duration(1<<uint(attempt)) * time.Second
			time.Sleep(backoff)
			continue
		}

		// For other errors, don't retry
		break
	}

	return SearchResult{
		Found: false,
		Error: lastErr,
	}
}

// searchTrack searches for a single track on Spotify
func (c *Client) searchTrack(ctx context.Context, track models.Track, threshold float64) SearchResult {
	// Build search query
	query := buildSearchQuery(track)
	if query == "" {
		return SearchResult{Found: false}
	}

	// Search on Spotify
	searchResult, err := c.Search(ctx, query, spotify.SearchTypeTrack, spotify.Limit(10))
	if err != nil {
		return SearchResult{Error: fmt.Errorf("search failed: %w", err)}
	}

	if searchResult.Tracks == nil || len(searchResult.Tracks.Tracks) == 0 {
		return SearchResult{Found: false}
	}

	// Find best match
	bestMatch := findBestMatch(track, searchResult.Tracks.Tracks, threshold)
	return bestMatch
}

// buildSearchQuery constructs a search query from track metadata
func buildSearchQuery(track models.Track) string {
	var parts []string

	if track.Artist != "" {
		parts = append(parts, track.Artist)
	}

	if track.Title != "" {
		parts = append(parts, track.Title)
	}

	if len(parts) == 0 {
		// Try to use filename
		if track.FileName != "" {
			artist, title := similarity.ExtractArtistTitle(track.FileName)
			if artist != "" {
				parts = append(parts, artist)
			}
			if title != "" {
				parts = append(parts, title)
			}
		}
	}

	return strings.Join(parts, " ")
}

// findBestMatch finds the best matching Spotify track
func findBestMatch(track models.Track, spotifyTracks []spotify.FullTrack, threshold float64) SearchResult {
	if len(spotifyTracks) == 0 {
		return SearchResult{Found: false}
	}

	var bestScore float64
	var bestTrack *spotify.FullTrack

	// Create search string from our track
	ourTrack := normalizeForComparison(track.Artist, track.Title)

	for i := range spotifyTracks {
		st := &spotifyTracks[i]

		// Get artist names
		var artists []string
		for _, a := range st.Artists {
			artists = append(artists, a.Name)
		}
		artistStr := strings.Join(artists, " ")

		// Create Spotify track string
		spotifyTrack := normalizeForComparison(artistStr, st.Name)

		// Calculate similarity
		score := similarity.CalculateSequenceMatcher(ourTrack, spotifyTrack)

		if score > bestScore {
			bestScore = score
			bestTrack = st
		}

		// Perfect match, no need to continue
		if score == 1.0 {
			break
		}
	}

	if bestTrack != nil && bestScore >= threshold {
		var artists []string
		for _, a := range bestTrack.Artists {
			artists = append(artists, a.Name)
		}

		return SearchResult{
			SpotifyURI:      string(bestTrack.URI),
			SpotifyName:     bestTrack.Name,
			SpotifyArtist:   strings.Join(artists, ", "),
			SimilarityScore: bestScore,
			Found:           true,
		}
	}

	return SearchResult{Found: false}
}

// normalizeForComparison normalizes artist and title for comparison
func normalizeForComparison(artist, title string) string {
	combined := strings.ToLower(artist + " " + title)

	// Remove common suffixes
	suffixes := []string{
		"(official video)",
		"(official audio)",
		"(official music video)",
		"(lyric video)",
		"(lyrics)",
		"(audio)",
		"(hd)",
		"(hq)",
		"[official video]",
		"[official audio]",
		"[lyrics]",
		"- official video",
		"- official audio",
	}

	for _, suffix := range suffixes {
		combined = strings.ReplaceAll(combined, suffix, "")
	}

	// Remove extra whitespace
	combined = strings.Join(strings.Fields(combined), " ")

	return combined
}

// SearchAndMatch searches for tracks and returns URIs that match
func (c *Client) SearchAndMatch(ctx context.Context, tracks []models.Track, config SearchConfig, onProgress ProgressCallback) ([]string, []SearchResult, error) {
	results, err := c.SearchTracks(ctx, tracks, config, onProgress)
	if err != nil {
		return nil, nil, err
	}

	var uris []string
	for _, r := range results {
		if r.Found && r.SpotifyURI != "" {
			uris = append(uris, r.SpotifyURI)
		}
	}

	return uris, results, nil
}
