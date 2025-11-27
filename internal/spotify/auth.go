package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/lipgloss"
	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2"
)

const (
	tokenCacheFile = ".spotify_cache"
	state          = "playlistify-state"
)

// Logger interface for logging updates
type Logger interface {
	Log(msg string, type_ string)
}

// Client wraps the Spotify client with authentication
type Client struct {
	*spotify.Client
	auth *spotifyauth.Authenticator
}

// NewClient creates a new authenticated Spotify client
func NewClient(ctx context.Context, clientID, clientSecret, redirectURI string, logger Logger) (*Client, error) {
	auth := spotifyauth.New(
		spotifyauth.WithClientID(clientID),
		spotifyauth.WithClientSecret(clientSecret),
		spotifyauth.WithRedirectURL(redirectURI),
		spotifyauth.WithScopes(
			spotifyauth.ScopePlaylistModifyPublic,
			spotifyauth.ScopePlaylistModifyPrivate,
			spotifyauth.ScopeImageUpload,
			spotifyauth.ScopeUserReadPrivate,
		),
	)

	// Try to load cached token
	token, err := loadToken()
	if err == nil && token.Valid() {
		if logger != nil {
			logger.Log("Using cached Spotify token", "success")
		} else {
			fmt.Println("✅ Using cached Spotify token")
		}
		httpClient := auth.Client(ctx, token)
		client := spotify.New(httpClient)
		return &Client{Client: client, auth: auth}, nil
	}

	// Check if token can be refreshed
	if err == nil && token.RefreshToken != "" {
		if logger != nil {
			logger.Log("Refreshing Spotify token...", "info")
		}
		newToken, err := refreshToken(ctx, auth, token)
		if err == nil {
			if saveErr := saveToken(newToken); saveErr != nil {
				if logger != nil {
					logger.Log(fmt.Sprintf("Warning: Could not cache token: %v", saveErr), "error")
				}
			}
			httpClient := auth.Client(ctx, newToken)
			client := spotify.New(httpClient)
			return &Client{Client: client, auth: auth}, nil
		}
		if logger != nil {
			logger.Log(fmt.Sprintf("Warning: Could not refresh token: %v", err), "error")
		}
	}

	// Need new authentication
	if logger != nil {
		logger.Log("Starting Spotify OAuth flow...", "info")
	}

	token, err = authenticate(ctx, auth, logger)
	if err != nil {
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	// Save token for future use
	if err := saveToken(token); err != nil {
		if logger != nil {
			logger.Log(fmt.Sprintf("Warning: Could not cache token: %v", err), "error")
		}
	}

	httpClient := auth.Client(ctx, token)
	client := spotify.New(httpClient)

	if logger != nil {
		logger.Log("Successfully authenticated with Spotify!", "success")
	}

	return &Client{Client: client, auth: auth}, nil
}

// authenticate performs the OAuth flow
func authenticate(ctx context.Context, auth *spotifyauth.Authenticator, logger Logger) (*oauth2.Token, error) {
	// Create a channel to receive the token
	tokenChan := make(chan *oauth2.Token, 1)
	errChan := make(chan error, 1)

	// Start local server to handle callback
	server := &http.Server{Addr: ":8080"}

	http.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.Token(r.Context(), state, r)
		if err != nil {
			errChan <- fmt.Errorf("couldn't get token: %w", err)
			http.Error(w, "Authentication failed", http.StatusForbidden)
			return
		}

		if st := r.FormValue("state"); st != state {
			errChan <- fmt.Errorf("state mismatch: %s != %s", st, state)
			http.Error(w, "State mismatch", http.StatusForbidden)
			return
		}

		tokenChan <- token

		// Show success page
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `
			<!DOCTYPE html>
			<html>
			<head>
				<title>Playlistify - Authentication Successful</title>
				<style>
					body {
						font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
						display: flex;
						justify-content: center;
						align-items: center;
						height: 100vh;
						margin: 0;
						background: linear-gradient(135deg, #1DB954 0%%, #191414 100%%);
						color: white;
					}
					.container {
						text-align: center;
						padding: 40px;
						background: rgba(0,0,0,0.3);
						border-radius: 16px;
						backdrop-filter: blur(10px);
					}
					h1 { font-size: 2.5em; margin-bottom: 0.5em; }
					p { font-size: 1.2em; opacity: 0.9; }
					.emoji { font-size: 4em; margin-bottom: 20px; }
				</style>
			</head>
			<body>
				<div class="container">
					<div class="emoji">🎵</div>
					<h1>Authentication Successful!</h1>
					<p>You can close this window and return to the terminal.</p>
				</div>
			</body>
			</html>
		`)
	})

	// Start server in goroutine
	go func() {
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			if strings.Contains(err.Error(), "address already in use") {
				errChan <- fmt.Errorf("Port 8080 is busy. Please close other apps using it or kill previous playlistify instances: %w", err)
			} else {
				errChan <- err
			}
		}
	}()

	// Open browser for authentication
	url := auth.AuthURL(state)

	// Actions: Open in browser and copy to clipboard
	var actions []string

	// Try to open in browser
	if err := openBrowser(url); err == nil {
		actions = append(actions, "Opened in your default browser")
	}

	// Try to copy to clipboard
	if err := clipboard.WriteAll(url); err == nil {
		actions = append(actions, "Copied URL to clipboard")
	}

	if logger != nil {
		for _, action := range actions {
			logger.Log(action, "info")
		}

		// If neither worked, print the URL
		if len(actions) == 0 {
			// Style the URL in a box as fallback
			box := lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("63")).
				Padding(1).
				Width(60).
				Render(url)

			logger.Log("Please open this URL in your browser:", "info")
			logger.Log("\n"+box, "info")
		}

		logger.Log("Waiting for authentication...", "info")
	} else {
		for _, action := range actions {
			fmt.Printf("ℹ️ %s\n", action)
		}
		if len(actions) == 0 {
			fmt.Println("\n🌐 Please open this URL in your browser:")
			fmt.Println(url)
		}
		fmt.Println("Waiting for authentication...")
	}

	// Wait for token or error
	select {
	case token := <-tokenChan:
		// Shutdown server
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdownCtx)
		return token, nil
	case err := <-errChan:
		return nil, err
	case <-ctx.Done():
		server.Close()
		return nil, ctx.Err()
	}
}

// refreshToken refreshes an expired token
func refreshToken(ctx context.Context, auth *spotifyauth.Authenticator, token *oauth2.Token) (*oauth2.Token, error) {
	tokenSource := auth.Client(ctx, token).Transport.(*oauth2.Transport).Source
	return tokenSource.Token()
}

// loadToken loads the cached token from disk
func loadToken() (*oauth2.Token, error) {
	data, err := os.ReadFile(tokenCacheFile)
	if err != nil {
		return nil, err
	}

	var token oauth2.Token
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, err
	}

	return &token, nil
}

// saveToken saves the token to disk
func saveToken(token *oauth2.Token) error {
	data, err := json.MarshalIndent(token, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(tokenCacheFile, data, 0600)
}

// GetUserID returns the current user's Spotify ID
func (c *Client) GetUserID(ctx context.Context) (string, error) {
	user, err := c.CurrentUser(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get current user: %w", err)
	}
	return user.ID, nil
}

func openBrowser(url string) error {
	var cmd string
	var args []string

	switch runtime.GOOS {
	case "windows":
		cmd = "cmd"
		args = []string{"/c", "start"}
	case "darwin":
		cmd = "open"
	default: // "linux", "freebsd", "openbsd", "netbsd"
		cmd = "xdg-open"
	}
	args = append(args, url)
	return exec.Command(cmd, args...).Start()
}
