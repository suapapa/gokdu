// Package plan builds cue sheets from scripts and audio timing.
package plan

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/suapapa/guppet/internal/align"
	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/cue"
	"github.com/suapapa/guppet/internal/debuglog"
	"github.com/suapapa/guppet/internal/script"
)

// Input is the material a planner uses to build a sheet.
type Input struct {
	ID        string
	Script    string
	AudioPath string
	PCM       audio.PCM
	Addr      string
}

// Planner creates a cue sheet.
type Planner interface {
	Plan(ctx context.Context, in Input) (cue.Sheet, error)
}

// Rules plans from explicit tags, then fills untagged sentences with light motion.
type Rules struct{}

// Plan implements Planner.
func (Rules) Plan(ctx context.Context, in Input) (cue.Sheet, error) {
	if err := ctx.Err(); err != nil {
		return cue.Sheet{}, err
	}
	doc, err := script.Parse(in.Script)
	if err != nil {
		return cue.Sheet{}, err
	}
	if len(doc.Sentences) == 0 {
		return cue.Sheet{}, fmt.Errorf("script has no spoken sentences")
	}
	debuglog.Debugf("plan sentences=%d spoken=%q", len(doc.Sentences), doc.Spoken)
	for i, sentence := range doc.Sentences {
		debuglog.Debugf("plan sentence %d text=%q tags=%d", i, sentence.Text, len(sentence.Tags))
	}
	duration := in.PCM.Duration()
	weights := make([]int, len(doc.Sentences))
	for i, s := range doc.Sentences {
		weights[i] = utf8.RuneCountInString(strings.TrimSpace(s.Text))
	}
	spans := align.Spans(weights, align.SpeechRegions(in.PCM), duration)

	sheet := cue.Sheet{
		Version: 1,
		ID:      in.ID,
		Audio: cue.Audio{
			Path:       in.AudioPath,
			DurationMS: duration.Milliseconds(),
		},
		Avatar: cue.Avatar{Addr: in.Addr},
		Lipsync: cue.Lipsync{
			Mode:       cue.LipEnvelope,
			IntervalMS: 30,
			TTLMS:      150,
		},
		LatePolicy: cue.LateFire,
		Cues: []cue.Event{{
			AtMS: 0,
			Do:   "expression",
			Name: "normal",
		}},
	}

	var lastMotion time.Duration = -time.Second * 10
	for i, sentence := range doc.Sentences {
		span := spans[i]
		spoken := utf8.RuneCountInString(sentence.Text)
		if spoken < 1 {
			spoken = 1
		}
		hasMotion := false
		hasExpression := false
		for _, tag := range sentence.Tags {
			at := place(span, tag.Index, spoken)
			ev, err := eventFromTag(tag, at)
			if err != nil {
				return cue.Sheet{}, err
			}
			sheet.Cues = append(sheet.Cues, ev)
			if ev.Do == "motion" {
				hasMotion = true
				lastMotion = time.Duration(ev.AtMS) * time.Millisecond
			}
			if ev.Do == "expression" {
				hasExpression = true
			}
		}
		if !hasExpression {
			if cueEvent, ok := expressionFor(sentence.Text, span); ok {
				sheet.Cues = append(sheet.Cues, cueEvent)
			}
		}
		if !hasMotion {
			if cueEvent, ok := motionFor(sentence.Text, span); ok {
				sheet.Cues = append(sheet.Cues, cueEvent)
				hasMotion = true
				lastMotion = time.Duration(cueEvent.AtMS) * time.Millisecond
			}
		}
		if !hasMotion {
			at := span.End - 120*time.Millisecond
			if at < span.Start {
				at = span.Start
			}
			if at-lastMotion >= 1500*time.Millisecond {
				sheet.Cues = append(sheet.Cues, cue.Event{
					AtMS: at.Milliseconds(),
					Do:   "motion",
					Name: "nod",
					Note: "untagged sentence",
				})
				lastMotion = at
			}
		}
		_ = hasExpression
		if endsQuestion(sentence.Text) && !hasMotion {
			at := span.Start + 80*time.Millisecond
			sheet.Cues = append(sheet.Cues, cue.Event{
				AtMS: at.Milliseconds(),
				Do:   "motion",
				Name: "tilt",
				Note: "question",
			})
			lastMotion = at
		}
	}
	if duration > 0 {
		end := duration.Milliseconds() - 80
		if end < 0 {
			end = 0
		}
		sheet.Cues = append(sheet.Cues, cue.Event{AtMS: end, Do: "expression", Name: "normal"})
	}
	sheet.Normalize()
	if err := cue.Validate(sheet); err != nil {
		return cue.Sheet{}, err
	}
	return sheet, nil
}

func place(span align.Region, index, spoken int) time.Duration {
	if index < 0 {
		index = 0
	}
	if index > spoken {
		index = spoken
	}
	frac := float64(index) / float64(spoken)
	at := span.Start + time.Duration(float64(span.End-span.Start)*frac)
	if at < 0 {
		return 0
	}
	return at
}

func eventFromTag(tag script.Tag, at time.Duration) (cue.Event, error) {
	ev := cue.Event{AtMS: at.Milliseconds(), Name: tag.Name}
	switch {
	case tag.Name == "look":
		nx, ny, err := parseLook(tag.Arg)
		if err != nil {
			return cue.Event{}, err
		}
		ev.Do = "pointer"
		ev.Name = ""
		ev.NX = &nx
		ev.NY = &ny
		return ev, nil
	case cue.KnownExpression(tag.Name):
		ev.Do = "expression"
		if tag.Name == "smile" && tag.Arg == "" {
			d := uint64(900)
			ev.DurationMS = &d
			return ev, nil
		}
		if tag.Arg != "" {
			ms, err := strconv.ParseUint(tag.Arg, 10, 64)
			if err != nil || ms == 0 {
				return cue.Event{}, fmt.Errorf("tag [%s:%s] needs a positive duration", tag.Name, tag.Arg)
			}
			ev.DurationMS = &ms
		} else if tag.Name != "normal" {
			d := uint64(1200)
			ev.DurationMS = &d
		}
		return ev, nil
	case cue.KnownMotion(tag.Name):
		ev.Do = "motion"
		return ev, nil
	default:
		return cue.Event{}, fmt.Errorf("unknown tag [%s]", tag.Name)
	}
}

func parseLook(arg string) (float64, float64, error) {
	if arg == "" {
		return 0, 0, fmt.Errorf("tag [look] needs nx,ny")
	}
	parts := strings.Split(arg, ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("tag [look:%s] needs nx,ny", arg)
	}
	nx, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	ny, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("tag [look:%s] needs numeric nx,ny", arg)
	}
	return nx, ny, nil
}

func expressionFor(text string, span align.Region) (cue.Event, bool) {
	name := ""
	switch {
	case containsAny(text, "안녕", "반갑", "고마", "감사"):
		name = "smile"
	case containsAny(text, "미안", "죄송"):
		name = "shy"
	case containsAny(text, "화나", "짜증"):
		name = "angry"
	}
	if name == "" {
		return cue.Event{}, false
	}
	at := span.Start + 120*time.Millisecond
	if at > span.End {
		at = span.Start
	}
	d := uint64(900)
	return cue.Event{AtMS: at.Milliseconds(), Do: "expression", Name: name, DurationMS: &d, Note: "script"}, true
}

func motionFor(text string, span align.Region) (cue.Event, bool) {
	if !containsAny(text, "소개", "설명") {
		return cue.Event{}, false
	}
	at := span.Start + (span.End-span.Start)*6/10
	return cue.Event{AtMS: at.Milliseconds(), Do: "motion", Name: "nod", Note: "script"}, true
}

func containsAny(text string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}

func endsQuestion(text string) bool {
	text = strings.TrimSpace(text)
	return strings.HasSuffix(text, "?") || strings.HasSuffix(text, "？")
}
