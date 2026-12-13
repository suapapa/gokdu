// Package cue loads, saves, and validates timeline cue sheets.
package cue

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	DefaultAddr = "127.0.0.1:9999"

	LateFire = "fire"
	LateSkip = "skip"

	LipEnvelope   = "envelope"
	LipProcedural = "procedural"
	LipOff        = "off"
)

// Sheet is a human-editable timeline of avatar cues.
type Sheet struct {
	Version    int     `json:"version" yaml:"version"`
	ID         string  `json:"id,omitempty" yaml:"id,omitempty"`
	Audio      Audio   `json:"audio" yaml:"audio"`
	Avatar     Avatar  `json:"avatar,omitempty" yaml:"avatar,omitempty"`
	Lipsync    Lipsync `json:"lipsync,omitempty" yaml:"lipsync,omitempty"`
	LatePolicy string  `json:"late_policy,omitempty" yaml:"late_policy,omitempty"`
	Record     bool    `json:"record,omitempty" yaml:"record,omitempty"`
	Speech     []Span  `json:"speech,omitempty" yaml:"speech,omitempty"`
	Cues       []Event `json:"cues" yaml:"cues"`
}

// Span is a subtitle interval on the audio timeline.
type Span struct {
	StartMS int64 `json:"start_ms" yaml:"start_ms"`
	EndMS   int64 `json:"end_ms" yaml:"end_ms"`
}

// Audio points at the file played with the sheet.
type Audio struct {
	Path       string `json:"path" yaml:"path"`
	DurationMS int64  `json:"duration_ms,omitempty" yaml:"duration_ms,omitempty"`
}

// Avatar selects the Ravatar target.
type Avatar struct {
	Addr      string `json:"addr,omitempty" yaml:"addr,omitempty"`
	Character string `json:"character,omitempty" yaml:"character,omitempty"`
}

// Lipsync controls mouth motion derived from the played audio.
type Lipsync struct {
	Mode       string   `json:"mode,omitempty" yaml:"mode,omitempty"`
	IntervalMS int      `json:"interval_ms,omitempty" yaml:"interval_ms,omitempty"`
	TTLMS      uint64   `json:"ttl_ms,omitempty" yaml:"ttl_ms,omitempty"`
	Gain       *float64 `json:"gain,omitempty" yaml:"gain,omitempty"`
	Form       *float64 `json:"form,omitempty" yaml:"form,omitempty"`
}

// Event is one timed avatar command.
type Event struct {
	AtMS       int64    `json:"at_ms" yaml:"at_ms"`
	Do         string   `json:"do" yaml:"do"`
	Name       string   `json:"name,omitempty" yaml:"name,omitempty"`
	DurationMS *uint64  `json:"duration_ms,omitempty" yaml:"duration_ms,omitempty"`
	NX         *float64 `json:"nx,omitempty" yaml:"nx,omitempty"`
	NY         *float64 `json:"ny,omitempty" yaml:"ny,omitempty"`
	Clear      bool     `json:"clear,omitempty" yaml:"clear,omitempty"`
	Note       string   `json:"note,omitempty" yaml:"note,omitempty"`
}

// GainValue returns the envelope gain, defaulting to 1.
func (l Lipsync) GainValue() float64 {
	if l.Gain == nil {
		return 1
	}
	return *l.Gain
}

// FormValue returns the mouth form sent with envelope frames.
func (l Lipsync) FormValue() float64 {
	if l.Form == nil {
		return 0.15
	}
	return *l.Form
}

// Normalize fills defaults used by playback.
func (s *Sheet) Normalize() {
	if s.Version == 0 {
		s.Version = 1
	}
	if s.LatePolicy == "" {
		s.LatePolicy = LateFire
	}
	if s.Avatar.Addr == "" {
		s.Avatar.Addr = DefaultAddr
	}
	if s.Lipsync.Mode == "" {
		s.Lipsync.Mode = LipEnvelope
	}
	if s.Lipsync.IntervalMS == 0 {
		s.Lipsync.IntervalMS = 30
	}
	if s.Lipsync.TTLMS == 0 {
		s.Lipsync.TTLMS = 150
	}
}

// Load reads a JSON or YAML cue sheet.
func Load(path string) (Sheet, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Sheet{}, err
	}
	var sheet Sheet
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		err = json.Unmarshal(raw, &sheet)
	default:
		err = yaml.Unmarshal(raw, &sheet)
	}
	if err != nil {
		return Sheet{}, fmt.Errorf("parse cue sheet %s: %w", path, err)
	}
	sheet.Normalize()
	return sheet, nil
}

// Save writes a JSON or YAML cue sheet.
func Save(path string, sheet Sheet) error {
	sheet.Normalize()
	var (
		raw []byte
		err error
	)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		raw, err = json.MarshalIndent(sheet, "", "  ")
		if err == nil {
			raw = append(raw, '\n')
		}
	default:
		raw, err = yaml.Marshal(sheet)
	}
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, raw, 0o644)
}

// ResolveAudio returns the audio path, relative to the cue sheet when needed.
func ResolveAudio(cuePath, audioPath string) string {
	if audioPath == "" || filepath.IsAbs(audioPath) {
		return audioPath
	}
	return filepath.Join(filepath.Dir(cuePath), audioPath)
}
