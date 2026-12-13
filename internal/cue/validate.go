package cue

import (
	"fmt"
	"math"
)

var expressions = map[string]bool{
	"normal": true, "smile": true, "tsun": true, "shy": true,
	"wink": true, "surprised": true, "angry": true, "sleepy": true,
}

var motions = map[string]bool{
	"nod": true, "tilt": true, "breeze": true, "hop": true, "talk": true,
}

// Validate checks names, ranges, and timing against the server contract.
func Validate(sheet Sheet) error {
	if sheet.Version != 1 {
		return fmt.Errorf("unsupported cue sheet version %d", sheet.Version)
	}
	if sheet.Audio.Path == "" {
		return fmt.Errorf("audio.path is required")
	}
	switch sheet.LatePolicy {
	case "", LateFire, LateSkip:
	default:
		return fmt.Errorf("late_policy must be fire or skip")
	}
	switch sheet.Lipsync.Mode {
	case "", LipEnvelope, LipProcedural, LipOff:
	default:
		return fmt.Errorf("lipsync.mode must be envelope, procedural, or off")
	}
	if sheet.Lipsync.IntervalMS < 0 {
		return fmt.Errorf("lipsync.interval_ms must be positive")
	}
	if sheet.Lipsync.TTLMS != 0 && (sheet.Lipsync.TTLMS < 1 || sheet.Lipsync.TTLMS > 30000) {
		return fmt.Errorf("lipsync.ttl_ms must be between 1 and 30000")
	}
	if g := sheet.Lipsync.GainValue(); math.IsNaN(g) || math.IsInf(g, 0) || g < 0 {
		return fmt.Errorf("lipsync.gain must be a finite number >= 0")
	}
	if f := sheet.Lipsync.FormValue(); math.IsNaN(f) || math.IsInf(f, 0) || f < -1 || f > 1 {
		return fmt.Errorf("lipsync.form must be between -1 and 1")
	}
	for i, span := range sheet.Speech {
		if span.StartMS < 0 || span.EndMS <= span.StartMS {
			return fmt.Errorf("speech[%d] needs start_ms >= 0 and end_ms after start_ms", i)
		}
		if sheet.Audio.DurationMS > 0 && span.EndMS > sheet.Audio.DurationMS {
			return fmt.Errorf("speech[%d] ends after audio duration %d", i, sheet.Audio.DurationMS)
		}
	}
	for i, ev := range sheet.Cues {
		if err := validateEvent(ev, sheet.Audio.DurationMS); err != nil {
			return fmt.Errorf("cues[%d]: %w", i, err)
		}
	}
	return nil
}

func validateEvent(ev Event, durationMS int64) error {
	if ev.AtMS < 0 {
		return fmt.Errorf("at_ms must be >= 0")
	}
	if durationMS > 0 && ev.AtMS > durationMS {
		return fmt.Errorf("at_ms %d is after audio duration %d", ev.AtMS, durationMS)
	}
	switch ev.Do {
	case "expression":
		if !expressions[ev.Name] {
			return fmt.Errorf("unknown expression %q", ev.Name)
		}
		if ev.DurationMS != nil && *ev.DurationMS == 0 {
			return fmt.Errorf("duration_ms must be > 0")
		}
	case "motion":
		if !motions[ev.Name] {
			return fmt.Errorf("unknown motion %q", ev.Name)
		}
	case "pointer":
		if ev.Clear {
			return nil
		}
		if ev.NX == nil || ev.NY == nil {
			return fmt.Errorf("pointer needs nx and ny, or clear")
		}
		if err := unitRange("nx", *ev.NX); err != nil {
			return err
		}
		if err := unitRange("ny", *ev.NY); err != nil {
			return err
		}
	case "reset":
	default:
		return fmt.Errorf("unknown cue action %q", ev.Do)
	}
	return nil
}

func unitRange(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < -1 || v > 1 {
		return fmt.Errorf("%s must be between -1 and 1", name)
	}
	return nil
}

// KnownExpression reports whether name is a Ravatar expression.
func KnownExpression(name string) bool { return expressions[name] }

// KnownMotion reports whether name is a Ravatar motion.
func KnownMotion(name string) bool { return motions[name] }
