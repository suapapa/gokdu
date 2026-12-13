package audio

import (
	"path/filepath"
	"testing"
	"time"
)

func TestWAVRoundTripAndRMS(t *testing.T) {
	pcm := PCM{SampleRate: 16000, Channels: 1, Samples: make([]int16, 16000)}
	for i := range pcm.Samples {
		pcm.Samples[i] = 4000
	}
	path := filepath.Join(t.TempDir(), "tone.wav")
	if err := WriteWAV(path, pcm); err != nil {
		t.Fatal(err)
	}
	got, err := DecodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.SampleRate != 16000 || got.Channels != 1 || len(got.Samples) != 16000 {
		t.Fatalf("decoded = %+v", got)
	}
	if d := got.Duration(); d < 990*time.Millisecond || d > 1010*time.Millisecond {
		t.Fatalf("duration = %s", d)
	}
	if rms := got.RMS(0, 30*time.Millisecond); rms < 0.1 {
		t.Fatalf("rms = %f", rms)
	}
	if MouthOpen(0, 1) != 0 {
		t.Fatal("silence should close the mouth")
	}
}
