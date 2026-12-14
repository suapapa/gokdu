package main

import (
	"context"
	"os"
	"path/filepath"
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
