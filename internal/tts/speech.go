// Package tts synthesizes speech through an OpenAI-compatible speech API.
package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/suapapa/gokdu/internal/debuglog"
)

const (
	// DefaultEndpoint is the OpenAI-compatible base URL used when OPENAI_ENDPOINT is unset.
	DefaultEndpoint = "https://api.openai.com/v1"
	// DefaultModel is the speech model used when OPENAI_TTS_MODEL is unset.
	DefaultModel = "tts"
	// DefaultVoice is the clone voice selected for gokdu.
	DefaultVoice = "clone:Jia-1"
	// DefaultSpeed matches tts.sh.
	DefaultSpeed = 1.0
	// DefaultOutput matches tts.sh.
	DefaultOutput = "output.mp3"

	responseFormat = "mp3"
	language       = "Auto"
	// inputSuffix is appended by tts.sh before the request is sent.
	inputSuffix = "  ^."
)

// Client calls the speech API. Credentials, endpoint, and model are shared
// with direction tagging through OPENAI_APIKEY, OPENAI_ENDPOINT, and
// OPENAI_TTS_MODEL, read by NewFromEnv.
type Client struct {
	URL    string
	Model  string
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

// NewFromEnv builds a client from OPENAI_APIKEY, OPENAI_ENDPOINT, and OPENAI_TTS_MODEL.
func NewFromEnv() (*Client, error) {
	return NewFromLookup(os.Getenv)
}

// NewFromLookup builds a client using getenv for OPENAI_APIKEY, OPENAI_ENDPOINT, and OPENAI_TTS_MODEL.
func NewFromLookup(getenv func(string) string) (*Client, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	key := strings.TrimSpace(getenv("OPENAI_APIKEY"))
	if key == "" {
		return nil, errors.New("OPENAI_APIKEY is required")
	}
	speechURL, err := SpeechURL(getenv("OPENAI_ENDPOINT"))
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(getenv("OPENAI_TTS_MODEL"))
	if model == "" {
		model = DefaultModel
	}
	if strings.ContainsAny(model, " 	\r\n") {
		return nil, errors.New("OPENAI_TTS_MODEL must not contain whitespace")
	}
	return &Client{
		URL:    speechURL,
		Model:  model,
		APIKey: key,
		HTTP:   &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// SpeechURL derives the audio/speech endpoint from an OpenAI-compatible base URL.
// An empty endpoint uses DefaultEndpoint.
func SpeechURL(endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("OPENAI_ENDPOINT: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("OPENAI_ENDPOINT must be an absolute http(s) URL")
	}
	path := strings.TrimRight(u.Path, "/")
	switch {
	case strings.HasSuffix(path, "/audio/speech"):
		u.Path = path
	case path == "" || path == "/":
		u.Path = "/v1/audio/speech"
	default:
		u.Path = path + "/audio/speech"
	}
	u.RawPath = ""
	return u.String(), nil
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
	model := strings.TrimSpace(c.Model)
	if model == "" {
		model = DefaultModel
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
		url, err = SpeechURL("")
		if err != nil {
			return "", err
		}
	}
	debuglog.Debugf("tts post %s model=%s voice=%s speed=%g chars=%d", url, model, opts.Voice, opts.Speed, len([]rune(opts.Input)))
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
