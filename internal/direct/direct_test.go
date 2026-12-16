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
	if _, err := chatURL("ftp://llm.example/v1"); err == nil {
		t.Fatal("expected non-http(s) endpoint to fail")
	}
}

func TestModelsURL(t *testing.T) {
	cases := map[string]string{
		"https://api.openai.com/v1":               "https://api.openai.com/v1/models",
		"https://llm.example":                     "https://llm.example/v1/models",
		"https://llm.example/v1/chat/completions": "https://llm.example/v1/models",
		"https://llm.example/openai/v1/":          "https://llm.example/openai/v1/models",
	}
	for in, want := range cases {
		got, err := modelsURL(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got != want {
			t.Fatalf("%s: got %s want %s", in, got, want)
		}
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

func TestAnnotateTemperatureHandling(t *testing.T) {
	t.Run("terra omits temperature", func(t *testing.T) {
		var payload map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read: %v", err)
			}
			if err := json.Unmarshal(raw, &payload); err != nil {
				t.Errorf("decode: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{"content": "[smile:900] 안녕하세요."},
				}},
			})
		}))
		defer srv.Close()

		client := &Client{Endpoint: srv.URL + "/v1", APIKey: "test-key", Model: DefaultModel, HTTP: srv.Client()}
		if _, err := client.Annotate(context.Background(), "안녕하세요."); err != nil {
			t.Fatal(err)
		}
		if _, ok := payload["temperature"]; ok {
			t.Fatalf("expected %s to omit temperature, got %v", DefaultModel, payload["temperature"])
		}
	})

	t.Run("non-reasoning model sends temperature", func(t *testing.T) {
		var payload map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read: %v", err)
			}
			if err := json.Unmarshal(raw, &payload); err != nil {
				t.Errorf("decode: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{"content": "[smile:900] 안녕하세요."},
				}},
			})
		}))
		defer srv.Close()

		client := &Client{Endpoint: srv.URL + "/v1", APIKey: "test-key", Model: "demo-model", HTTP: srv.Client()}
		if _, err := client.Annotate(context.Background(), "안녕하세요."); err != nil {
			t.Fatal(err)
		}
		temp, ok := payload["temperature"].(float64)
		if !ok || temp != 0.2 {
			t.Fatalf("expected temperature=0.2, got %v", payload["temperature"])
		}
	})
}

func TestApplyLeavesTaggedScript(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")
	src := "안녕하세요. [smile:900] [nod] 오늘은 새 기능을 소개할게요."
	out, changed, err := Apply(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if changed || out != src {
		t.Fatalf("changed=%v out=%q", changed, out)
	}
}

func TestApplyWithoutAPIKeyFails(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")
	if _, _, err := Apply(context.Background(), "안녕하세요 오늘은 새로운 기능을 소개할게요"); err == nil {
		t.Fatal("expected missing OPENAI_APIKEY to fail")
	}
}

func TestApplyInvalidEndpointFails(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "not-a-url")
	t.Setenv("OPENAI_APIKEY", "secret")
	t.Setenv("OPENAI_MODEL", "")
	if _, _, err := Apply(context.Background(), "안녕하세요."); err == nil {
		t.Fatal("expected invalid endpoint to fail")
	}
}

func TestNewFromEnvDefaults(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "secret-key")
	t.Setenv("OPENAI_MODEL", "")
	client, err := NewFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if client.Endpoint != DefaultEndpoint {
		t.Fatalf("endpoint = %q want %q", client.Endpoint, DefaultEndpoint)
	}
	if client.Model != DefaultModel {
		t.Fatalf("model = %q want %q", client.Model, DefaultModel)
	}
	if client.APIKey != "secret-key" {
		t.Fatalf("api key = %q", client.APIKey)
	}
}

func TestNewFromEnvRequiresAPIKey(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")
	t.Setenv("OPENAPI_APIKEY", "wrong-var-secret")
	_, err := NewFromEnv()
	if err == nil {
		t.Fatal("expected missing OPENAI_APIKEY error")
	}
	if !strings.Contains(err.Error(), "OPENAPI_APIKEY") {
		t.Fatalf("expected OPENAPI_APIKEY hint, got %v", err)
	}
	if strings.Contains(err.Error(), "wrong-var-secret") {
		t.Fatalf("error leaked secret: %v", err)
	}
}

func TestNewFromEnvRejectsInvalidEndpoint(t *testing.T) {
	t.Setenv("OPENAI_APIKEY", "secret")
	t.Setenv("OPENAI_MODEL", "")
	for _, ep := range []string{"ftp://llm.example/v1", "/relative/path", "not a url"} {
		t.Setenv("OPENAI_ENDPOINT", ep)
		if _, err := NewFromEnv(); err == nil {
			t.Fatalf("expected endpoint %q to fail", ep)
		}
	}
}

func TestNewFromEnvRejectsInvalidModel(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "secret")
	t.Setenv("OPENAI_MODEL", "gpt 6")
	if _, err := NewFromEnv(); err == nil {
		t.Fatal("expected whitespace model to fail")
	}
}

func TestClientCheck(t *testing.T) {
	t.Run("200 single model", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/models/gpt-6.1-terra" {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"id":"gpt-6.1-terra"}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		c := &Client{Endpoint: srv.URL + "/v1", APIKey: "sk-test", Model: DefaultModel, HTTP: srv.Client()}
		if err := c.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("401 auth redacts key", func(t *testing.T) {
		secret := "sk-super-secret-value"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid key ` + secret + `"}}`))
		}))
		defer srv.Close()

		c := &Client{Endpoint: srv.URL + "/v1", APIKey: secret, Model: DefaultModel, HTTP: srv.Client()}
		err := c.Check(context.Background())
		if err == nil {
			t.Fatal("expected 401 error")
		}
		if !strings.Contains(err.Error(), "401") {
			t.Fatalf("expected 401 auth error, got: %v", err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked secret: %v", err)
		}
	})

	t.Run("404 single falls back to list match", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/models/gpt-6.1-terra":
				w.WriteHeader(http.StatusNotFound)
			case "/v1/models":
				_, _ = w.Write([]byte(`{"data":[{"id":"other"},{"id":"gpt-6.1-terra"}]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		c := &Client{Endpoint: srv.URL + "/v1", APIKey: "sk-test", Model: DefaultModel, HTTP: srv.Client()}
		if err := c.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("404 single falls back to list miss", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/models/gpt-6.1-terra":
				w.WriteHeader(http.StatusNotFound)
			case "/v1/models":
				_, _ = w.Write([]byte(`{"data":[{"id":"other"}]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		c := &Client{Endpoint: srv.URL + "/v1", APIKey: "sk-test", Model: DefaultModel, HTTP: srv.Client()}
		err := c.Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("expected missing model error, got %v", err)
		}
	})

	t.Run("404 list falls back to chat completions", func(t *testing.T) {
		var sawChat bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/models/gpt-6.1-terra", "/v1/models":
				w.WriteHeader(http.StatusNotFound)
			case "/v1/chat/completions":
				sawChat = true
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{
						"message": map[string]any{"content": "OK"},
					}},
				})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		c := &Client{Endpoint: srv.URL + "/v1", APIKey: "sk-test", Model: DefaultModel, HTTP: srv.Client()}
		if err := c.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !sawChat {
			t.Fatal("expected chat/completions fallback")
		}
	})
}
