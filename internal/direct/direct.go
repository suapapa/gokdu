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

const (
	// DefaultEndpoint is the default OpenAI API base URL used when OPENAI_ENDPOINT is unset.
	DefaultEndpoint = "https://api.openai.com/v1"
	// DefaultModel is the default OpenAI model used when OPENAI_MODEL is unset.
	DefaultModel = "gpt-6.1-terra"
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

// EnvConfig describes the resolved OpenAI settings without exposing the raw API key.
type EnvConfig struct {
	Endpoint        string
	EndpointDefault bool
	Model           string
	ModelDefault    bool
	HasAPIKey       bool
	apiKey          string
}

// Env reads OPENAI_ENDPOINT, OPENAI_APIKEY, and OPENAI_MODEL, applying defaults for endpoint and model.
func Env() EnvConfig {
	return EnvFromLookup(os.Getenv)
}

// EnvFromLookup reads OpenAI settings using getenv, applying defaults for endpoint and model.
func EnvFromLookup(getenv func(string) string) EnvConfig {
	if getenv == nil {
		getenv = os.Getenv
	}
	endpoint := strings.TrimSpace(getenv("OPENAI_ENDPOINT"))
	endpointDefault := endpoint == ""
	if endpointDefault {
		endpoint = DefaultEndpoint
	}
	model := strings.TrimSpace(getenv("OPENAI_MODEL"))
	modelDefault := model == ""
	if modelDefault {
		model = DefaultModel
	}
	apiKey := strings.TrimSpace(getenv("OPENAI_APIKEY"))
	return EnvConfig{
		Endpoint:        endpoint,
		EndpointDefault: endpointDefault,
		Model:           model,
		ModelDefault:    modelDefault,
		HasAPIKey:       apiKey != "",
		apiKey:          apiKey,
	}
}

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
	Temperature *float64      `json:"temperature,omitempty"`
}

// Configured reports whether the OpenAI environment configuration is valid.
func Configured() bool {
	_, err := NewFromEnv()
	return err == nil
}

func resolveEndpoint(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return DefaultEndpoint
	}
	return endpoint
}

func resolveModel(model string) (string, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return DefaultModel, nil
	}
	if strings.ContainsAny(model, " \t\r\n") {
		return "", errors.New("OPENAI_MODEL must not contain whitespace")
	}
	return model, nil
}

// NewFromEnv builds a client from OPENAI_APIKEY, OPENAI_ENDPOINT, and OPENAI_MODEL.
func NewFromEnv() (*Client, error) {
	return NewFromLookup(os.Getenv)
}

// NewFromLookup builds a client using getenv for OPENAI_APIKEY, OPENAI_ENDPOINT, and OPENAI_MODEL.
func NewFromLookup(getenv func(string) string) (*Client, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	cfg := EnvFromLookup(getenv)
	if !cfg.HasAPIKey {
		if strings.TrimSpace(getenv("OPENAPI_APIKEY")) != "" {
			return nil, errors.New("OPENAI_APIKEY is required (OPENAPI_APIKEY is set; rename it to OPENAI_APIKEY)")
		}
		return nil, errors.New("OPENAI_APIKEY is required")
	}
	if _, err := chatURL(cfg.Endpoint); err != nil {
		return nil, err
	}
	if _, err := resolveModel(cfg.Model); err != nil {
		return nil, err
	}
	return &Client{
		Endpoint: cfg.Endpoint,
		APIKey:   cfg.apiKey,
		Model:    cfg.Model,
		HTTP:     &http.Client{Timeout: 90 * time.Second},
	}, nil
}

// Apply adds tags to a plain script using the OpenAI direction client.
// A script that already has direction tags is returned unchanged.
// Untagged scripts fail when OPENAI_APIKEY or OPENAI_* configuration is invalid.
func Apply(ctx context.Context, src string) (string, bool, error) {
	tagged, err := hasTags(src)
	if err != nil {
		return "", false, err
	}
	if tagged {
		debuglog.Debugf("direct skip: script already has tags")
		return src, false, nil
	}
	client, err := NewFromEnv()
	if err != nil {
		return "", false, err
	}
	debuglog.Debugf("direct request model=%s", client.Model)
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
	text, err := c.complete(ctx, systemPrompt, src)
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

// Check verifies OpenAI connectivity, authentication, and model availability.
func (c *Client) Check(ctx context.Context) error {
	if c == nil {
		return errors.New("direct client is nil")
	}
	apiKey := strings.TrimSpace(c.APIKey)
	if apiKey == "" {
		return errors.New("OPENAI_APIKEY is required")
	}
	model, err := resolveModel(c.Model)
	if err != nil {
		return err
	}
	modelsEndpoint, err := modelsURL(resolveEndpoint(c.Endpoint))
	if err != nil {
		return err
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	u, err := url.Parse(modelsEndpoint)
	if err != nil {
		return fmt.Errorf("OPENAI_ENDPOINT: %w", err)
	}
	singleU := *u
	singleU.Path = strings.TrimRight(u.Path, "/") + "/" + model
	singleU.RawPath = strings.TrimRight(u.EscapedPath(), "/") + "/" + url.PathEscape(model)

	status, raw, err := c.getJSON(ctx, httpClient, singleU.String(), apiKey)
	if err != nil {
		return err
	}
	if status >= 200 && status < 300 {
		return nil
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return fmt.Errorf("openai auth failed (%d): %s", status, apiErrorDetail(raw, apiKey, status))
	}

	listStatus, listRaw, err := c.getJSON(ctx, httpClient, modelsEndpoint, apiKey)
	if err != nil {
		return err
	}
	if listStatus == http.StatusUnauthorized || listStatus == http.StatusForbidden {
		return fmt.Errorf("openai auth failed (%d): %s", listStatus, apiErrorDetail(listRaw, apiKey, listStatus))
	}
	if listStatus >= 200 && listStatus < 300 {
		var payload struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(listRaw, &payload); err == nil {
			trimmed := bytes.TrimSpace(payload.Data)
			if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
				var items []struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal(trimmed, &items); err == nil {
					for _, item := range items {
						if item.ID == model {
							return nil
						}
					}
					return fmt.Errorf("model %q not found at %s", model, modelsEndpoint)
				}
			}
		}
		_, err := c.complete(ctx, "Reply with OK.", "OK")
		return err
	}
	if listStatus == http.StatusNotFound || listStatus == http.StatusMethodNotAllowed || listStatus == http.StatusNotImplemented {
		_, err := c.complete(ctx, "Reply with OK.", "OK")
		return err
	}
	return fmt.Errorf("openai check failed (%d): %s", listStatus, apiErrorDetail(listRaw, apiKey, listStatus))
}

func (c *Client) getJSON(ctx context.Context, httpClient *http.Client, target, apiKey string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, redactError(err, apiKey)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, nil, redactError(err, apiKey)
	}
	return resp.StatusCode, raw, nil
}

func supportsTemperature(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	for _, prefix := range []string{"gpt-5", "gpt-6", "o1", "o3", "o4"} {
		if strings.HasPrefix(m, prefix) {
			return false
		}
	}
	return true
}

func parseChatURL(endpoint string) (*url.URL, error) {
	endpoint = strings.TrimSpace(endpoint)
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("OPENAI_ENDPOINT: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("OPENAI_ENDPOINT must be an absolute http(s) URL")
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
	return u, nil
}

func chatURL(endpoint string) (string, error) {
	u, err := parseChatURL(endpoint)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func modelsURL(endpoint string) (string, error) {
	u, err := parseChatURL(endpoint)
	if err != nil {
		return "", err
	}
	u.Path = strings.TrimSuffix(u.Path, "/chat/completions") + "/models"
	u.RawPath = ""
	return u.String(), nil
}

func redactSecret(text, secret string) string {
	if secret != "" {
		text = strings.ReplaceAll(text, secret, "[REDACTED]")
	}
	return text
}

func redactError(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	msg := err.Error()
	if !strings.Contains(msg, secret) {
		return err
	}
	return errors.New(redactSecret(msg, secret))
}

func apiErrorDetail(raw []byte, secret string, status int) string {
	var errPayload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	msg := ""
	if err := json.Unmarshal(raw, &errPayload); err == nil {
		msg = strings.TrimSpace(errPayload.Error.Message)
	}
	if msg == "" {
		msg = string(bytes.TrimSpace(raw))
	}
	msg = strings.Join(strings.Fields(msg), " ")
	msg = redactSecret(msg, secret)
	if msg == "" {
		return http.StatusText(status)
	}
	if utf8.RuneCountInString(msg) > 200 {
		runes := []rune(msg)
		msg = string(runes[:200]) + "..."
	}
	return msg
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
