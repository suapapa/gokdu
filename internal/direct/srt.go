package direct

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/suapapa/guppet/internal/cue"
	"github.com/suapapa/guppet/internal/debuglog"
	"github.com/suapapa/guppet/internal/srt"
)

const srtSystemPrompt = `You direct a Ravatar performance from timed subtitles.
Return only JSON with this shape:
{"cues":[{"at_ms":120,"do":"expression","name":"smile","duration_ms":900},{"at_ms":200,"do":"motion","name":"nod","duration_ms":1500}]}
Times are milliseconds from the start of the audio. Choose natural start times and durations for each gesture and expression.
A gesture or expression may start before its subtitle or continue after that subtitle ends.
Keep every at_ms between 0 and the audio duration.
Allowed expressions: normal, smile, tsun, shy, wink, surprised, angry, sleepy.
Allowed motions: nod, tilt, hop, breeze.
Do not use talk.
smile closes the eyes, so use it only as a short reaction and keep duration_ms at or below 900.
duration_ms is how long the expression or gesture should stay on screen, and must be greater than 0.
Leave a subtitle without a cue only when no expression or motion fits.`

type srtPromptCue struct {
	Index   int    `json:"index"`
	StartMS int64  `json:"start_ms"`
	EndMS   int64  `json:"end_ms"`
	Text    string `json:"text"`
}

type srtDirection struct {
	Cues []cue.Event `json:"cues"`
}

// DirectCues asks the model to place expressions and motions on the subtitle timeline.
func (c *Client) DirectCues(ctx context.Context, cues []srt.Cue, durationMS int64) ([]cue.Event, error) {
	if c == nil {
		return nil, errors.New("direct client is nil")
	}
	if len(cues) == 0 {
		return nil, errors.New("srt has no subtitles")
	}
	var out []cue.Event
	const chunkSize = 16
	for start := 0; start < len(cues); start += chunkSize {
		end := start + chunkSize
		if end > len(cues) {
			end = len(cues)
		}
		part, err := c.directChunk(ctx, cues, start, end, durationMS)
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	return out, nil
}

func (c *Client) directChunk(ctx context.Context, cues []srt.Cue, start, end int, durationMS int64) ([]cue.Event, error) {
	payload := struct {
		DurationMS int64          `json:"duration_ms"`
		Before     *srtPromptCue  `json:"before,omitempty"`
		Cues       []srtPromptCue `json:"cues"`
		After      *srtPromptCue  `json:"after,omitempty"`
	}{DurationMS: durationMS}
	for _, item := range cues[start:end] {
		payload.Cues = append(payload.Cues, srtPromptCue{Index: item.Index, StartMS: item.StartMS, EndMS: item.EndMS, Text: item.Text})
	}
	if start > 0 {
		prev := cues[start-1]
		payload.Before = &srtPromptCue{Index: prev.Index, StartMS: prev.StartMS, EndMS: prev.EndMS, Text: prev.Text}
	}
	if end < len(cues) {
		next := cues[end]
		payload.After = &srtPromptCue{Index: next.Index, StartMS: next.StartMS, EndMS: next.EndMS, Text: next.Text}
	}
	user, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	text, err := c.complete(ctx, srtSystemPrompt, string(user))
	if err != nil {
		return nil, err
	}
	text = stripFence(strings.TrimSpace(text))
	var directed srtDirection
	if err := json.Unmarshal([]byte(text), &directed); err != nil {
		return nil, fmt.Errorf("direction response is not cue JSON: %w", err)
	}
	debuglog.Debugf("direct srt cues=%d", len(directed.Cues))
	return directed.Cues, nil
}

func (c *Client) complete(ctx context.Context, system, user string) (string, error) {
	if c == nil {
		return "", errors.New("direct client is nil")
	}
	apiKey := strings.TrimSpace(c.APIKey)
	if apiKey == "" {
		return "", errors.New("OPENAI_APIKEY is required")
	}
	model, err := resolveModel(c.Model)
	if err != nil {
		return "", err
	}
	endpoint, err := chatURL(resolveEndpoint(c.Endpoint))
	if err != nil {
		return "", err
	}
	debuglog.Debugf("direct post %s model=%s", endpoint, model)
	reqBody := chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	}
	if supportsTemperature(model) {
		temp := 0.2
		reqBody.Temperature = &temp
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 90 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", redactError(err, apiKey)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", redactError(err, apiKey)
	}
	debuglog.Debugf("direct response status=%s bytes=%d", resp.Status, len(raw))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("direction request failed: %s: %s", resp.Status, redactSecret(string(bytes.TrimSpace(raw)), apiKey))
	}
	return completionText(raw)
}
