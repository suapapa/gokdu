package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/cue"
)

func writeTestWAV(t *testing.T, dir string) string {
	t.Helper()
	pcm := audio.PCM{SampleRate: 16000, Channels: 1, Samples: make([]int16, 16000)}
	for i := range pcm.Samples {
		pcm.Samples[i] = 4000
	}
	path := filepath.Join(dir, "take.wav")
	if err := audio.WriteWAV(path, pcm); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCmdPlanWithText(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")

	dir := t.TempDir()
	wavPath := writeTestWAV(t, dir)
	outPath := filepath.Join(dir, "sheet.yaml")

	err := cmdPlan(context.Background(), []string{
		"--text", "[smile:900] 안녕하세요.",
		"--audio", wavPath,
		"-o", outPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	sheet, err := cue.Load(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Audio.Path != "take.wav" {
		t.Fatalf("audio path = %q", sheet.Audio.Path)
	}
	if len(sheet.Cues) < 2 {
		t.Fatalf("cues = %+v", sheet.Cues)
	}
}

func TestCmdPlanWithScript(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")

	dir := t.TempDir()
	wavPath := writeTestWAV(t, dir)
	scriptPath := filepath.Join(dir, "line.txt")
	if err := os.WriteFile(scriptPath, []byte("[nod] 반가워요."), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "sheet.yaml")

	err := cmdPlan(context.Background(), []string{
		"--script", scriptPath,
		"--audio", wavPath,
		"-o", outPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := cue.Load(outPath); err != nil {
		t.Fatal(err)
	}
}

func TestCmdPlanFlagValidation(t *testing.T) {
	dir := t.TempDir()
	wavPath := writeTestWAV(t, dir)
	outPath := filepath.Join(dir, "sheet.yaml")

	cases := [][]string{
		{"--audio", wavPath, "-o", outPath},
		{"--script", "a.txt", "--text", "hello", "--audio", wavPath, "-o", outPath},
		{"--text", "hello", "-o", outPath},
		{"--text", "hello", "--audio", wavPath},
	}
	for _, args := range cases {
		if err := cmdPlan(context.Background(), args); err == nil {
			t.Fatalf("expected error for args %v", args)
		}
	}
}

func TestCmdPlanPlainTextFailsWithoutCueSheetOnInvalidOpenAI(t *testing.T) {
	dir := t.TempDir()
	wavPath := writeTestWAV(t, dir)

	t.Run("missing api key", func(t *testing.T) {
		t.Setenv("OPENAI_ENDPOINT", "")
		t.Setenv("OPENAI_APIKEY", "")
		t.Setenv("OPENAI_MODEL", "")
		outPath := filepath.Join(dir, "missing-key.yaml")
		if err := cmdPlan(context.Background(), []string{"--text", "안녕하세요.", "--audio", wavPath, "-o", outPath}); err == nil {
			t.Fatal("expected error without OPENAI_APIKEY")
		}
		if _, err := os.Stat(outPath); !os.IsNotExist(err) {
			t.Fatalf("cue sheet %s should not exist", outPath)
		}
	})

	t.Run("invalid endpoint", func(t *testing.T) {
		t.Setenv("OPENAI_ENDPOINT", "not-a-url")
		t.Setenv("OPENAI_APIKEY", "secret")
		t.Setenv("OPENAI_MODEL", "")
		outPath := filepath.Join(dir, "bad-endpoint.yaml")
		if err := cmdPlan(context.Background(), []string{"--text", "안녕하세요.", "--audio", wavPath, "-o", outPath}); err == nil {
			t.Fatal("expected error with invalid OPENAI_ENDPOINT")
		}
		if _, err := os.Stat(outPath); !os.IsNotExist(err) {
			t.Fatalf("cue sheet %s should not exist", outPath)
		}
	})

	t.Run("openai 401", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
		}))
		defer srv.Close()

		t.Setenv("OPENAI_ENDPOINT", srv.URL+"/v1")
		t.Setenv("OPENAI_APIKEY", "bad-secret")
		t.Setenv("OPENAI_MODEL", "demo-model")
		outPath := filepath.Join(dir, "auth-fail.yaml")
		err := cmdPlan(context.Background(), []string{"--text", "안녕하세요.", "--audio", wavPath, "-o", outPath})
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("expected OpenAI 401 error, got %v", err)
		}
		if _, err := os.Stat(outPath); !os.IsNotExist(err) {
			t.Fatalf("cue sheet %s should not exist", outPath)
		}
	})
}

func TestCmdPlanSRTFailsWithoutCueSheetOnMissingAPIKey(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")

	dir := t.TempDir()
	wavPath := writeTestWAV(t, dir)
	srtPath := filepath.Join(dir, "talk.srt")
	if err := os.WriteFile(srtPath, []byte("1\n00:00:00,000 --> 00:00:01,000\n안녕하세요.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "srt.yaml")
	if err := cmdPlan(context.Background(), []string{"--script", srtPath, "--audio", wavPath, "-o", outPath}); err == nil {
		t.Fatal("expected srt plan error without OPENAI_APIKEY")
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("cue sheet %s should not exist", outPath)
	}
}

func TestCmdSheetPlainTextFailsWithoutCueSheetOnMissingAPIKey(t *testing.T) {
	t.Setenv("OPENAI_ENDPOINT", "")
	t.Setenv("OPENAI_APIKEY", "")
	t.Setenv("OPENAI_MODEL", "")
	t.Setenv("TTS_API_KEY", "dummy-tts")

	t.Run("explicit out-dir", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "out")
		if err := cmdSheet(context.Background(), []string{"--text", "안녕하세요.", "--out-dir", outDir}); err == nil {
			t.Fatal("expected error without OPENAI_APIKEY")
		}
		if _, err := os.Stat(outDir); !os.IsNotExist(err) {
			t.Fatalf("outDir %s should not have been created", outDir)
		}
	})

	t.Run("temp dir cleaned up", func(t *testing.T) {
		tmpRoot := t.TempDir()
		t.Setenv("TMPDIR", tmpRoot)
		if err := cmdSheet(context.Background(), []string{"--text", "안녕하세요."}); err == nil {
			t.Fatal("expected error without OPENAI_APIKEY")
		}
		entries, err := os.ReadDir(tmpRoot)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected temp dir to be cleaned up, found %v", entries)
		}
	})
}
