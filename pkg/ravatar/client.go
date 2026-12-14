// Package ravatar provides an ergonomic Go client for controlling a running Ravatar instance over gRPC.
package ravatar

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	ravatarclient "github.com/suapapa/ravatar/packages/go"
	"github.com/suapapa/ravatar/packages/go/ravatarv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// DefaultAddr is the default local Ravatar gRPC address.
const DefaultAddr = ravatarclient.DefaultAddr

// Known Ravatar expression names.
const (
	ExprNormal    = "normal"
	ExprSmile     = "smile"
	ExprTsun      = "tsun"
	ExprShy       = "shy"
	ExprWink      = "wink"
	ExprSurprised = "surprised"
	ExprAngry     = "angry"
	ExprSleepy    = "sleepy"
)

// Known Ravatar one-shot motion names.
const (
	MotionNod    = "nod"
	MotionTilt   = "tilt"
	MotionBreeze = "breeze"
	MotionHop    = "hop"
	MotionTalk   = "talk"
)

// Health describes the running Ravatar server identity and readiness.
type Health struct {
	Status    string
	Version   string
	Character string
	Headless  bool
}

// LocalizedText holds localized character metadata strings.
type LocalizedText struct {
	Ko string
	Zh string
	En string
	Ja string
}

// Preferred returns the first non-empty text preferring en, ko, ja, zh.
func (t LocalizedText) Preferred() string {
	for _, v := range []string{t.En, t.Ko, t.Ja, t.Zh} {
		if v != "" {
			return v
		}
	}
	return ""
}

// Character describes a character available on the server.
type Character struct {
	Slug  string
	Dir   string
	Name  LocalizedText
	Intro LocalizedText
}

// WindowState describes the Ravatar window and camera viewport.
type WindowState struct {
	TransparentOverlay bool
	ClickThrough       bool
	AlwaysOnTop        bool
	Visible            bool
	GlobalCursor       bool
	ControlPanelOpen   bool
	WindowDragMode     string
	X                  int32
	Y                  int32
	Width              uint32
	Height             uint32
	Zoom               float64
	PanX               float64
	PanY               float64
	IgnoreKeyboard     bool
	IgnoreMouseFollow  bool
}

// PointerState describes the active gaze pointer.
type PointerState struct {
	Kind string
	X    float64
	Y    float64
	NX   float64
	NY   float64
}

// RigSettings holds animation strength multipliers.
type RigSettings struct {
	Breath  float64
	Physics float64
	Hair    float64
	Wind    float64
}

// AutoFlags holds automatic avatar behavior flags.
type AutoFlags struct {
	Blink   bool
	Breath  bool
	Idle    bool
	Physics bool
}

// State is a snapshot of the live Ravatar rig and window.
type State struct {
	Character    string
	Language     string
	Mode         string
	Expression   string
	Reaction     string
	ActiveMotion string
	Talking      bool
	LiveTalkOpen float64
	FPS          float32
	Wire         bool
	Layers       bool
	Explode      float64
	Background   string
	Pins         map[string]float64
	Window       WindowState
	Pointer      PointerState
	Settings     RigSettings
	Auto         AutoFlags
}

type dialConfig struct {
	token    string
	hasToken bool
	dialOpts []grpc.DialOption
}

// Option configures Dial.
type Option func(*dialConfig)

// WithToken sets the Bearer token sent with RPCs, overriding environment variables.
func WithToken(token string) Option {
	return func(c *dialConfig) {
		c.token = strings.TrimSpace(token)
		c.hasToken = true
	}
}

// WithDialOptions appends extra gRPC dial options passed to the underlying client.
func WithDialOptions(opts ...grpc.DialOption) Option {
	return func(c *dialConfig) {
		c.dialOpts = append(c.dialOpts, opts...)
	}
}

// Client controls a running Ravatar instance over gRPC.
type Client struct {
	raw   *ravatarclient.Client
	token string
}

// Dial connects to a Ravatar gRPC server. An empty address uses DefaultAddr.
// Unless WithToken is given, RAVARTAR_API_TOKEN (or RAVATAR_API_TOKEN) is read from the environment.
func Dial(ctx context.Context, addr string, opts ...Option) (*Client, error) {
	if strings.TrimSpace(addr) == "" {
		addr = DefaultAddr
	}
	var cfg dialConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	token := cfg.token
	if !cfg.hasToken {
		token = envToken()
	}
	var rawOpts []ravatarclient.Option
	if token != "" {
		rawOpts = append(rawOpts, ravatarclient.WithToken(token))
	}
	if len(cfg.dialOpts) > 0 {
		rawOpts = append(rawOpts, ravatarclient.WithDialOptions(cfg.dialOpts...))
	}
	raw, err := ravatarclient.Dial(ctx, addr, rawOpts...)
	if err != nil {
		return nil, err
	}
	return &Client{raw: raw, token: token}, nil
}

func envToken() string {
	for _, key := range []string{"RAVARTAR_API_TOKEN", "RAVATAR_API_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// Close closes the underlying gRPC connection.
func (c *Client) Close() error {
	if c == nil || c.raw == nil {
		return nil
	}
	return c.raw.Close()
}

// Raw returns the underlying generated-wrapper client for RPCs not covered by Client.
func (c *Client) Raw() *ravatarclient.Client { return c.raw }

// Info returns the server health metadata.
func (c *Client) Info(ctx context.Context) (Health, error) {
	h, err := c.raw.Health(ctx)
	if err != nil {
		return Health{}, err
	}
	return Health{
		Status:    h.GetStatus(),
		Version:   h.GetVersion(),
		Character: h.GetCharacter(),
		Headless:  h.GetHeadless(),
	}, nil
}

// Health verifies that the server responds with status "ok".
func (c *Client) Health(ctx context.Context) error {
	info, err := c.Info(ctx)
	if err != nil {
		return err
	}
	if info.Status != "ok" {
		return fmt.Errorf("ravatar health status %q", info.Status)
	}
	return nil
}

// State returns the current live avatar and window snapshot.
func (c *Client) State(ctx context.Context) (State, error) {
	st, err := c.raw.State(ctx)
	if err != nil {
		return State{}, err
	}
	return convertState(st), nil
}

// WatchState streams live state updates at interval until ctx is cancelled or fn returns an error.
func (c *Client) WatchState(ctx context.Context, interval time.Duration, fn func(State) error) error {
	if fn == nil {
		return fmt.Errorf("watch callback is required")
	}
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}
	ms := uint32(interval.Milliseconds())
	if ms == 0 {
		ms = 1
	}
	stream, err := c.raw.WatchState(ctx, ms)
	if err != nil {
		return err
	}
	for {
		st, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		if err := fn(convertState(st)); err != nil {
			return err
		}
	}
}

// Characters returns the active character slug and all available characters.
func (c *Client) Characters(ctx context.Context) (active string, list []Character, err error) {
	resp, err := c.raw.Characters(ctx)
	if err != nil {
		return "", nil, err
	}
	chars := make([]Character, 0, len(resp.GetCharacters()))
	for _, ch := range resp.GetCharacters() {
		chars = append(chars, Character{
			Slug:  ch.GetSlug(),
			Dir:   ch.GetDir(),
			Name:  convertLocalized(ch.GetName()),
			Intro: convertLocalized(ch.GetIntro()),
		})
	}
	return resp.GetActive(), chars, nil
}

// SwitchCharacter loads a character by slug or directory path.
func (c *Client) SwitchCharacter(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("character name is required")
	}
	_, err := c.raw.SwitchCharacter(ctx, name)
	return err
}

func (c *Client) outgoing(ctx context.Context) context.Context {
	if c.token == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+c.token)
}

func convertLocalized(t *ravatarv1.LocalizedText) LocalizedText {
	if t == nil {
		return LocalizedText{}
	}
	return LocalizedText{
		Ko: t.GetKo(),
		Zh: t.GetZh(),
		En: t.GetEn(),
		Ja: t.GetJa(),
	}
}

func convertState(st *ravatarv1.State) State {
	if st == nil {
		return State{}
	}
	out := State{
		Character:    st.GetCharacter(),
		Language:     st.GetLanguage(),
		Mode:         st.GetMode(),
		Expression:   st.GetExpr(),
		Reaction:     st.GetReactExpr(),
		ActiveMotion: st.GetActiveMotion(),
		Talking:      st.GetTalking(),
		LiveTalkOpen: st.GetLiveTalkOpen(),
		FPS:          st.GetFps(),
		Wire:         st.GetWire(),
		Layers:       st.GetLayers(),
		Explode:      st.GetExplode(),
		Background:   st.GetBg(),
	}
	if pins := st.GetPins(); len(pins) > 0 {
		out.Pins = make(map[string]float64, len(pins))
		for k, v := range pins {
			out.Pins[k] = v
		}
	}
	if w := st.GetWindow(); w != nil {
		out.Window = WindowState{
			TransparentOverlay: w.GetTransparentOverlay(),
			ClickThrough:       w.GetClickThrough(),
			AlwaysOnTop:        w.GetAlwaysOnTop(),
			Visible:            w.GetVisible(),
			GlobalCursor:       w.GetGlobalCursor(),
			ControlPanelOpen:   w.GetControlPanelOpen(),
			WindowDragMode:     w.GetWindowDragMode(),
			X:                  w.GetX(),
			Y:                  w.GetY(),
			Width:              w.GetWidth(),
			Height:             w.GetHeight(),
			Zoom:               w.GetZoom(),
			PanX:               w.GetPanX(),
			PanY:               w.GetPanY(),
			IgnoreKeyboard:     w.GetIgnoreKeyboard(),
			IgnoreMouseFollow:  w.GetIgnoreMouseFollow(),
		}
	}
	if p := st.GetPointer(); p != nil {
		out.Pointer = PointerState{
			Kind: p.GetKind(),
			X:    p.GetX(),
			Y:    p.GetY(),
			NX:   p.GetNx(),
			NY:   p.GetNy(),
		}
	}
	if s := st.GetSettings(); s != nil {
		out.Settings = RigSettings{
			Breath:  s.GetBreath(),
			Physics: s.GetPhysics(),
			Hair:    s.GetHair(),
			Wind:    s.GetWind(),
		}
	}
	if a := st.GetAuto(); a != nil {
		out.Auto = AutoFlags{
			Blink:   a.GetBlink(),
			Breath:  a.GetBreath(),
			Idle:    a.GetIdle(),
			Physics: a.GetPhysics(),
		}
	}
	return out
}
