package sync

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/avatar"
	"github.com/suapapa/guppet/internal/cue"
)

type call struct {
	at   time.Duration
	kind string
	name string
}

type fakeAvatar struct {
	mu    sync.Mutex
	calls []call
	clock *fakeClock
	lips  int
	opens []float64
}

func (f *fakeAvatar) Health(context.Context) error { return nil }
func (f *fakeAvatar) SetExpression(_ context.Context, name string, _ *uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{at: f.clock.Position(), kind: "expression", name: name})
	return nil
}
func (f *fakeAvatar) PlayMotion(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{at: f.clock.Position(), kind: "motion", name: name})
	return nil
}
func (f *fakeAvatar) SetPointer(context.Context, float64, float64, bool) error { return nil }
func (f *fakeAvatar) SwitchCharacter(context.Context, string) error            { return nil }
func (f *fakeAvatar) OpenLips(context.Context) (avatar.LipStream, error) {
	return fakeLips{f}, nil
}
func (f *fakeAvatar) Reset(context.Context) error { return nil }
func (f *fakeAvatar) Close() error                { return nil }

type fakeLips struct{ f *fakeAvatar }

func (l fakeLips) Send(open float64, _ *float64, _ uint64) error {
	l.f.mu.Lock()
	l.f.lips++
	l.f.opens = append(l.f.opens, open)
	l.f.mu.Unlock()
	return nil
}
func (l fakeLips) Close() error { return nil }

type fakeClock struct {
	mu   sync.Mutex
	pos  time.Duration
	done chan struct{}
}

func (c *fakeClock) Position() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pos
}
func (c *fakeClock) Done() <-chan struct{} { return c.done }
func (c *fakeClock) set(pos time.Duration) {
	c.mu.Lock()
	c.pos = pos
	c.mu.Unlock()
}

func TestRunnerFiresCuesOnClock(t *testing.T) {
	clock := &fakeClock{done: make(chan struct{})}
	av := &fakeAvatar{clock: clock}
	dur := uint64(400)
	sheet := cue.Sheet{
		Version: 1,
		Audio:   cue.Audio{Path: "a.wav", DurationMS: 300},
		Lipsync: cue.Lipsync{Mode: cue.LipEnvelope, IntervalMS: 30, TTLMS: 150},
		Cues: []cue.Event{
			{AtMS: 0, Do: "expression", Name: "normal"},
			{AtMS: 80, Do: "motion", Name: "nod"},
			{AtMS: 160, Do: "expression", Name: "smile", DurationMS: &dur},
		},
	}
	pcm := audio.PCM{SampleRate: 16000, Channels: 1, Samples: make([]int16, 4800)}
	for i := range pcm.Samples {
		pcm.Samples[i] = 6000
	}
	done := make(chan error, 1)
	go func() {
		done <- (&Runner{Avatar: av, PCM: pcm}).Run(context.Background(), sheet, clock, Options{})
	}()
	time.Sleep(20 * time.Millisecond)
	clock.set(90 * time.Millisecond)
	time.Sleep(30 * time.Millisecond)
	clock.set(180 * time.Millisecond)
	time.Sleep(30 * time.Millisecond)
	clock.set(300 * time.Millisecond)
	close(clock.done)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runner timeout")
	}
	av.mu.Lock()
	defer av.mu.Unlock()
	if len(av.calls) != 3 {
		t.Fatalf("calls = %+v", av.calls)
	}
	if av.calls[1].name != "nod" || av.calls[1].at < 80*time.Millisecond {
		t.Fatalf("nod fired at %s", av.calls[1].at)
	}
	if av.calls[2].name != "smile" || av.calls[2].at < 160*time.Millisecond {
		t.Fatalf("smile fired at %s", av.calls[2].at)
	}
	if av.lips == 0 {
		t.Fatal("expected lip frames")
	}
}

func TestRecordingSheetClosesMouthOutsideSpeech(t *testing.T) {
	clock := &fakeClock{done: make(chan struct{})}
	av := &fakeAvatar{clock: clock}
	sheet := cue.Sheet{
		Version: 1,
		Audio:   cue.Audio{Path: "a.wav", DurationMS: 300},
		Lipsync: cue.Lipsync{Mode: cue.LipEnvelope, IntervalMS: 30, TTLMS: 150},
		Record:  true,
		Speech:  []cue.Span{{StartMS: 80, EndMS: 160}},
		Cues:    []cue.Event{{AtMS: 0, Do: "expression", Name: "normal"}},
	}
	pcm := audio.PCM{SampleRate: 16000, Channels: 1, Samples: make([]int16, 4800)}
	for i := range pcm.Samples {
		pcm.Samples[i] = 6000
	}
	done := make(chan error, 1)
	go func() {
		done <- (&Runner{Avatar: av, PCM: pcm}).Run(context.Background(), sheet, clock, Options{})
	}()
	time.Sleep(20 * time.Millisecond)
	clock.set(20 * time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	clock.set(100 * time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	clock.set(200 * time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	close(clock.done)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runner timeout")
	}
	av.mu.Lock()
	defer av.mu.Unlock()
	if len(av.opens) == 0 {
		t.Fatal("expected lip frames")
	}
	var sawOpen, sawClosed bool
	for _, open := range av.opens {
		if open > 0 {
			sawOpen = true
		} else {
			sawClosed = true
		}
	}
	if !sawOpen || !sawClosed {
		t.Fatalf("opens = %v", av.opens)
	}
}
