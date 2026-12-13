package plan

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/cue"
)

func TestRulesPlanPlacesTags(t *testing.T) {
	pcm := tonePCM(16000, 2*16000)
	sheet, err := Rules{}.Plan(context.Background(), Input{
		ID:        "demo",
		Script:    "안녕하세요. [smile:900] [nod] 오늘은 소개할게요.",
		AudioPath: "take.wav",
		PCM:       pcm,
		Addr:      cue.DefaultAddr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cue.Validate(sheet); err != nil {
		t.Fatal(err)
	}
	var smile, nod bool
	for _, ev := range sheet.Cues {
		if ev.Name == "smile" {
			smile = true
			if ev.DurationMS == nil || *ev.DurationMS != 900 {
				t.Fatalf("smile = %+v", ev)
			}
		}
		if ev.Name == "nod" {
			nod = true
		}
	}
	if !smile || !nod {
		t.Fatalf("cues = %+v", sheet.Cues)
	}
	path := filepath.Join(t.TempDir(), "out.yaml")
	if err := cue.Save(path, sheet); err != nil {
		t.Fatal(err)
	}
}

func TestRulesPlanGreetsAndNods(t *testing.T) {
	sheet, err := Rules{}.Plan(context.Background(), Input{
		ID:        "hello",
		Script:    "안녕하세요 오늘은 새로운 기능을 소개할게요",
		AudioPath: "take.wav",
		PCM:       tonePCM(16000, 3*16000),
		Addr:      cue.DefaultAddr,
	})
	if err != nil {
		t.Fatal(err)
	}
	var smile, nod bool
	for _, ev := range sheet.Cues {
		if ev.Name == "smile" {
			smile = true
		}
		if ev.Name == "nod" {
			nod = true
		}
	}
	if !smile || !nod {
		t.Fatalf("cues = %+v", sheet.Cues)
	}
}

func tonePCM(rate, frames int) audio.PCM {
	samples := make([]int16, frames)
	for i := range samples {
		samples[i] = int16(8000 * math.Sin(float64(i)/8))
	}
	return audio.PCM{SampleRate: rate, Channels: 1, Samples: samples}
}
