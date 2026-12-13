// Package align maps script sentences onto audio timing.
package align

import (
	"context"
	"time"

	"github.com/suapapa/guppet/internal/audio"
)

// Region is a voiced span of audio.
type Region struct {
	Start time.Duration
	End   time.Duration
}

// Mark is a timed piece of transcript text.
type Mark struct {
	Text    string
	StartMS int64
	EndMS   int64
}

// Transcriber turns audio into timed marks. Speech-to-text alignment is
// intentionally left unimplemented until a timestamped engine is chosen.
type Transcriber interface {
	Transcribe(ctx context.Context, audioPath string) ([]Mark, error)
}

// SpeechRegions finds voiced spans separated by silence.
func SpeechRegions(pcm audio.PCM) []Region {
	if pcm.SampleRate <= 0 || len(pcm.Samples) == 0 || pcm.Channels <= 0 {
		return nil
	}
	window := 20 * time.Millisecond
	framesPerWindow := int(window * time.Duration(pcm.SampleRate) / time.Second)
	if framesPerWindow < 1 {
		framesPerWindow = 1
	}
	totalFrames := len(pcm.Samples) / pcm.Channels
	var levels []float64
	peak := 0.0
	for start := 0; start < totalFrames; start += framesPerWindow {
		end := start + framesPerWindow
		if end > totalFrames {
			end = totalFrames
		}
		level := frameRMS(pcm, start, end)
		levels = append(levels, level)
		if level > peak {
			peak = level
		}
	}
	if peak == 0 {
		return nil
	}
	threshold := peak * 0.08
	if threshold < 0.01 {
		threshold = 0.01
	}

	var regions []Region
	inSpeech := false
	var startIdx int
	silentRun := 0
	for i, level := range levels {
		voiced := level >= threshold
		if voiced {
			if !inSpeech {
				inSpeech = true
				startIdx = i
			}
			silentRun = 0
			continue
		}
		if !inSpeech {
			continue
		}
		silentRun++
		if time.Duration(silentRun)*window < 180*time.Millisecond {
			continue
		}
		endIdx := i - silentRun + 1
		regions = append(regions, regionAt(startIdx, endIdx, window, pcm.Duration()))
		inSpeech = false
		silentRun = 0
	}
	if inSpeech {
		regions = append(regions, regionAt(startIdx, len(levels), window, pcm.Duration()))
	}

	merged := regions[:0]
	for _, r := range regions {
		if r.End-r.Start < 80*time.Millisecond {
			continue
		}
		if n := len(merged); n > 0 && r.Start-merged[n-1].End < 180*time.Millisecond {
			merged[n-1].End = r.End
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

func regionAt(startIdx, endIdx int, window, limit time.Duration) Region {
	start := time.Duration(startIdx) * window
	end := time.Duration(endIdx) * window
	if end > limit {
		end = limit
	}
	return Region{Start: start, End: end}
}

func frameRMS(pcm audio.PCM, start, end int) float64 {
	var sum float64
	n := 0
	for frame := start; frame < end; frame++ {
		base := frame * pcm.Channels
		for ch := 0; ch < pcm.Channels; ch++ {
			v := float64(pcm.Samples[base+ch]) / 32768
			sum += v * v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sqrt(sum / float64(n))
}

func sqrt(v float64) float64 {
	if v <= 0 {
		return 0
	}
	x := v
	for i := 0; i < 12; i++ {
		x = 0.5 * (x + v/x)
	}
	return x
}

// Spans assigns each sentence a time range.
// When the number of voiced regions matches the sentence count, each sentence
// takes one region. Otherwise sentences share the voiced span by spoken length.
func Spans(sentenceWeights []int, regions []Region, duration time.Duration) []Region {
	n := len(sentenceWeights)
	out := make([]Region, n)
	if n == 0 {
		return out
	}
	if len(regions) == n {
		copy(out, regions)
		return out
	}
	start, end := time.Duration(0), duration
	if len(regions) > 0 {
		start = regions[0].Start
		end = regions[len(regions)-1].End
	}
	if end <= start {
		end = duration
		start = 0
	}
	total := 0
	for _, w := range sentenceWeights {
		if w < 1 {
			w = 1
		}
		total += w
	}
	if total == 0 {
		total = n
	}
	cursor := start
	span := end - start
	acc := 0
	for i, w := range sentenceWeights {
		if w < 1 {
			w = 1
		}
		acc += w
		next := start + time.Duration(float64(span)*float64(acc)/float64(total))
		if i == n-1 {
			next = end
		}
		out[i] = Region{Start: cursor, End: next}
		cursor = next
	}
	return out
}
