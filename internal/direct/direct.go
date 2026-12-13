// Package direct adds expression and motion tags to a plain script with an LLM.
package direct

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
	"unicode/utf8"

	"github.com/suapapa/guppet/internal/debuglog"
	"github.com/suapapa/guppet/internal/script"
)

const systemPrompt = `You add Ravatar direction tags to a performance script.
Return only the script text. Keep every spoken word and every punctuation mark. Insert tags; do not rewrite, translate, add, or remove spoken words.
Allowed tags:
- expressions: [normal], [smile], [smile:900], [tsun], [shy], [wink], [surprised], [angry], [sleepy]
- motions: [nod], [tilt], [hop], [breeze]
- gaze: [look:nx,ny] with nx and ny between -1 and 1
An expression argument is a hold duration in milliseconds.
Place each tag immediately before the words it applies to.
Use smile only as a short reaction, preferably [smile:900].
Do not use [talk] or any name that is not listed.
Match the meaning of each sentence. Greetings can use smile and nod. Surprise can use surprised and tilt. Questions can use tilt. Thanks can use smile. Apologies can use shy.
Leave a sentence untagged only when no expression or motion fits.`

// Client calls an OpenAI-compatible chat completions endpoint.
type Client struct {
	Endpoint string
	APIKey   string
	Model    string
	HTTP     *http.Client
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

// Configured reports whether endpoint, key, and model are all set.
func Configured() bool {
	ready, _ := configState()
	return ready
}

func configState() (ready bool, partial bool) {
	n := 0
	for _, key := range []string{"OPENAI_ENDPOINT", "OPENAI_APIKEY", "OPENAI_MODEL"} {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			n++
		}
	}
	return n == 3, n > 0 && n < 3
}

func missingConfig() error {
	var missing []string
	for _, key := range []string{"OPENAI_ENDPOINT", "OPENAI_APIKEY", "OPENAI_MODEL"} {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("missing %s", strings.Join(missing, ", "))
}

// NewFromEnv builds a client from OPENAI_ENDPOINT, OPENAI_APIKEY, and OPENAI_MODEL.
func NewFromEnv() (*Client, error) {
	if err := missingConfig(); err != nil {
		return nil, err
	}
	return &Client{
		Endpoint: strings.TrimSpace(os.Getenv("OPENAI_ENDPOINT")),
		APIKey:   strings.TrimSpace(os.Getenv("OPENAI_APIKEY")),
		Model:    strings.TrimSpace(os.Getenv("OPENAI_MODEL")),
		HTTP:     &http.Client{Timeout: 90 * time.Second},
	}, nil
}

// Apply adds tags to a plain script when the LLM is configured.
// A script that already has direction tags is returned unchanged.
// When none of the OpenAI settings are set, the original script is returned.
func Apply(ctx context.Context, src string) (string, bool, error) {
	tagged, err := hasTags(src)
	if err != nil {
		return "", false, err
	}
	if tagged {
		debuglog.Debugf("direct skip: script already has tags")
		return src, false, nil
	}
	ready, partial := configState()
	if partial {
		return "", false, missingConfig()
	}
	if !ready {
		debuglog.Debugf("direct skip: OPENAI_ENDPOINT, OPENAI_APIKEY, or OPENAI_MODEL is empty")
		return src, false, nil
	}
	debuglog.Debugf("direct request model=%s", strings.TrimSpace(os.Getenv("OPENAI_MODEL")))
	client, err := NewFromEnv()
	if err != nil {
		return "", false, err
	}
	out, err := client.Annotate(ctx, src)
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

// Annotate asks the model to insert direction tags and checks the result.
func (c *Client) Annotate(ctx context.Context, src string) (string, error) {
	if c == nil {
		return "", errors.New("direct client is nil")
	}
	if strings.TrimSpace(src) == "" {
		return "", errors.New("script text is required")
	}
	if strings.TrimSpace(c.Model) == "" {
		return "", errors.New("OPENAI_MODEL is empty")
	}
	endpoint, err := chatURL(c.Endpoint)
	if err != nil {
		return "", err
	}
	debuglog.Debugf("direct post %s model=%s", endpoint, c.Model)
	body, err := json.Marshal(chatRequest{
		Model: c.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: src},
		},
		Temperature: 0.2,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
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
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	debuglog.Debugf("direct response status=%s bytes=%d", resp.Status, len(raw))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("direction request failed: %s: %s", resp.Status, bytes.TrimSpace(raw))
	}
	text, err := completionText(raw)
	if err != nil {
		return "", err
	}
	out, err := accept(src, text)
	if err != nil {
		return "", err
	}
	debuglog.Debugf("direct accepted %q", out)
	return out, nil
}

func chatURL(endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("OPENAI_ENDPOINT: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return "", errors.New("OPENAI_ENDPOINT must be an absolute URL")
	}
	path := strings.TrimRight(u.Path, "/")
	switch {
	case strings.HasSuffix(path, "/chat/completions"):
		u.Path = path
	case path == "" || path == "/":
		u.Path = "/v1/chat/completions"
	default:
		u.Path = path + "/chat/completions"
	}
	u.RawPath = ""
	return u.String(), nil
}

func completionText(raw []byte) (string, error) {
	var payload struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("decode direction response: %w", err)
	}
	if len(payload.Choices) == 0 {
		return "", errors.New("direction response has no choices")
	}
	content := bytes.TrimSpace(payload.Choices[0].Message.Content)
	if len(content) == 0 || bytes.Equal(content, []byte("null")) {
		return "", errors.New("direction response is empty")
	}
	if content[0] == '"' {
		var text string
		if err := json.Unmarshal(content, &text); err != nil {
			return "", fmt.Errorf("decode direction content: %w", err)
		}
		return text, nil
	}
	if content[0] == '[' {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(content, &parts); err != nil {
			return "", fmt.Errorf("decode direction content: %w", err)
		}
		var b strings.Builder
		for _, part := range parts {
			if part.Text != "" {
				b.WriteString(part.Text)
			}
		}
		if b.Len() == 0 {
			return "", errors.New("direction response is empty")
		}
		return b.String(), nil
	}
	return "", errors.New("direction response content is not text")
}

func accept(src, text string) (string, error) {
	text = strings.TrimSpace(text)
	text = stripFence(text)
	text = unwrapScript(text)
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("directed script is empty")
	}
	doc, err := script.Parse(text)
	if err != nil {
		return "", fmt.Errorf("directed script: %w", err)
	}
	want, err := script.SpokenText(src)
	if err != nil {
		return "", err
	}
	if doc.Spoken != want {
		return "", fmt.Errorf("directed script changed the spoken text")
	}
	if !hasAnyTag(doc) {
		return "", errors.New("directed script has no expression or motion tags")
	}
	if utf8.RuneCountInString(text) > utf8.RuneCountInString(src)+800 {
		return "", errors.New("directed script is longer than expected")
	}
	return text, nil
}

func stripFence(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "```") {
		return text
	}
	text = strings.TrimPrefix(text, "```")
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[i+1:]
	}
	text = strings.TrimSpace(text)
	text = strings.TrimSuffix(text, "```")
	return strings.TrimSpace(text)
}

func unwrapScript(text string) string {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "{") {
		return text
	}
	var obj struct {
		Script string `json:"script"`
		Text   string `json:"text"`
	}
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return text
	}
	if strings.TrimSpace(obj.Script) != "" {
		return obj.Script
	}
	if strings.TrimSpace(obj.Text) != "" {
		return obj.Text
	}
	return text
}

func hasTags(src string) (bool, error) {
	doc, err := script.Parse(src)
	if err != nil {
		return false, err
	}
	return hasAnyTag(doc), nil
}

func hasAnyTag(doc script.Document) bool {
	for _, sentence := range doc.Sentences {
		if len(sentence.Tags) > 0 {
			return true
		}
	}
	return false
}
