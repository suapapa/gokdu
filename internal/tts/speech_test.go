package tts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSynthesizeMatchesScriptRequest(t *testing.T) {
	var got speechRequest
	var auth, contentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		contentType = r.Header.Get("Content-Type")
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Errorf("decode body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Errorf("decode fields: %v", err)
		}
		if _, ok := fields["instructions"]; ok {
			t.Errorf("empty instructions should be omitted")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ID3fake-mp3"))
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "speech.mp3")
	client := &Client{URL: srv.URL, APIKey: "test-key", HTTP: srv.Client()}
	path, err := client.Synthesize(context.Background(), Options{
		Input:  "안녕하세요, 반갑습니다.",
		Output: out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != out {
		t.Fatalf("path = %s", path)
	}
	if auth != "Bearer test-key" {
		t.Fatalf("authorization = %q", auth)
	}
	if contentType != "application/json" {
		t.Fatalf("content-type = %q", contentType)
	}
	if got.Model != "tts" || got.Voice != "clone:Jia-1" || got.Speed != 1 || got.ResponseFormat != "mp3" || got.Language != "Auto" {
		t.Fatalf("request = %+v", got)
	}
	if got.Input != "안녕하세요, 반갑습니다.  ^." {
		t.Fatalf("input = %q", got.Input)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "ID3fake-mp3" {
		t.Fatalf("audio = %q", data)
	}
}

func TestSynthesizeIncludesInstructions(t *testing.T) {
	var got speechRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode: %v", err)
		}
		_, _ = w.Write([]byte("mp3"))
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "styled.mp3")
	client := &Client{URL: srv.URL, APIKey: "test-key", HTTP: srv.Client()}
	_, err := client.Synthesize(context.Background(), Options{
		Input:        "Hello",
		Voice:        "clone:Jia-1",
		Speed:        1.2,
		Instructions: "Speak in a sad, low tone.",
		Output:       out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Instructions != "Speak in a sad, low tone." || got.Speed != 1.2 || got.Voice != "clone:Jia-1" {
		t.Fatalf("request = %+v", got)
	}
}

func TestSynthesizeReturnsBodyOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "voice unavailable", http.StatusBadRequest)
	}))
	defer srv.Close()

	client := &Client{URL: srv.URL, APIKey: "test-key", HTTP: srv.Client()}
	_, err := client.Synthesize(context.Background(), Options{
		Input:  "Hello",
		Output: filepath.Join(t.TempDir(), "nope.mp3"),
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestNewFromEnvSharedOpenAIConfig(t *testing.T) {
	env := map[string]string{
		"OPENAI_APIKEY":    "shared-key",
		"OPENAI_ENDPOINT":  "https://llm.homin.dev/v1",
		"OPENAI_TTS_MODEL": "gpt-4o-mini-tts",
	}
	client, err := NewFromLookup(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if client.APIKey != "shared-key" {
		t.Fatalf("apiKey = %q", client.APIKey)
	}
	if client.URL != "https://llm.homin.dev/v1/audio/speech" {
		t.Fatalf("url = %q", client.URL)
	}
	if client.Model != "gpt-4o-mini-tts" {
		t.Fatalf("model = %q", client.Model)
	}
}

func TestNewFromEnvDefaults(t *testing.T) {
	client, err := NewFromLookup(func(k string) string {
		if k == "OPENAI_APIKEY" {
			return "key"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if client.URL != "https://api.openai.com/v1/audio/speech" {
		t.Fatalf("url = %q", client.URL)
	}
	if client.Model != "tts" {
		t.Fatalf("model = %q", client.Model)
	}
}

func TestNewFromEnvRequiresAPIKey(t *testing.T) {
	_, err := NewFromLookup(func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "OPENAI_APIKEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewFromEnvRejectsBadModel(t *testing.T) {
	env := map[string]string{"OPENAI_APIKEY": "k", "OPENAI_TTS_MODEL": "bad model"}
	_, err := NewFromLookup(func(k string) string { return env[k] })
	if err == nil || !strings.Contains(err.Error(), "OPENAI_TTS_MODEL") {
		t.Fatalf("err = %v", err)
	}
}

func TestSpeechURL(t *testing.T) {
	cases := []struct{ endpoint, want string }{
		{"", "https://api.openai.com/v1/audio/speech"},
		{"https://api.openai.com/v1", "https://api.openai.com/v1/audio/speech"},
		{"https://api.openai.com", "https://api.openai.com/v1/audio/speech"},
		{"https://llm.homin.dev/v1/", "https://llm.homin.dev/v1/audio/speech"},
		{"https://llm.homin.dev/v1/audio/speech", "https://llm.homin.dev/v1/audio/speech"},
	}
	for _, tc := range cases {
		got, err := SpeechURL(tc.endpoint)
		if err != nil {
			t.Fatalf("SpeechURL(%q): %v", tc.endpoint, err)
		}
		if got != tc.want {
			t.Fatalf("SpeechURL(%q) = %q, want %q", tc.endpoint, got, tc.want)
		}
	}
	if _, err := SpeechURL("not a url"); err == nil {
		t.Fatal("expected error for invalid endpoint")
	}
}
