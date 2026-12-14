package plan

import (
	"context"
	"testing"
	"time"

	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/cue"
	"github.com/suapapa/guppet/internal/srt"
)

type stubDirector struct {
	events []cue.Event
}

func (s stubDirector) DirectCues(context.Context, []srt.Cue, int64) ([]cue.Event, error) {
	return s.events, nil
}

func TestFromSRTBuildsRecordingSheet(t *testing.T) {
	smile := uint64(1600)
	nod := uint64(1500)
	late := uint64(400)
	sheet, err := FromSRT(context.Background(), SRTInput{
		ID:        "talk",
		Source:    "1\n00:00:00,500 --> 00:00:01,500\n안녕하세요.\n\n2\n00:00:02,000 --> 00:00:03,000\n소개합니다.\n",
		AudioPath: "take.wav",
		PCM:       audio.PCM{SampleRate: 1000, Channels: 1, Samples: make([]int16, 4000)},
		Addr:      "127.0.0.1:7781",
		Director: stubDirector{events: []cue.Event{
			{AtMS: -20, Do: "expression", Name: "smile", DurationMS: &smile},
			{AtMS: 200, Do: "motion", Name: "nod", DurationMS: &nod},
			{AtMS: 3900, Do: "expression", Name: "surprised", DurationMS: &late},
			{AtMS: 5000, Do: "motion", Name: "hop", DurationMS: &late},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sheet.Record || sheet.Audio.DurationMS != 4000 || len(sheet.Speech) != 2 {
		t.Fatalf("sheet = %+v", sheet)
	}
	if sheet.Speech[0].StartMS != 500 || sheet.Speech[1].EndMS != 3000 {
		t.Fatalf("speech = %+v", sheet.Speech)
	}
	var sawSmile, sawClamp, sawLate bool
	for _, ev := range sheet.Cues {
		if ev.Name == "smile" {
			sawSmile = true
			if ev.AtMS != 0 || ev.DurationMS == nil || *ev.DurationMS != 900 {
				t.Fatalf("smile = %+v", ev)
			}
		}
		if ev.Name == "surprised" {
			sawClamp = true
			if ev.DurationMS == nil || *ev.DurationMS != 100 {
				t.Fatalf("surprised = %+v", ev)
			}
		}
		if ev.Name == "hop" {
			sawLate = true
		}
	}
	if !sawSmile || !sawClamp || sawLate {
		t.Fatalf("cues = %+v", sheet.Cues)
	}
	if err := cue.Validate(sheet); err != nil {
		t.Fatal(err)
	}
	_ = time.Second
}

func TestFromSRTRejectsBadSubtitle(t *testing.T) {
	_, err := FromSRT(context.Background(), SRTInput{
		Source:   "1\nnot a time\nhello\n",
		PCM:      audio.PCM{SampleRate: 1000, Channels: 1, Samples: make([]int16, 1000)},
		Director: stubDirector{},
	})
	if err == nil {
		t.Fatal("expected parse error")
	}
}

func TestFromSRTRequiresDirector(t *testing.T) {
	_, err := FromSRT(context.Background(), SRTInput{Source: "1\n00:00:00,000 --> 00:00:01,000\n안녕\n"})
	if err == nil {
		t.Fatal("expected missing director error")
	}
}
