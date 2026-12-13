package cue

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValidateAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "show.yaml")
	src := []byte(`
version: 1
audio:
  path: take.wav
  duration_ms: 1000
cues:
  - at_ms: 10
    do: expression
    name: smile
    duration_ms: 900
  - at_ms: 20
    do: motion
    name: nod
`)
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	sheet, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(sheet); err != nil {
		t.Fatal(err)
	}
	if sheet.Avatar.Addr != DefaultAddr || sheet.Lipsync.Mode != LipEnvelope {
		t.Fatalf("defaults = %+v %+v", sheet.Avatar, sheet.Lipsync)
	}
	out := filepath.Join(dir, "show.json")
	if err := Save(out, sheet); err != nil {
		t.Fatal(err)
	}
	again, err := Load(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Cues) != 2 || again.Cues[0].Name != "smile" {
		t.Fatalf("round trip = %+v", again.Cues)
	}
}

func TestValidateRejectsBadCue(t *testing.T) {
	zero := uint64(0)
	sheet := Sheet{
		Version: 1,
		Audio:   Audio{Path: "a.wav", DurationMS: 500},
		Cues:    []Event{{AtMS: 10, Do: "expression", Name: "smile", DurationMS: &zero}},
	}
	sheet.Normalize()
	if err := Validate(sheet); err == nil {
		t.Fatal("expected duration error")
	}
	sheet.Cues[0] = Event{AtMS: 10, Do: "expression", Name: "happy"}
	if err := Validate(sheet); err == nil {
		t.Fatal("expected unknown expression")
	}
	sheet.Cues[0] = Event{AtMS: 900, Do: "motion", Name: "nod"}
	if err := Validate(sheet); err == nil {
		t.Fatal("expected late cue error")
	}
}
