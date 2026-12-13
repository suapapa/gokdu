// Package srt parses SubRip subtitle files into timed dialogue cues.
package srt

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Cue is one subtitle with times measured from the start of the matching audio.
type Cue struct {
	Index   int
	StartMS int64
	EndMS   int64
	Text    string
}

// Parse reads an SRT document. Times use the audio timeline, where 00:00:00,000 is the start of the file.
func Parse(src string) ([]Cue, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	blocks := splitBlocks(src)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("srt has no subtitles")
	}
	out := make([]Cue, 0, len(blocks))
	for i, block := range blocks {
		cue, err := parseBlock(block, i+1)
		if err != nil {
			return nil, err
		}
		out = append(out, cue)
	}
	return out, nil
}

func splitBlocks(src string) [][]string {
	var blocks [][]string
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		blocks = append(blocks, cur)
		cur = nil
	}
	for _, line := range strings.Split(src, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		cur = append(cur, line)
	}
	flush()
	return blocks
}

func parseBlock(lines []string, n int) (Cue, error) {
	if len(lines) < 2 {
		return Cue{}, fmt.Errorf("srt cue %d is incomplete", n)
	}
	timeLine := 0
	index := n
	if !strings.Contains(lines[0], "-->") {
		parsed, err := strconv.Atoi(strings.TrimSpace(lines[0]))
		if err != nil || parsed < 1 {
			return Cue{}, fmt.Errorf("srt cue %d has an invalid index", n)
		}
		index = parsed
		timeLine = 1
	}
	if timeLine >= len(lines) || !strings.Contains(lines[timeLine], "-->") {
		return Cue{}, fmt.Errorf("srt cue %d is missing a time range", n)
	}
	start, end, err := parseRange(lines[timeLine])
	if err != nil {
		return Cue{}, fmt.Errorf("srt cue %d: %w", n, err)
	}
	if end <= start {
		return Cue{}, fmt.Errorf("srt cue %d ends before it starts", n)
	}
	var text []string
	for _, line := range lines[timeLine+1:] {
		text = append(text, strings.TrimSpace(line))
	}
	body := strings.TrimSpace(strings.Join(text, " "))
	if body == "" || !utf8.ValidString(body) {
		return Cue{}, fmt.Errorf("srt cue %d has no dialogue", n)
	}
	return Cue{Index: index, StartMS: start, EndMS: end, Text: body}, nil
}

func parseRange(line string) (int64, int64, error) {
	left, right, ok := strings.Cut(line, "-->")
	if !ok {
		return 0, 0, fmt.Errorf("invalid time range")
	}
	start, err := parseTimestamp(strings.TrimSpace(left))
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(strings.TrimSpace(right))
	if len(fields) == 0 {
		return 0, 0, fmt.Errorf("invalid end time")
	}
	end, err := parseTimestamp(fields[0])
	if err != nil {
		return 0, 0, err
	}
	return start, end, nil
}

func parseTimestamp(s string) (int64, error) {
	s = strings.ReplaceAll(s, ".", ",")
	hms, msPart, ok := strings.Cut(s, ",")
	if !ok {
		return 0, fmt.Errorf("invalid timestamp %q", s)
	}
	parts := strings.Split(hms, ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("invalid timestamp %q", s)
	}
	hours, err1 := strconv.Atoi(parts[0])
	mins, err2 := strconv.Atoi(parts[1])
	secs, err3 := strconv.Atoi(parts[2])
	ms, err4 := strconv.Atoi(msPart)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return 0, fmt.Errorf("invalid timestamp %q", s)
	}
	if hours < 0 || mins < 0 || mins > 59 || secs < 0 || secs > 59 || ms < 0 || ms > 999 || len(msPart) == 0 || len(msPart) > 3 {
		return 0, fmt.Errorf("invalid timestamp %q", s)
	}
	for len(msPart) < 3 {
		ms *= 10
		msPart += "0"
	}
	return int64(hours)*3600000 + int64(mins)*60000 + int64(secs)*1000 + int64(ms), nil
}
