package plan

import (
	"context"
	"fmt"
	"sort"

	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/cue"
	"github.com/suapapa/guppet/internal/debuglog"
	"github.com/suapapa/guppet/internal/srt"
)

// Director places expression and motion cues for a subtitle timeline.
type Director interface {
	DirectCues(ctx context.Context, cues []srt.Cue, durationMS int64) ([]cue.Event, error)
}

// SRTInput is the material used to build a recording cue sheet.
type SRTInput struct {
	ID        string
	Source    string
	AudioPath string
	PCM       audio.PCM
	Addr      string
	Director  Director
}

// FromSRT builds a cue sheet whose timeline follows subtitle times and an existing recording.
func FromSRT(ctx context.Context, in SRTInput) (cue.Sheet, error) {
	if err := ctx.Err(); err != nil {
		return cue.Sheet{}, err
	}
	if in.Director == nil {
		return cue.Sheet{}, fmt.Errorf("srt planning requires OPENAI_ENDPOINT, OPENAI_APIKEY, and OPENAI_MODEL")
	}
	cues, err := srt.Parse(in.Source)
	if err != nil {
		return cue.Sheet{}, err
	}
	duration := in.PCM.Duration().Milliseconds()
	directed, err := in.Director.DirectCues(ctx, cues, duration)
	if err != nil {
		return cue.Sheet{}, err
	}
	events, err := sanitizeSRTCues(directed, duration)
	if err != nil {
		return cue.Sheet{}, err
	}
	sheet := cue.Sheet{
		Version: 1,
		ID:      in.ID,
		Audio: cue.Audio{
			Path:       in.AudioPath,
			DurationMS: duration,
		},
		Avatar: cue.Avatar{Addr: in.Addr},
		Lipsync: cue.Lipsync{
			Mode:       cue.LipEnvelope,
			IntervalMS: 30,
			TTLMS:      150,
		},
		LatePolicy: cue.LateFire,
		Record:     true,
		Speech:     speechSpans(cues, duration),
		Cues: append([]cue.Event{{
			AtMS: 0,
			Do:   "expression",
			Name: "normal",
		}}, events...),
	}
	if duration > 0 {
		end := duration - 80
		if end < 0 {
			end = 0
		}
		sheet.Cues = append(sheet.Cues, cue.Event{AtMS: end, Do: "expression", Name: "normal"})
	}
	sort.SliceStable(sheet.Cues, func(i, j int) bool {
		return sheet.Cues[i].AtMS < sheet.Cues[j].AtMS
	})
	sheet.Normalize()
	if err := cue.Validate(sheet); err != nil {
		return cue.Sheet{}, err
	}
	debuglog.Debugf("plan srt cues=%d duration_ms=%d", len(sheet.Cues), duration)
	return sheet, nil
}

func speechSpans(cues []srt.Cue, duration int64) []cue.Span {
	out := make([]cue.Span, 0, len(cues))
	for _, item := range cues {
		start := item.StartMS
		end := item.EndMS
		if start < 0 {
			start = 0
		}
		if duration > 0 && end > duration {
			end = duration
		}
		if duration > 0 && start >= duration {
			continue
		}
		if end <= start {
			continue
		}
		out = append(out, cue.Span{StartMS: start, EndMS: end})
	}
	return out
}

func sanitizeSRTCues(events []cue.Event, duration int64) ([]cue.Event, error) {
	out := make([]cue.Event, 0, len(events))
	for i, ev := range events {
		if ev.Do != "expression" && ev.Do != "motion" {
			return nil, fmt.Errorf("directed cue %d has unsupported action %q", i, ev.Do)
		}
		if ev.Do == "expression" && !cue.KnownExpression(ev.Name) {
			return nil, fmt.Errorf("directed cue %d has unknown expression %q", i, ev.Name)
		}
		if ev.Do == "motion" && (!cue.KnownMotion(ev.Name) || ev.Name == "talk") {
			return nil, fmt.Errorf("directed cue %d has unknown motion %q", i, ev.Name)
		}
		if ev.DurationMS == nil || *ev.DurationMS == 0 {
			return nil, fmt.Errorf("directed cue %d needs a positive duration_ms", i)
		}
		at := ev.AtMS
		if at < 0 {
			at = 0
		}
		if duration > 0 && at >= duration {
			continue
		}
		dur := *ev.DurationMS
		if ev.Do == "expression" && ev.Name == "smile" && dur > 900 {
			dur = 900
		}
		if duration > 0 && at+int64(dur) > duration {
			remain := duration - at
			if remain <= 0 {
				continue
			}
			dur = uint64(remain)
		}
		ev.AtMS = at
		ev.DurationMS = &dur
		out = append(out, ev)
	}
	return out, nil
}
