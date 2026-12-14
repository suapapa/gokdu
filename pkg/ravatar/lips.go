package ravatar

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	ravatarclient "github.com/suapapa/ravatar/packages/go"
	"github.com/suapapa/ravatar/packages/go/ravatarv1"
	"google.golang.org/grpc"
)

const (
	defaultLipTTL      = 150 * time.Millisecond
	defaultLipInterval = 30 * time.Millisecond
)

type lipConfig struct {
	hasForm bool
	form    float64
	ttl     time.Duration
}

// LipOption configures SetMouth, OpenLipStream, or StreamLips.
type LipOption func(*lipConfig)

// WithLipForm sets the mouth form factor in [-1, 1] for lip frames.
func WithLipForm(form float64) LipOption {
	return func(c *lipConfig) {
		c.hasForm = true
		c.form = form
	}
}

// WithLipTTL sets how long each lip frame holds before closing if no newer frame arrives.
func WithLipTTL(ttl time.Duration) LipOption {
	return func(c *lipConfig) {
		c.ttl = ttl
	}
}

func buildLipConfig(opts []LipOption) (lipConfig, error) {
	cfg := lipConfig{ttl: defaultLipTTL}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.ttl <= 0 {
		return lipConfig{}, fmt.Errorf("lip ttl must be > 0")
	}
	if cfg.hasForm {
		var err error
		cfg.form, err = clampRange("form", cfg.form, -1, 1)
		if err != nil {
			return lipConfig{}, err
		}
	}
	return cfg, nil
}

// SetTalking toggles Ravatar's procedural talking animation.
func (c *Client) SetTalking(ctx context.Context, talking bool) error {
	_, err := c.raw.Talk(c.outgoing(ctx), &ravatarv1.TalkRequest{
		Talking: ravatarclient.Bool(talking),
	})
	return err
}

// SetMouth sends one live lip-sync sample with openness clamped to [0, 1].
func (c *Client) SetMouth(ctx context.Context, open float64, opts ...LipOption) error {
	open, err := clampRange("open", open, 0, 1)
	if err != nil {
		return err
	}
	cfg, err := buildLipConfig(opts)
	if err != nil {
		return err
	}
	req := &ravatarv1.TalkRequest{
		Open:  ravatarclient.Float64(open),
		TtlMs: ravatarclient.Uint64(ttlMillis(cfg.ttl)),
	}
	if cfg.hasForm {
		req.Form = ravatarclient.Float64(cfg.form)
	}
	_, err = c.raw.Talk(c.outgoing(ctx), req)
	return err
}

// LipStream streams real-time mouth openness frames to Ravatar.
type LipStream struct {
	stream grpc.ClientStreamingClient[ravatarv1.TalkFrame, ravatarv1.TalkResponse]
	cfg    lipConfig
	mu     sync.Mutex
	sent   int
	closed bool
}

// OpenLipStream opens a live lip-sync stream. Callers must call Close when finished.
func (c *Client) OpenLipStream(ctx context.Context, opts ...LipOption) (*LipStream, error) {
	cfg, err := buildLipConfig(opts)
	if err != nil {
		return nil, err
	}
	stream, err := c.raw.RPC().StreamTalk(c.outgoing(ctx))
	if err != nil {
		return nil, err
	}
	return &LipStream{stream: stream, cfg: cfg}, nil
}

// Send sends a mouth openness frame in [0, 1] using the stream's configured form and TTL.
func (s *LipStream) Send(open float64) error {
	if s.cfg.hasForm {
		return s.SendForm(open, s.cfg.form)
	}
	return s.sendFrame(open, nil)
}

// SendForm sends a mouth frame with openness in [0, 1] and form in [-1, 1].
func (s *LipStream) SendForm(open, form float64) error {
	f, err := clampRange("form", form, -1, 1)
	if err != nil {
		return err
	}
	return s.sendFrame(open, &f)
}

// SendPCM16 measures RMS loudness of a 16-bit PCM chunk and sends a mouth frame.
func (s *LipStream) SendPCM16(samples []int16, gain float64) error {
	return s.Send(MouthOpenFromPCM16(samples, gain))
}

// CloseMouth sends a zero-openness frame.
func (s *LipStream) CloseMouth() error {
	return s.Send(0)
}

// Close ends the lip stream cleanly, sending a zero frame first if no frames were sent.
// Calling Close more than once is a no-op.
func (s *LipStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.sent == 0 {
		var formPtr *float64
		if s.cfg.hasForm {
			f := s.cfg.form
			formPtr = &f
		} else {
			f := 0.0
			formPtr = &f
		}
		if err := s.stream.Send(&ravatarv1.TalkFrame{
			Open:  0,
			Form:  formPtr,
			TtlMs: ravatarclient.Uint64(1),
		}); err != nil {
			_ = s.stream.CloseSend()
			return err
		}
		s.sent++
	}
	_, err := s.stream.CloseAndRecv()
	return err
}

func (s *LipStream) sendFrame(open float64, form *float64) error {
	clamped, err := clampRange("open", open, 0, 1)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("lip stream is closed")
	}
	err = s.stream.Send(&ravatarv1.TalkFrame{
		Open:  clamped,
		Form:  form,
		TtlMs: ravatarclient.Uint64(ttlMillis(s.cfg.ttl)),
	})
	if err != nil {
		return err
	}
	s.sent++
	return nil
}

// StreamLips drives a live lip-sync stream at interval by calling sample(elapsed) until it returns more=false.
func (c *Client) StreamLips(
	ctx context.Context,
	interval time.Duration,
	sample func(elapsed time.Duration) (open float64, more bool),
	opts ...LipOption,
) error {
	if sample == nil {
		return fmt.Errorf("sample callback is required")
	}
	if interval <= 0 {
		interval = defaultLipInterval
	}
	lips, err := c.OpenLipStream(ctx, opts...)
	if err != nil {
		return err
	}
	defer lips.Close()

	start := time.Now()
	open, more := sample(0)
	if !more {
		if err := lips.CloseMouth(); err != nil {
			return err
		}
		return lips.Close()
	}
	if err := lips.Send(open); err != nil {
		return err
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			open, more := sample(now.Sub(start))
			if !more {
				if err := lips.CloseMouth(); err != nil {
					return err
				}
				return lips.Close()
			}
			if err := lips.Send(open); err != nil {
				return err
			}
		}
	}
}

// MouthOpenFromPCM16 maps signed 16-bit PCM samples to a normalized mouth openness in [0, 1].
// A gain <= 0 defaults to 1.0.
func MouthOpenFromPCM16(samples []int16, gain float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	if gain <= 0 {
		gain = 1
	}
	var sum float64
	for _, s := range samples {
		v := float64(s) / 32768
		sum += v * v
	}
	rms := math.Sqrt(sum / float64(len(samples)))
	open := rms * gain * 3.5
	if open < 0.02 {
		return 0
	}
	if open > 1 {
		return 1
	}
	return open
}

func ttlMillis(d time.Duration) uint64 {
	ms := uint64(d.Milliseconds())
	if ms == 0 {
		return 1
	}
	return ms
}

func clampRange(name string, v, minV, maxV float64) (float64, error) {
	if err := checkFinite(name, v); err != nil {
		return 0, err
	}
	if v < minV {
		return minV, nil
	}
	if v > maxV {
		return maxV, nil
	}
	return v, nil
}
