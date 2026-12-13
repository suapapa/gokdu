// Package audio decodes, measures, and plays performance audio.
package audio

import (
	"math"
	"time"
)

// PCM is interleaved signed 16-bit audio.
type PCM struct {
	SampleRate int
	Channels   int
	Samples    []int16
}

// Duration returns the playback length.
func (p PCM) Duration() time.Duration {
	if p.SampleRate <= 0 || p.Channels <= 0 {
		return 0
	}
	frames := len(p.Samples) / p.Channels
	return time.Duration(frames) * time.Second / time.Duration(p.SampleRate)
}

// RMS returns the normalized RMS around at, over the given window.
func (p PCM) RMS(at, window time.Duration) float64 {
	if p.SampleRate <= 0 || p.Channels <= 0 || len(p.Samples) == 0 {
		return 0
	}
	if window <= 0 {
		window = 30 * time.Millisecond
	}
	startFrame := int(at * time.Duration(p.SampleRate) / time.Second)
	frames := int(window * time.Duration(p.SampleRate) / time.Second)
	if frames < 1 {
		frames = 1
	}
	total := len(p.Samples) / p.Channels
	if startFrame < 0 {
		startFrame = 0
	}
	endFrame := startFrame + frames
	if startFrame >= total {
		return 0
	}
	if endFrame > total {
		endFrame = total
	}
	var sum float64
	n := 0
	for frame := startFrame; frame < endFrame; frame++ {
		base := frame * p.Channels
		for ch := 0; ch < p.Channels; ch++ {
			v := float64(p.Samples[base+ch]) / 32768
			sum += v * v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return math.Sqrt(sum / float64(n))
}

// MouthOpen maps a window RMS to a lip-sync openness.
func MouthOpen(rms, gain float64) float64 {
	open := rms * gain * 3.5
	if open < 0.02 {
		return 0
	}
	if open > 1 {
		return 1
	}
	return open
}

func (p PCM) bytes() []byte {
	out := make([]byte, len(p.Samples)*2)
	for i, s := range p.Samples {
		out[i*2] = byte(s)
		out[i*2+1] = byte(s >> 8)
	}
	return out
}

// Stereo returns a stereo copy. Mono samples are duplicated to both channels.
func (p PCM) Stereo() PCM {
	if p.Channels == 2 {
		return p
	}
	if p.Channels != 1 {
		return p
	}
	out := make([]int16, len(p.Samples)*2)
	for i, s := range p.Samples {
		out[i*2] = s
		out[i*2+1] = s
	}
	return PCM{SampleRate: p.SampleRate, Channels: 2, Samples: out}
}
