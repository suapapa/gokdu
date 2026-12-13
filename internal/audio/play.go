package audio

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"
)

// Clock reports the played position from the start of audio.
type Clock interface {
	Position() time.Duration
	Done() <-chan struct{}
}

// Player plays PCM on the default output device.
type Player struct {
	pcm    PCM
	out    PCM
	raw    []byte
	reader *clockReader
	player *oto.Player
	done   chan struct{}
	once   sync.Once
}

var (
	otoMu      sync.Mutex
	otoCtx     *oto.Context
	otoRate    int
	otoChannel int
)

// NewPlayer prepares speaker playback. Call Play to start.
func NewPlayer(pcm PCM) (*Player, error) {
	out := pcm.Stereo()
	if out.Channels != 2 {
		return nil, fmt.Errorf("unsupported channel count %d", pcm.Channels)
	}
	if out.SampleRate <= 0 {
		return nil, fmt.Errorf("invalid sample rate")
	}
	return &Player{
		pcm:  pcm,
		out:  out,
		raw:  out.bytes(),
		done: make(chan struct{}),
	}, nil
}

func contextFor(rate, channels int) (*oto.Context, error) {
	otoMu.Lock()
	defer otoMu.Unlock()
	if otoCtx != nil {
		if otoRate != rate || otoChannel != channels {
			return nil, fmt.Errorf("audio device already opened at %d Hz, cannot play %d Hz", otoRate, rate)
		}
		return otoCtx, nil
	}
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   rate,
		ChannelCount: channels,
		Format:       oto.FormatSignedInt16LE,
		BufferSize:   40 * time.Millisecond,
	})
	if err != nil {
		return nil, err
	}
	<-ready
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	otoCtx = ctx
	otoRate = rate
	otoChannel = channels
	return ctx, nil
}

// Play starts speaker output.
func (p *Player) Play() error {
	return p.play(false)
}

// PlayMuted renders the same samples at zero volume so the clock still follows playback.
func (p *Player) PlayMuted() error {
	return p.play(true)
}

func (p *Player) play(muted bool) error {
	ctx, err := contextFor(p.out.SampleRate, p.out.Channels)
	if err != nil {
		return err
	}
	p.reader = &clockReader{
		data:       p.raw,
		frameBytes: p.out.Channels * 2,
		rate:       p.out.SampleRate,
	}
	p.player = ctx.NewPlayer(p.reader)
	p.reader.player.Store(p.player)
	if muted {
		p.player.SetVolume(0)
	}
	p.player.Play()
	go p.wait()
	return nil
}

func (p *Player) wait() {
	for {
		if p.player.Err() != nil {
			p.finish()
			return
		}
		if p.reader.finished.Load() && p.player.BufferedSize() == 0 && !p.player.IsPlaying() {
			p.finish()
			return
		}
		if p.reader.finished.Load() && p.player.BufferedSize() == 0 {
			// The device may stay marked playing after the last buffer drains.
			if p.Position() >= p.out.Duration() {
				p.finish()
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (p *Player) finish() {
	p.once.Do(func() { close(p.done) })
}

// Position is the sample position already sent to the device, minus audio still buffered.
func (p *Player) Position() time.Duration {
	if p.reader == nil {
		return 0
	}
	return p.reader.Position()
}

// Done closes when playback finishes.
func (p *Player) Done() <-chan struct{} { return p.done }

// Close stops playback.
func (p *Player) Close() error {
	if p.player == nil {
		return nil
	}
	err := p.player.Close()
	p.finish()
	return err
}

// Wait blocks until playback ends or the context is cancelled.
func (p *Player) Wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		_ = p.Close()
		return ctx.Err()
	case <-p.done:
		return p.player.Err()
	}
}

type clockReader struct {
	data       []byte
	off        int
	frameBytes int
	rate       int
	player     atomic.Pointer[oto.Player]
	finished   atomic.Bool
	mu         sync.Mutex
}

func (r *clockReader) Read(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.off >= len(r.data) {
		r.finished.Store(true)
		return 0, io.EOF
	}
	n := copy(b, r.data[r.off:])
	r.off += n
	if r.off >= len(r.data) {
		r.finished.Store(true)
	}
	return n, nil
}

func (r *clockReader) Position() time.Duration {
	r.mu.Lock()
	off := r.off
	r.mu.Unlock()
	if p := r.player.Load(); p != nil {
		off -= p.BufferedSize()
	}
	if off < 0 {
		off = 0
	}
	frames := off / r.frameBytes
	return time.Duration(frames) * time.Second / time.Duration(r.rate)
}
