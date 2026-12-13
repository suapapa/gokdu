package direct

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatURL(t *testing.T) {
	cases := map[string]string{
		"https://llm.example/v1":                  "https://llm.example/v1/chat/completions",
		"https://llm.example/v1/":                 "https://llm.example/v1/chat/completions",
		"https://llm.example":                     "https://llm.example/v1/chat/completions",
		"https://llm.example/v1/chat/completions": "https://llm.example/v1/chat/completions",
	}
	for in, want := range cases {
		got, err := chatURL(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got != want {
			t.Fatalf("%s: got %s want %s", in, got, want)
		}
	}
	if _, err := chatURL("not a url"); err == nil {
		t.Fatal("expected invalid endpoint")
	}
}

func TestAnnotateInsertsTags(t *testing.T) {
	var got chatRequest
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		path = r.URL.Path
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read: %v", err)
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Errorf("decode: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": "```\n안녕하세요. [smile:900] [nod] 오늘은 새 기능을 소개할게요.\n[surprised] [tilt] 잠깐, 이건 예상 밖인데요?\n```",
				},
			}},
		})
	}))
	defer srv.Close()

	client := &Client{Endpoint: srv.URL + "/v1", APIKey: "test-key", Model: "demo-model", HTTP: srv.Client()}
	out, err := client.Annotate(context.Background(), "안녕하세요. 오늘은 새 기능을 소개할게요.\n잠깐, 이건 예상 밖인데요?")
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer test-key" {
		t.Fatalf("authorization = %q", auth)
	}
	if path != "/v1/chat/completions" {
		t.Fatalf("path = %s", path)
	}
	if got.Model != "demo-model" || len(got.Messages) != 2 {
		t.Fatalf("request = %+v", got)
	}
	if !strings.Contains(out, "[smile:900]") || !strings.Contains(out, "[surprised]") || !strings.Contains(out, "[tilt]") {
		t.Fatalf("directed = %q", out)
	}
}

func TestAnnotateReadsContentParts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": []map[string]string{{"type": "text", "text": "[smile:900] 안녕하세요."}},
				},
			}},
		})
	}))
	defer srv.Close()
	client := &Client{Endpoint: srv.URL, APIKey: "k", Model: "m", HTTP: srv.Client()}
	out, err := client.Annotate(context.Background(), "안녕하세요.")
	if err != nil {
		t.Fatal(err)
	}
	if out != "[smile:900] 안녕하세요." {
		t.Fatalf("directed = %q", out)
	}
}

func TestAnnotateRejectsChangedSpeech(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{"content": "[smile] 다른 문장입니다."},
			}},
		})
	}))
	defer srv.Close()
	client := &Client{Endpoint: srv.URL, APIKey: "k", Model: "m", HTTP: srv.Client()}
	if _, err := client.Annotate(context.Background(), "안녕하세요."); err == nil {
		t.Fatal("expected changed speech to fail")
	}
}

func TestAnnotateRejectsUnknownTag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{"content": "[wave] 안녕하세요."},
			}},
		})
	}))
	defer srv.Close()
	client := &Client{Endpoint: srv.URL, APIKey: "k", Model: "m", HTTP: srv.Client()}
	if _, err := client.Annotate(context.Background(), "안녕하세요."); err == nil {
		t.Fatal("expected unknown tag to fail")
	}
}

func TestApplyLeavesTaggedScript(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OPENAI_APIKEY", "secret")
	t.Setenv("OPENAI_MODEL", "demo")
	src := "안녕하세요. [smile:900] [nod] 오늘은 새 기능을 소개할게요."
	out, changed, err := Apply(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if changed || out != src {
		t.Fatalf("changed=%v out=%q", changed, out)
	}
}

func TestApplyWithoutConfigKeepsPlainText(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")
	src := "안녕하세요 오늘은 새로운 기능을 소개할게요"
	out, changed, err := Apply(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if changed || out != src {
		t.Fatalf("changed=%v out=%q", changed, out)
	}
}

func TestApplyPartialConfigFails(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "https://llm.example/v1")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "demo")
	if _, _, err := Apply(context.Background(), "안녕하세요."); err == nil {
		t.Fatal("expected partial config to fail")
	}
}

func TestNewFromEnvRequiresSettings(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")
	if _, err := NewFromEnv(); err == nil {
		t.Fatal("expected missing settings")
	}
}
