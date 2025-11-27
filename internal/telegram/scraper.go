package telegram

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danielsamadi/playlistify/internal/database"
	"github.com/danielsamadi/playlistify/internal/models"
	"github.com/danielsamadi/playlistify/pkg/similarity"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

// Logger interface for scraping updates
type Logger interface {
	Log(msg string, type_ string)
	Progress(percent float64, msg string)
}

// AuthInputHandler interface for handling auth inputs (code, password)
type AuthInputHandler interface {
	AskCode() (string, error)
	AskPassword() (string, error)
}

// Scraper handles Telegram channel scraping
type Scraper struct {
	apiID       int
	apiHash     string
	phone       string
	sessionPath string
	db          *database.DB
	authHandler AuthInputHandler
}

// NewScraper creates a new Telegram scraper
func NewScraper(apiID int, apiHash, phone string, db *database.DB) *Scraper {
	return &Scraper{
		apiID:       apiID,
		apiHash:     apiHash,
		phone:       phone,
		sessionPath: ".telegram_session",
		db:          db,
	}
}

// SetAuthHandler sets a custom auth input handler
func (s *Scraper) SetAuthHandler(handler AuthInputHandler) {
	s.authHandler = handler
}

// interactiveAuth implements auth.UserAuthenticator
type interactiveAuth struct {
	phone   string
	handler AuthInputHandler
}

func (a interactiveAuth) Phone(_ context.Context) (string, error) {
	return a.phone, nil
}

func (a interactiveAuth) Password(_ context.Context) (string, error) {
	if a.handler != nil {
		return a.handler.AskPassword()
	}
	// Fallback to terminal
	fmt.Print("Enter 2FA password: ")
	reader := bufio.NewReader(os.Stdin)
	password, _ := reader.ReadString('\n')
	return strings.TrimSpace(password), nil
}

func (a interactiveAuth) Code(_ context.Context, _ *tg.AuthSentCode) (string, error) {
	if a.handler != nil {
		return a.handler.AskCode()
	}
	// Fallback to terminal
	fmt.Print("Enter the code: ")
	reader := bufio.NewReader(os.Stdin)
	code, _ := reader.ReadString('\n')
	return strings.TrimSpace(code), nil
}

func (a interactiveAuth) SignUp(_ context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, fmt.Errorf("sign up is not supported")
}

func (a interactiveAuth) AcceptTermsOfService(_ context.Context, tos tg.HelpTermsOfService) error {
	return nil
}

// Authenticate only performs authentication
func (s *Scraper) Authenticate(ctx context.Context, logger Logger) error {
	if logger != nil {
		logger.Log("Starting Telegram authentication...", "info")
	}

	sessionStorage := &session.FileStorage{
		Path: s.sessionPath,
	}

	client := telegram.NewClient(s.apiID, s.apiHash, telegram.Options{
		SessionStorage: sessionStorage,
	})

	return client.Run(ctx, func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("failed to get auth status: %w", err)
		}

		if !status.Authorized {
			if logger != nil {
				logger.Log("Not authenticated, starting login flow...", "info")
			}

			flow := auth.NewFlow(
				interactiveAuth{phone: s.phone, handler: s.authHandler},
				auth.SendCodeOptions{},
			)

			if err := client.Auth().IfNecessary(ctx, flow); err != nil {
				return fmt.Errorf("auth failed: %w", err)
			}

			if logger != nil {
				logger.Log("Successfully authenticated!", "success")
			}
		} else {
			if logger != nil {
				logger.Log("Already authenticated", "success")
			}
		}
		return nil
	})
}

// ScrapeChannel scrapes audio messages from a Telegram channel
func (s *Scraper) ScrapeChannel(ctx context.Context, channelUsername string, logger Logger) error {
	if logger != nil {
		logger.Log(fmt.Sprintf("Starting Telegram scraper for channel: %s", channelUsername), "info")
	}

	sessionStorage := &session.FileStorage{
		Path: s.sessionPath,
	}

	client := telegram.NewClient(s.apiID, s.apiHash, telegram.Options{
		SessionStorage: sessionStorage,
	})

	return client.Run(ctx, func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("failed to get auth status: %w", err)
		}

		if !status.Authorized {
			if logger != nil {
				logger.Log("Not authenticated, starting login...", "info")
			} else {
				fmt.Println("⚠️  Not authenticated, starting login...")
			}

			flow := auth.NewFlow(
				interactiveAuth{phone: s.phone, handler: s.authHandler},
				auth.SendCodeOptions{},
			)

			if err := client.Auth().IfNecessary(ctx, flow); err != nil {
				return fmt.Errorf("auth failed: %w", err)
			}

			if logger != nil {
				logger.Log("Successfully authenticated!", "success")
			} else {
				fmt.Println("✅ Successfully authenticated!")
			}
		} else {
			if logger != nil {
				logger.Log("Already authenticated", "success")
			}
		}

		api := client.API()

		if logger != nil {
			logger.Log(fmt.Sprintf("Resolving channel @%s...", channelUsername), "info")
		}

		resolved, err := api.ContactsResolveUsername(ctx, channelUsername)
		if err != nil {
			return fmt.Errorf("failed to resolve channel: %w", err)
		}

		if len(resolved.Chats) == 0 {
			return fmt.Errorf("channel not found: %s", channelUsername)
		}

		var channel *tg.Channel
		for _, chat := range resolved.Chats {
			if ch, ok := chat.(*tg.Channel); ok {
				channel = ch
				break
			}
		}

		if channel == nil {
			return fmt.Errorf("resolved entity is not a channel")
		}

		if logger != nil {
			logger.Log(fmt.Sprintf("Found channel: %s (ID: %d)", channel.Title, channel.ID), "success")
		}

		fullChannel, err := api.ChannelsGetFullChannel(ctx, &tg.InputChannel{
			ChannelID:  channel.ID,
			AccessHash: channel.AccessHash,
		})
		if err != nil {
			if logger != nil {
				logger.Log(fmt.Sprintf("Warning: Could not get full channel info: %v", err), "error")
			}
		}

		var description string
		var subscribers int
		if fullChannel != nil {
			if full, ok := fullChannel.FullChat.(*tg.ChannelFull); ok {
				description = full.About
				subscribers = full.ParticipantsCount
			}
		}

		profilePath := "image.png"
		if channel.Photo != nil {
			if err := s.downloadChannelPhoto(ctx, api, channel, profilePath); err != nil {
				if logger != nil {
					logger.Log(fmt.Sprintf("Warning: Could not download profile picture: %v", err), "error")
				}
			} else {
				if logger != nil {
					logger.Log("Downloaded channel profile picture", "success")
				}
			}
		}

		channelInfo := models.ChannelInfo{
			TelegramID:         channel.ID,
			Username:           channelUsername,
			Title:              channel.Title,
			Description:        description,
			Subscribers:        subscribers,
			ProfilePicturePath: profilePath,
		}

		channelID, err := s.db.GetOrCreateChannel(channelInfo)
		if err != nil {
			return fmt.Errorf("failed to create channel record: %w", err)
		}

		lastMessageID, err := s.db.GetLastMessageID(channelID)
		if err != nil {
			return fmt.Errorf("failed to get last message ID: %w", err)
		}

		if lastMessageID > 0 {
			if logger != nil {
				logger.Log(fmt.Sprintf("Incremental scraping from message ID: %d", lastMessageID), "info")
			}
		} else {
			if logger != nil {
				logger.Log("Full channel scrape (no previous data)", "info")
			}
		}

		inputChannel := &tg.InputChannel{
			ChannelID:  channel.ID,
			AccessHash: channel.AccessHash,
		}

		var allTracks []models.Track
		var offsetID int
		batchSize := 100
		totalProcessed := 0

		if logger != nil {
			logger.Log("Scraping messages...", "info")
			logger.Progress(0, "Starting scrape...")
		}

		for {
			messages, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
				Peer:     &tg.InputPeerChannel{ChannelID: channel.ID, AccessHash: channel.AccessHash},
				OffsetID: offsetID,
				Limit:    batchSize,
			})
			if err != nil {
				return fmt.Errorf("failed to get messages: %w", err)
			}

			var msgList []tg.MessageClass
			switch m := messages.(type) {
			case *tg.MessagesMessages:
				msgList = m.Messages
			case *tg.MessagesMessagesSlice:
				msgList = m.Messages
			case *tg.MessagesChannelMessages:
				msgList = m.Messages
			default:
				return fmt.Errorf("unexpected messages type: %T", messages)
			}

			if len(msgList) == 0 {
				break
			}

			for _, msgClass := range msgList {
				msg, ok := msgClass.(*tg.Message)
				if !ok {
					continue
				}

				if msg.ID <= int(lastMessageID) {
					if logger != nil {
						logger.Log("Reached already processed messages", "success")
					}
					goto done
				}

				offsetID = msg.ID
				totalProcessed++

				track := s.extractAudioMetadata(msg, inputChannel)
				if track != nil {
					allTracks = append(allTracks, *track)
					if logger != nil {
						msg := fmt.Sprintf("Found %d tracks...", len(allTracks))
						logger.Progress(0, msg)
					}
				}
			}

			if len(msgList) < batchSize {
				break
			}

			time.Sleep(100 * time.Millisecond)
		}

	done:
		if logger != nil {
			logger.Log(fmt.Sprintf("Scraping complete! Processed: %d, Found: %d", totalProcessed, len(allTracks)), "success")
			logger.Progress(1.0, "Scraping complete")
		}

		if len(allTracks) == 0 {
			if logger != nil {
				logger.Log("No new audio tracks found", "info")
			}
			return nil
		}

		inserted, err := s.db.InsertMusicTracks(channelID, allTracks)
		if err != nil {
			return fmt.Errorf("failed to insert tracks: %w", err)
		}

		if logger != nil {
			logger.Log(fmt.Sprintf("Inserted %d new tracks into database", inserted), "success")
		}

		duplicates, err := s.db.DetectDuplicates(channelID, 0.9)
		if err != nil {
			if logger != nil {
				logger.Log(fmt.Sprintf("Warning: Could not detect duplicates: %v", err), "error")
			}
		} else if duplicates > 0 {
			if logger != nil {
				logger.Log(fmt.Sprintf("Marked %d duplicate tracks", duplicates), "info")
			}
		}

		if err := s.exportToJSON(channelID, "musics.json"); err != nil {
			if logger != nil {
				logger.Log(fmt.Sprintf("Warning: Could not export to JSON: %v", err), "error")
			}
		} else {
			if logger != nil {
				logger.Log("Exported tracks to musics.json", "success")
			}
		}

		stats, err := s.db.GetChannelStats(channelID)
		if err == nil && logger != nil {
			logger.Log(fmt.Sprintf("Stats: %d tracks, %d artists", stats.TotalTracks, stats.UniqueArtists), "info")
		}

		return nil
	})
}

// ... rest of methods (extractAudioMetadata, downloadChannelPhoto, exportToJSON, formatDuration) ...
// extractAudioMetadata extracts audio metadata from a message
func (s *Scraper) extractAudioMetadata(msg *tg.Message, channel *tg.InputChannel) *models.Track {
	if msg.Media == nil {
		return nil
	}

	doc, ok := msg.Media.(*tg.MessageMediaDocument)
	if !ok {
		return nil
	}

	document, ok := doc.Document.(*tg.Document)
	if !ok {
		return nil
	}

	// Check if it's an audio file
	var audioAttr *tg.DocumentAttributeAudio
	var fileName string

	for _, attr := range document.Attributes {
		switch a := attr.(type) {
		case *tg.DocumentAttributeAudio:
			if !a.Voice { // Skip voice messages
				audioAttr = a
			}
		case *tg.DocumentAttributeFilename:
			fileName = a.FileName
		}
	}

	if audioAttr == nil {
		return nil
	}

	// Extract artist and title
	artist := audioAttr.Performer
	title := audioAttr.Title

	// If no metadata, try to extract from filename
	if artist == "" && title == "" && fileName != "" {
		artist, title = similarity.ExtractArtistTitle(fileName)
	}

	// If still no title, use filename
	if title == "" {
		title = fileName
	}

	// Parse date
	date := time.Unix(int64(msg.Date), 0).Format("2006-01-02 15:04:05")

	return &models.Track{
		MessageID:       int64(msg.ID),
		Artist:          artist,
		Title:           title,
		FileName:        fileName,
		DurationSeconds: audioAttr.Duration,
		FileSizeMB:      float64(document.Size) / (1024 * 1024),
		MimeType:        document.MimeType,
		Caption:         msg.Message,
		Date:            date,
	}
}

// downloadChannelPhoto downloads the channel's profile picture
func (s *Scraper) downloadChannelPhoto(ctx context.Context, api *tg.Client, channel *tg.Channel, outputPath string) error {
	photo, ok := channel.Photo.(*tg.ChatPhoto)
	if !ok {
		return fmt.Errorf("channel has no photo")
	}

	// Get full size photo
	photos, err := api.ChannelsGetFullChannel(ctx, &tg.InputChannel{
		ChannelID:  channel.ID,
		AccessHash: channel.AccessHash,
	})
	if err != nil {
		return err
	}

	fullChannel, ok := photos.FullChat.(*tg.ChannelFull)
	if !ok {
		return fmt.Errorf("unexpected full chat type")
	}

	chatPhoto, ok := fullChannel.ChatPhoto.(*tg.Photo)
	if !ok {
		// Fallback: use DC ID from small photo
		_ = photo // Just to acknowledge we have the photo reference
		return fmt.Errorf("could not get full photo, chat photo not available")
	}

	// Find the largest photo size
	var largestSize *tg.PhotoSize
	var maxSize int
	for _, size := range chatPhoto.Sizes {
		if ps, ok := size.(*tg.PhotoSize); ok {
			s := ps.W * ps.H
			if s > maxSize {
				maxSize = s
				largestSize = ps
			}
		}
	}

	if largestSize == nil {
		return fmt.Errorf("no suitable photo size found")
	}

	// Download the photo
	location := &tg.InputPhotoFileLocation{
		ID:            chatPhoto.ID,
		AccessHash:    chatPhoto.AccessHash,
		FileReference: chatPhoto.FileReference,
		ThumbSize:     largestSize.Type,
	}

	var data []byte
	offset := 0
	chunkSize := 512 * 1024 // 512KB chunks

	for {
		result, err := api.UploadGetFile(ctx, &tg.UploadGetFileRequest{
			Location: location,
			Offset:   int64(offset),
			Limit:    chunkSize,
		})
		if err != nil {
			return fmt.Errorf("failed to download photo chunk: %w", err)
		}

		file, ok := result.(*tg.UploadFile)
		if !ok {
			return fmt.Errorf("unexpected file type: %T", result)
		}

		data = append(data, file.Bytes...)

		if len(file.Bytes) < chunkSize {
			break
		}
		offset += len(file.Bytes)
	}

	// Ensure directory exists
	dir := filepath.Dir(outputPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	return os.WriteFile(outputPath, data, 0644)
}

// exportToJSON exports tracks to a JSON file for backward compatibility
func (s *Scraper) exportToJSON(channelID int64, outputPath string) error {
	tracks, err := s.db.GetAllTracks(channelID)
	if err != nil {
		return err
	}

	jsonTracks := make([]models.JSONTrack, len(tracks))
	for i, t := range tracks {
		jsonTracks[i] = models.JSONTrack{
			Artist:          t.Artist,
			Title:           t.Title,
			FileName:        t.FileName,
			DurationSeconds: t.DurationSeconds,
			FileSizeMB:      t.FileSizeMB,
			MimeType:        t.MimeType,
			MessageID:       t.MessageID,
			Date:            t.Date,
			Caption:         t.Caption,
		}
	}

	data, err := json.MarshalIndent(jsonTracks, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(outputPath, data, 0644)
}

// formatDuration formats seconds into a human-readable duration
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
