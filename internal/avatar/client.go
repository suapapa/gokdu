// Package avatar talks to Ravatar over the generated gRPC client.
package avatar

import (
	"context"
	"fmt"
	"os"
	"strings"

	ravartar "github.com/suapapa/ravartar/packages/go"
	ravartarv1 "github.com/suapapa/ravartar/packages/go/ravartarv1"
	"google.golang.org/grpc"
)

// DefaultAddr is the local gRPC address used by this project.
const DefaultAddr = "127.0.0.1:9999"

// Client sends avatar commands.
type Client interface {
	Health(ctx context.Context) error
	SetExpression(ctx context.Context, name string, durationMS *uint64) error
	PlayMotion(ctx context.Context, name string) error
	SetPointer(ctx context.Context, nx, ny float64, clear bool) error
	SwitchCharacter(ctx context.Context, name string) error
	OpenLips(ctx context.Context) (LipStream, error)
	Reset(ctx context.Context) error
	Close() error
}

// LipStream sends timed mouth frames.
type LipStream interface {
	Send(open float64, form *float64, ttlMS uint64) error
	Close() error
}

// Health is the server identity returned by Health.
type Health struct {
	Status    string
	Version   string
	Character string
	Headless  bool
}

// GRPC is the Ravatar gRPC implementation.
type GRPC struct {
	raw   *ravartar.Client
	token string
}

// Dial connects to a Ravatar gRPC server. An empty address uses DefaultAddr.
func Dial(ctx context.Context, addr string) (*GRPC, error) {
	if strings.TrimSpace(addr) == "" {
		addr = DefaultAddr
	}
	var opts []ravartar.Option
	token := strings.TrimSpace(os.Getenv("RAVARTAR_API_TOKEN"))
	if token != "" {
		opts = append(opts, ravartar.WithToken(token))
	}
	raw, err := ravartar.Dial(ctx, addr, opts...)
	if err != nil {
		return nil, err
	}
	return &GRPC{raw: raw, token: token}, nil
}

// Info returns health details.
func (c *GRPC) Info(ctx context.Context) (Health, error) {
	h, err := c.raw.Health(ctx)
	if err != nil {
		return Health{}, err
	}
	return Health{Status: h.Status, Version: h.Version, Character: h.Character, Headless: h.Headless}, nil
}

// Health checks that the server responds.
func (c *GRPC) Health(ctx context.Context) error {
	info, err := c.Info(ctx)
	if err != nil {
		return err
	}
	if info.Status != "ok" {
		return fmt.Errorf("ravartar health status %q", info.Status)
	}
	return nil
}

// SetExpression sets a base or timed reaction expression.
func (c *GRPC) SetExpression(ctx context.Context, name string, durationMS *uint64) error {
	_, err := c.raw.SetExpression(ctx, name, durationMS)
	return err
}

// PlayMotion plays a named motion.
func (c *GRPC) PlayMotion(ctx context.Context, name string) error {
	_, err := c.raw.PlayMotion(ctx, name)
	return err
}

// SetPointer aims or clears the gaze.
func (c *GRPC) SetPointer(ctx context.Context, nx, ny float64, clear bool) error {
	req := &ravartarv1.SetPointerRequest{Clear: clear}
	if !clear {
		req.Nx = ravartar.Float64(nx)
		req.Ny = ravartar.Float64(ny)
	}
	_, err := c.raw.SetPointer(ctx, req)
	return err
}

// SwitchCharacter loads a character by slug or path.
func (c *GRPC) SwitchCharacter(ctx context.Context, name string) error {
	_, err := c.raw.SwitchCharacter(ctx, name)
	return err
}

// Reset restores view and parameters.
func (c *GRPC) Reset(ctx context.Context) error {
	_, err := c.raw.Reset(ctx, nil, nil)
	return err
}

// Close releases the connection.
func (c *GRPC) Close() error { return c.raw.Close() }

// State returns the live snapshot. Used by verification.
func (c *GRPC) State(ctx context.Context) (*ravartarv1.State, error) {
	return c.raw.State(ctx)
}

// OpenLips starts a live lip-sync stream.
func (c *GRPC) OpenLips(ctx context.Context) (LipStream, error) {
	if c.token != "" {
		ctx = withToken(ctx, c.token)
	}
	stream, err := c.raw.RPC().StreamTalk(ctx)
	if err != nil {
		return nil, err
	}
	return &lipStream{stream: stream}, nil
}

type lipStream struct {
	stream grpc.ClientStreamingClient[ravartarv1.TalkFrame, ravartarv1.TalkResponse]
	sent   int
}

func (s *lipStream) Send(open float64, form *float64, ttlMS uint64) error {
	frame := &ravartarv1.TalkFrame{Open: open, Form: form, TtlMs: ravartar.Uint64(ttlMS)}
	if err := s.stream.Send(frame); err != nil {
		return err
	}
	s.sent++
	return nil
}

func (s *lipStream) Close() error {
	if s.sent == 0 {
		form := 0.0
		if err := s.Send(0, &form, 1); err != nil {
			_ = s.stream.CloseSend()
			return err
		}
	}
	_, err := s.stream.CloseAndRecv()
	return err
}
