// Package tts synthesizes speech through the same HTTP API used by tts.sh.
package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/suapapa/guppet/internal/debuglog"
)

const (
	// DefaultURL is the speech endpoint used by tts.sh.
	DefaultURL = "https://llm.homin.dev/v1/audio/speech"
	// DefaultVoice is the clone voice selected for guppet.
	DefaultVoice = "clone:Jia-1"
	// DefaultSpeed matches tts.sh.
	DefaultSpeed = 1.0
	// DefaultOutput matches tts.sh.
	DefaultOutput = "output.mp3"

	model          = "tts"
	responseFormat = "mp3"
	language       = "Auto"
	// inputSuffix is appended by tts.sh before the request is sent.
	inputSuffix = "  ^."
)

// Client calls the speech API. The API key is read from TTS_API_KEY by NewFromEnv.
type Client struct {
	URL    string
	APIKey string
	HTTP   *http.Client
}

// Options matches the flags accepted by tts.sh.
type Options struct {
	Input        string
	Voice        string
	Speed        float64
	Instructions string
	Output       string
}

type speechRequest struct {
	Model          string  `json:"model"`
	Input          string  `json:"input"`
	Voice          string  `json:"voice"`
	Speed          float64 `json:"speed"`
	ResponseFormat string  `json:"response_format"`
	Language       string  `json:"language"`
	Instructions   string  `json:"instructions,omitempty"`
}

// NewFromEnv builds a client that authenticates with TTS_API_KEY.
func NewFromEnv() (*Client, error) {
	key := strings.TrimSpace(os.Getenv("TTS_API_KEY"))
	if key == "" {
		return nil, errors.New("TTS_API_KEY is empty")
	}
	return &Client{
		URL:    DefaultURL,
		APIKey: key,
		HTTP:   &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// Synthesize writes an MP3 to opts.Output and returns that path.
func (c *Client) Synthesize(ctx context.Context, opts Options) (string, error) {
	if c == nil {
		return "", errors.New("tts client is nil")
	}
	if strings.TrimSpace(opts.Input) == "" {
		return "", errors.New("input text is required")
	}
	if opts.Voice == "" {
		opts.Voice = DefaultVoice
	}
	if opts.Speed == 0 {
		opts.Speed = DefaultSpeed
	}
	if opts.Output == "" {
		opts.Output = DefaultOutput
	}

	body, err := json.Marshal(speechRequest{
		Model:          model,
		Input:          opts.Input + inputSuffix,
		Voice:          opts.Voice,
		Speed:          opts.Speed,
		ResponseFormat: responseFormat,
		Language:       language,
		Instructions:   opts.Instructions,
	})
	if err != nil {
		return "", err
	}

	url := c.URL
	if url == "" {
		url = DefaultURL
	}
	debuglog.Debugf("tts post %s voice=%s speed=%g chars=%d", url, opts.Voice, opts.Speed, len([]rune(opts.Input)))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	debuglog.Debugf("tts response status=%s bytes=%d", resp.Status, len(audio))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("speech request failed: %s: %s", resp.Status, bytes.TrimSpace(audio))
	}
	if err := os.WriteFile(opts.Output, audio, 0o644); err != nil {
		return "", err
	}
	return opts.Output, nil
}
