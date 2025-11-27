package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/fatih/color"
	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2"
)

const (
	tokenCacheFile = ".spotify_cache"
	state          = "playlistify-state"
)

// Client wraps the Spotify client with authentication
type Client struct {
	*spotify.Client
	auth *spotifyauth.Authenticator
}

// NewClient creates a new authenticated Spotify client
func NewClient(ctx context.Context, clientID, clientSecret, redirectURI string) (*Client, error) {
	green := color.New(color.FgGreen).SprintFunc()
	cyan := color.New(color.FgCyan).SprintFunc()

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
		fmt.Println(green("✅ Using cached Spotify token"))
		httpClient := auth.Client(ctx, token)
		client := spotify.New(httpClient)
		return &Client{Client: client, auth: auth}, nil
	}

	// Check if token can be refreshed
	if err == nil && token.RefreshToken != "" {
		fmt.Println(cyan("🔄 Refreshing Spotify token..."))
		newToken, err := refreshToken(ctx, auth, token)
		if err == nil {
			if saveErr := saveToken(newToken); saveErr != nil {
				fmt.Printf("Warning: Could not cache token: %v\n", saveErr)
			}
			httpClient := auth.Client(ctx, newToken)
			client := spotify.New(httpClient)
			return &Client{Client: client, auth: auth}, nil
		}
		fmt.Printf("Warning: Could not refresh token: %v\n", err)
	}

	// Need new authentication
	fmt.Println(cyan("🔐 Starting Spotify OAuth flow..."))
	token, err = authenticate(ctx, auth)
	if err != nil {
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	// Save token for future use
	if err := saveToken(token); err != nil {
		fmt.Printf("Warning: Could not cache token: %v\n", err)
	}

	httpClient := auth.Client(ctx, token)
	client := spotify.New(httpClient)

	fmt.Println(green("✅ Successfully authenticated with Spotify!"))

	return &Client{Client: client, auth: auth}, nil
}

// authenticate performs the OAuth flow
func authenticate(ctx context.Context, auth *spotifyauth.Authenticator) (*oauth2.Token, error) {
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
			errChan <- err
		}
	}()

	// Open browser for authentication
	url := auth.AuthURL(state)
	fmt.Printf("\n🌐 Please open this URL in your browser:\n\n%s\n\n", url)
	fmt.Println("Waiting for authentication...")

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
