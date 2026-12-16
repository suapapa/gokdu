package doctor

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suapapa/guppet/internal/direct"
)

func okRunner(t *testing.T, env map[string]string) Runner {
	t.Helper()
	repo := t.TempDir()
	scriptDir := filepath.Join(repo, "skills", "record-ravatar", "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scriptDir, "record-ravatar.py"), []byte("#!/usr/bin/env python3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Runner{
		CheckRavatar: func(ctx context.Context, addr string) (RavatarInfo, error) {
			return RavatarInfo{
				Addr:      addr,
				Status:    "ok",
				Version:   "0.1.0",
				Character: "go-gopher",
				Headless:  false,
				HasToken:  env["RAVATAR_API_TOKEN"] != "",
			}, nil
		},
		CheckOpenAI: func(ctx context.Context, client *direct.Client) error {
			return nil
		},
		CheckTTS: func(ctx context.Context, rawURL string) error {
			return nil
		},
		LookPath: func(file string) (string, error) {
			return "/usr/bin/" + file, nil
		},
		Stat: os.Stat,
		ProbeMacRecording: func(ctx context.Context) (MacProbeResult, error) {
			return MacProbeResult{
				ScreenCaptureAccess: true,
				Windows: []macWindow{
					{ID: 42, PID: 1001, Owner: "ravatar", Name: "Ravatar", Width: 800, Height: 600},
				},
			}, nil
		},
		ProcessArgs: func(ctx context.Context, pids []int) (map[int][]string, error) {
			return map[int][]string{1001: {"./ravatar"}}, nil
		},
		GOOS: "darwin",
		Getenv: func(k string) string {
			return env[k]
		},
	}
}

func TestRunnerAllOKAndNoSecretLeak(t *testing.T) {
	env := map[string]string{
		"OPENAI_APIKEY":     "secret-openai-xyz",
		"TTS_API_KEY":       "secret-tts-xyz",
		"RAVATAR_API_TOKEN": "secret-ravatar-xyz",
	}
	runner := okRunner(t, env)
	repo := t.TempDir()
	scriptPath := filepath.Join(repo, recorderRelPath)
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptPath, []byte("#!/usr/bin/env python3\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	report := runner.Run(context.Background(), Options{RepoRoot: repo})
	if !report.OK() || report.FailedCount() != 0 {
		t.Fatalf("expected OK report, got %+v", report)
	}

	var buf bytes.Buffer
	if err := report.Write(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, secret := range []string{"secret-openai-xyz", "secret-tts-xyz", "secret-ravatar-xyz"} {
		if strings.Contains(out, secret) {
			t.Fatalf("report leaked secret %q:\n%s", secret, out)
		}
	}
	for _, want := range []string{"[OK]", "ravatar", "openai", "https://api.openai.com/v1 (default)", "gpt-6.1-terra (default)", "tts", "record"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestRunnerIndividualFailures(t *testing.T) {
	baseEnv := func() map[string]string {
		return map[string]string{
			"OPENAI_APIKEY": "secret-openai",
			"TTS_API_KEY":   "secret-tts",
		}
	}

	t.Run("ravatar down", func(t *testing.T) {
		env := baseEnv()
		r := okRunner(t, env)
		r.CheckRavatar = func(ctx context.Context, addr string) (RavatarInfo, error) {
			return RavatarInfo{Addr: addr}, errors.New("connection refused")
		}
		rep := r.Run(context.Background(), Options{})
		if rep.OK() || rep.Checks[0].Status != StatusFail {
			t.Fatalf("expected ravatar failure, got %+v", rep.Checks[0])
		}
	})

	t.Run("openai missing with OPENAPI typo hint", func(t *testing.T) {
		env := map[string]string{
			"OPENAPI_APIKEY":   "typo-secret",
			"OPENAPI_ENDPOINT": "https://example.invalid/v1",
			"TTS_API_KEY":      "secret-tts",
		}
		r := okRunner(t, env)
		rep := r.Run(context.Background(), Options{})
		if rep.OK() || rep.Checks[1].Status != StatusFail {
			t.Fatalf("expected openai failure, got %+v", rep.Checks[1])
		}
		if !strings.Contains(rep.Checks[1].Hint, "OPENAPI_APIKEY") {
			t.Fatalf("expected OPENAPI typo hint, got %q", rep.Checks[1].Hint)
		}
		if strings.Contains(rep.Checks[1].Detail+rep.Checks[1].Hint, "typo-secret") {
			t.Fatalf("leaked typo secret")
		}
	})

	t.Run("tts unreachable", func(t *testing.T) {
		env := baseEnv()
		r := okRunner(t, env)
		r.CheckTTS = func(ctx context.Context, rawURL string) error {
			return errors.New("dial tcp timeout")
		}
		rep := r.Run(context.Background(), Options{})
		if rep.OK() || rep.Checks[2].Status != StatusFail {
			t.Fatalf("expected tts failure, got %+v", rep.Checks[2])
		}
	})

	t.Run("record headless hint", func(t *testing.T) {
		env := baseEnv()
		r := okRunner(t, env)
		r.CheckRavatar = func(ctx context.Context, addr string) (RavatarInfo, error) {
			return RavatarInfo{Addr: addr, Status: "ok", Version: "0.1.0", Character: "go-gopher", Headless: true}, nil
		}
		r.ProbeMacRecording = func(ctx context.Context) (MacProbeResult, error) {
			return MacProbeResult{ScreenCaptureAccess: false, Windows: nil}, nil
		}
		rep := r.Run(context.Background(), Options{})
		rec := rep.Checks[3]
		if rec.Status != StatusFail {
			t.Fatalf("expected record failure, got %+v", rec)
		}
		if !strings.Contains(rec.Detail, "headless=true") || !strings.Contains(rec.Hint, "headless") {
			t.Fatalf("expected headless hint, got detail=%q hint=%q", rec.Detail, rec.Hint)
		}
	})

	t.Run("non-darwin os", func(t *testing.T) {
		env := baseEnv()
		r := okRunner(t, env)
		r.GOOS = "linux"
		rep := r.Run(context.Background(), Options{})
		rec := rep.Checks[3]
		if rec.Status != StatusFail || !strings.Contains(rec.Detail, "macOS required") {
			t.Fatalf("expected macOS required failure, got %+v", rec)
		}
	})

	t.Run("missing binary", func(t *testing.T) {
		env := baseEnv()
		r := okRunner(t, env)
		r.LookPath = func(file string) (string, error) {
			if file == "ffmpeg" {
				return "", errors.New("not found")
			}
			return "/usr/bin/" + file, nil
		}
		rep := r.Run(context.Background(), Options{})
		rec := rep.Checks[3]
		if rec.Status != StatusFail || !strings.Contains(rec.Detail, "missing(ffmpeg)") {
			t.Fatalf("expected missing ffmpeg failure, got %+v", rec)
		}
	})
}

func TestSelectRavatarWindow(t *testing.T) {
	windows := []macWindow{
		{ID: 0, PID: 10, Name: "Ravatar", Width: 800, Height: 600},
		{ID: 1, PID: 11, Name: "Ravatar", Width: 50, Height: 50},
		{ID: 2, PID: 12, Name: "Ravatar", Width: 900, Height: 900},
		{ID: 3, PID: 13, Name: "Other", Width: 1200, Height: 1200},
		{ID: 4, PID: 14, Name: "Ravatar", Width: 400, Height: 400},
		{ID: 5, PID: 15, Name: "Ravatar", Width: 600, Height: 500},
	}
	argsByPID := map[int][]string{
		12: {"./ravatar", "--ui-panel"},
		13: {"./ravatar"},
		14: {"./ravatar"},
		15: {"./ravatar"},
	}

	got, ok := selectRavatarWindow(windows, argsByPID)
	if !ok || got == nil {
		t.Fatal("expected a usable window")
	}
	if got.ID != 5 {
		t.Fatalf("expected window ID 5 (titled Ravatar with largest area excluding ui-panel), got %+v", got)
	}

	// Without any "Ravatar" titled window, largest usable area wins.
	got2, ok2 := selectRavatarWindow([]macWindow{
		{ID: 3, PID: 13, Name: "Other", Width: 500, Height: 400},
		{ID: 6, PID: 16, Name: "Sub", Width: 700, Height: 600},
	}, nil)
	if !ok2 || got2.ID != 6 {
		t.Fatalf("expected largest area window ID 6, got %+v", got2)
	}

	if w, ok := selectRavatarWindow([]macWindow{{ID: 2, PID: 12, Name: "Ravatar", Width: 800, Height: 600}}, argsByPID); ok || w != nil {
		t.Fatalf("expected --ui-panel window to be excluded, got %+v", w)
	}
}

func TestParsePSArgs(t *testing.T) {
	got := parsePSArgs("  123 ./ravatar --grpc-bind 127.0.0.1:7781\n  456 ./ravatar --ui-panel \n")
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if len(got[456]) != 2 || got[456][1] != "--ui-panel" {
		t.Fatalf("pid 456 = %+v", got[456])
	}
}
