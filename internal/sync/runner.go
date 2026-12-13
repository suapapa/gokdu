// Package sync schedules cue events against the audio playback clock.
package sync

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/avatar"
	"github.com/suapapa/guppet/internal/cue"
	"github.com/suapapa/guppet/internal/debuglog"
)

const lateLimit = 80 * time.Millisecond

// Options controls one playback run.
type Options struct {
	Log        io.Writer
	ResetAtEnd bool
}

// Runner fires sheet events from a playback clock.
type Runner struct {
	Avatar avatar.Client
	PCM    audio.PCM
}

// Run plays cues until the clock finishes.
func (r *Runner) Run(ctx context.Context, sheet cue.Sheet, clock audio.Clock, opt Options) error {
	sheet.Normalize()
	if err := cue.Validate(sheet); err != nil {
		return err
	}
	logw := opt.Log
	if logw == nil {
		logw = io.Discard
	}

	debuglog.Debugf("sync start cues=%d lipsync=%s", len(sheet.Cues), sheet.Lipsync.Mode)
	var lips avatar.LipStream
	if sheet.Lipsync.Mode == cue.LipEnvelope {
		var err error
		lips, err = r.Avatar.OpenLips(ctx)
		if err != nil {
			return fmt.Errorf("open lip stream: %w", err)
		}
		debuglog.Debugf("sync lip stream open")
		defer lips.Close()
	}
	if sheet.Lipsync.Mode == cue.LipProcedural {
		if err := r.Avatar.PlayMotion(ctx, "talk"); err != nil {
			return err
		}
	}

	next := 0
	interval := time.Duration(sheet.Lipsync.IntervalMS) * time.Millisecond
	var lastLip time.Duration = -interval
	form := sheet.Lipsync.FormValue()
	gain := sheet.Lipsync.GainValue()

	fireDue := func(pos time.Duration, flush bool) error {
		for next < len(sheet.Cues) {
			ev := sheet.Cues[next]
			at := time.Duration(ev.AtMS) * time.Millisecond
			if !flush && pos < at {
				return nil
			}
			late := pos - at
			next++
			if late > lateLimit {
				fmt.Fprintf(logw, "late cue at_ms=%d by %s\n", ev.AtMS, late.Round(time.Millisecond))
				if sheet.LatePolicy == cue.LateSkip {
					continue
				}
			}
			debuglog.Debugf("sync cue at_ms=%d pos_ms=%d do=%s name=%s", ev.AtMS, pos.Milliseconds(), ev.Do, ev.Name)
			if err := apply(ctx, r.Avatar, ev); err != nil {
				return fmt.Errorf("cue at_ms=%d: %w", ev.AtMS, err)
			}
		}
		return nil
	}

	sendLip := func(pos time.Duration) error {
		if lips == nil {
			return nil
		}
		if pos-lastLip < interval && lastLip >= 0 {
			return nil
		}
		lastLip = pos
		open := audio.MouthOpen(r.PCM.RMS(pos, interval), gain)
		if sheet.Record && !inSpeech(sheet.Speech, pos) {
			open = 0
		}
		return lips.Send(open, &form, sheet.Lipsync.TTLMS)
	}

	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-clock.Done():
			pos := clock.Position()
			debuglog.Debugf("sync clock done pos_ms=%d", pos.Milliseconds())
			if err := fireDue(pos, true); err != nil {
				return err
			}
			if lips != nil {
				if err := lips.Send(0, &form, sheet.Lipsync.TTLMS); err != nil {
					return err
				}
			}
			if opt.ResetAtEnd {
				return r.Avatar.SetExpression(ctx, "normal", nil)
			}
			return nil
		case <-ticker.C:
			pos := clock.Position()
			if err := fireDue(pos, false); err != nil {
				return err
			}
			if err := sendLip(pos); err != nil {
				return err
			}
		}
	}
}

func inSpeech(spans []cue.Span, pos time.Duration) bool {
	ms := pos.Milliseconds()
	for _, span := range spans {
		if ms >= span.StartMS && ms < span.EndMS {
			return true
		}
	}
	return false
}

func apply(ctx context.Context, av avatar.Client, ev cue.Event) error {
	switch ev.Do {
	case "expression":
		return av.SetExpression(ctx, ev.Name, ev.DurationMS)
	case "motion":
		return av.PlayMotion(ctx, ev.Name)
	case "pointer":
		nx, ny := 0.0, 0.0
		if ev.NX != nil {
			nx = *ev.NX
		}
		if ev.NY != nil {
			ny = *ev.NY
		}
		return av.SetPointer(ctx, nx, ny, ev.Clear)
	case "reset":
		return av.Reset(ctx)
	default:
		return fmt.Errorf("unknown action %s", ev.Do)
	}
}

// DryRun writes the commands a sheet would send.
func DryRun(w io.Writer, sheet cue.Sheet) {
	sheet.Normalize()
	fmt.Fprintf(w, "audio %s duration_ms=%d\n", sheet.Audio.Path, sheet.Audio.DurationMS)
	fmt.Fprintf(w, "lipsync mode=%s interval_ms=%d ttl_ms=%d\n", sheet.Lipsync.Mode, sheet.Lipsync.IntervalMS, sheet.Lipsync.TTLMS)
	for _, ev := range sheet.Cues {
		fmt.Fprintf(w, "at_ms=%d %s", ev.AtMS, ev.Do)
		if ev.Name != "" {
			fmt.Fprintf(w, " %s", ev.Name)
		}
		if ev.DurationMS != nil {
			fmt.Fprintf(w, " duration_ms=%d", *ev.DurationMS)
		}
		if ev.Do == "pointer" {
			if ev.Clear {
				fmt.Fprint(w, " clear")
			} else if ev.NX != nil && ev.NY != nil {
				fmt.Fprintf(w, " nx=%.2f ny=%.2f", *ev.NX, *ev.NY)
			}
		}
		fmt.Fprintln(w)
	}
}
