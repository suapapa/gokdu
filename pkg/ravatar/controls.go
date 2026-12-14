package ravatar

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	ravatarclient "github.com/suapapa/ravatar/packages/go"
	"github.com/suapapa/ravatar/packages/go/ravatarv1"
)

// SetExpression sets the persistent base expression (for example ExprNormal or ExprSmile).
func (c *Client) SetExpression(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("expression name is required")
	}
	_, err := c.raw.SetExpression(c.outgoing(ctx), name, nil)
	return err
}

// React triggers a temporary expression for duration before returning to the base expression.
func (c *Client) React(ctx context.Context, name string, duration time.Duration) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("expression name is required")
	}
	if duration <= 0 {
		return fmt.Errorf("reaction duration must be > 0")
	}
	ms := uint64(duration.Milliseconds())
	if ms == 0 {
		ms = 1
	}
	_, err := c.raw.SetExpression(c.outgoing(ctx), name, &ms)
	return err
}

// PlayMotion triggers a one-shot motion (for example MotionNod, MotionTilt, MotionHop, MotionBreeze).
func (c *Client) PlayMotion(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("motion name is required")
	}
	_, err := c.raw.PlayMotion(c.outgoing(ctx), name)
	return err
}

// LookAt aims the avatar gaze at normalized coordinates in [-1, 1].
func (c *Client) LookAt(ctx context.Context, nx, ny float64) error {
	if err := checkUnit("nx", nx); err != nil {
		return err
	}
	if err := checkUnit("ny", ny); err != nil {
		return err
	}
	_, err := c.raw.SetPointer(c.outgoing(ctx), &ravatarv1.SetPointerRequest{
		Nx: ravatarclient.Float64(nx),
		Ny: ravatarclient.Float64(ny),
	})
	return err
}

// LookAtScreen aims the avatar gaze at screen-space pixel coordinates.
func (c *Client) LookAtScreen(ctx context.Context, x, y float64) error {
	if err := checkFinite("x", x); err != nil {
		return err
	}
	if err := checkFinite("y", y); err != nil {
		return err
	}
	_, err := c.raw.SetPointer(c.outgoing(ctx), &ravatarv1.SetPointerRequest{
		X: ravatarclient.Float64(x),
		Y: ravatarclient.Float64(y),
	})
	return err
}

// ClearLook clears any forced gaze pointer.
func (c *Client) ClearLook(ctx context.Context) error {
	_, err := c.raw.SetPointer(c.outgoing(ctx), &ravatarv1.SetPointerRequest{Clear: true})
	return err
}

// Reset restores both camera view and rig parameters.
func (c *Client) Reset(ctx context.Context) error {
	_, err := c.raw.Reset(c.outgoing(ctx), nil, nil)
	return err
}

// ResetView restores only the camera view.
func (c *Client) ResetView(ctx context.Context) error {
	_, err := c.raw.Reset(c.outgoing(ctx), ravatarclient.Bool(true), ravatarclient.Bool(false))
	return err
}

// ResetParams restores only rig parameters.
func (c *Client) ResetParams(ctx context.Context) error {
	_, err := c.raw.Reset(c.outgoing(ctx), ravatarclient.Bool(false), ravatarclient.Bool(true))
	return err
}

// SetParams updates named Live2D parameters and optionally pins them.
func (c *Client) SetParams(ctx context.Context, params map[string]float64, pin bool) error {
	if len(params) == 0 {
		return nil
	}
	updates := make(map[string]*float64, len(params))
	for k, v := range params {
		if err := checkFinite(k, v); err != nil {
			return err
		}
		updates[k] = ravatarclient.Float64(v)
	}
	_, err := c.raw.PatchParams(c.outgoing(ctx), updates, ravatarclient.Bool(pin), nil)
	return err
}

// ClearPins unpins the named parameters, or all pinned parameters when keys is empty.
func (c *Client) ClearPins(ctx context.Context, keys ...string) error {
	_, err := c.raw.ClearPins(c.outgoing(ctx), keys...)
	return err
}

// SetPartVisible shows or hides a character part layer by ID.
func (c *Client) SetPartVisible(ctx context.Context, id string, visible bool) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("part id is required")
	}
	_, err := c.raw.SetPartVisible(c.outgoing(ctx), id, visible)
	return err
}

// SetZoom sets the camera zoom factor.
func (c *Client) SetZoom(ctx context.Context, zoom float64) error {
	if err := checkFinite("zoom", zoom); err != nil {
		return err
	}
	return c.PatchWindow(ctx, WithZoom(zoom))
}

// SetPan sets the camera pan offset.
func (c *Client) SetPan(ctx context.Context, x, y float64) error {
	if err := checkFinite("pan_x", x); err != nil {
		return err
	}
	if err := checkFinite("pan_y", y); err != nil {
		return err
	}
	return c.PatchWindow(ctx, WithPan(x, y))
}

// SetMode changes the avatar behavior mode (for example "follow").
func (c *Client) SetMode(ctx context.Context, mode string) error {
	if strings.TrimSpace(mode) == "" {
		return fmt.Errorf("mode is required")
	}
	return c.PatchToggles(ctx, WithMode(mode))
}

// SetBackground changes the background style or color.
func (c *Client) SetBackground(ctx context.Context, bg string) error {
	return c.PatchToggles(ctx, WithBackground(bg))
}

// WindowOption configures PatchWindow.
type WindowOption func(*ravatarv1.PatchWindowRequest)

// WithTransparentOverlay toggles transparent overlay mode.
func WithTransparentOverlay(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.TransparentOverlay = ravatarclient.Bool(v) }
}

// WithClickThrough toggles mouse click-through.
func WithClickThrough(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.ClickThrough = ravatarclient.Bool(v) }
}

// WithAlwaysOnTop toggles always-on-top window behavior.
func WithAlwaysOnTop(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.AlwaysOnTop = ravatarclient.Bool(v) }
}

// WithVisible shows or hides the window.
func WithVisible(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.Visible = ravatarclient.Bool(v) }
}

// WithGlobalCursor toggles global cursor tracking.
func WithGlobalCursor(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.GlobalCursor = ravatarclient.Bool(v) }
}

// WithControlPanelOpen opens or closes the control panel.
func WithControlPanelOpen(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.ControlPanelOpen = ravatarclient.Bool(v) }
}

// WithWindowPos moves the window to (x, y).
func WithWindowPos(x, y int32) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) {
		r.X = ravatarclient.Int32(x)
		r.Y = ravatarclient.Int32(y)
	}
}

// WithWindowSize resizes the window to (width, height).
func WithWindowSize(width, height uint32) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) {
		r.Width = ravatarclient.Uint32(width)
		r.Height = ravatarclient.Uint32(height)
	}
}

// WithZoom sets camera zoom.
func WithZoom(zoom float64) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.Zoom = ravatarclient.Float64(zoom) }
}

// WithPan sets camera pan (x, y).
func WithPan(x, y float64) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) {
		r.PanX = ravatarclient.Float64(x)
		r.PanY = ravatarclient.Float64(y)
	}
}

// WithIgnoreKeyboard toggles ignoring keyboard shortcuts.
func WithIgnoreKeyboard(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.IgnoreKeyboard = ravatarclient.Bool(v) }
}

// WithIgnoreMouseFollow toggles ignoring mouse follow.
func WithIgnoreMouseFollow(v bool) WindowOption {
	return func(r *ravatarv1.PatchWindowRequest) { r.IgnoreMouseFollow = ravatarclient.Bool(v) }
}

// PatchWindow updates window and camera fields in one RPC.
func (c *Client) PatchWindow(ctx context.Context, opts ...WindowOption) error {
	if len(opts) == 0 {
		return nil
	}
	req := &ravatarv1.PatchWindowRequest{}
	for _, opt := range opts {
		if opt != nil {
			opt(req)
		}
	}
	_, err := c.raw.PatchWindow(c.outgoing(ctx), req)
	return err
}

// ToggleOption configures PatchToggles.
type ToggleOption func(*ravatarv1.PatchTogglesRequest)

// WithMode sets the interaction mode.
func WithMode(mode string) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Mode = ravatarclient.String(mode) }
}

// WithBlink enables or disables automatic blinking.
func WithBlink(v bool) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Blink = ravatarclient.Bool(v) }
}

// WithBreath enables or disables automatic breathing.
func WithBreath(v bool) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Breath = ravatarclient.Bool(v) }
}

// WithPhysics enables or disables rig physics.
func WithPhysics(v bool) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Physics = ravatarclient.Bool(v) }
}

// WithIdle enables or disables idle motion.
func WithIdle(v bool) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Idle = ravatarclient.Bool(v) }
}

// WithWire enables or disables wireframe rendering.
func WithWire(v bool) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Wire = ravatarclient.Bool(v) }
}

// WithLayers enables or disables layer debug view.
func WithLayers(v bool) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Layers = ravatarclient.Bool(v) }
}

// WithBackground sets the background style or color.
func WithBackground(bg string) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.Bg = ravatarclient.String(bg) }
}

// WithGlobalCursorToggle enables or disables global cursor tracking via toggles.
func WithGlobalCursorToggle(v bool) ToggleOption {
	return func(r *ravatarv1.PatchTogglesRequest) { r.GlobalCursor = ravatarclient.Bool(v) }
}

// PatchToggles updates behavior toggles in one RPC.
func (c *Client) PatchToggles(ctx context.Context, opts ...ToggleOption) error {
	if len(opts) == 0 {
		return nil
	}
	req := &ravatarv1.PatchTogglesRequest{}
	for _, opt := range opts {
		if opt != nil {
			opt(req)
		}
	}
	_, err := c.raw.PatchToggles(c.outgoing(ctx), req)
	return err
}

// SettingOption configures PatchSettings.
type SettingOption func(*ravatarv1.PatchSettingsRequest)

// WithBreathStrength sets breathing animation strength.
func WithBreathStrength(v float64) SettingOption {
	return func(r *ravatarv1.PatchSettingsRequest) { r.Breath = ravatarclient.Float64(v) }
}

// WithPhysicsStrength sets physics strength.
func WithPhysicsStrength(v float64) SettingOption {
	return func(r *ravatarv1.PatchSettingsRequest) { r.Physics = ravatarclient.Float64(v) }
}

// WithHairStrength sets hair physics strength.
func WithHairStrength(v float64) SettingOption {
	return func(r *ravatarv1.PatchSettingsRequest) { r.Hair = ravatarclient.Float64(v) }
}

// WithWindStrength sets wind strength.
func WithWindStrength(v float64) SettingOption {
	return func(r *ravatarv1.PatchSettingsRequest) { r.Wind = ravatarclient.Float64(v) }
}

// PatchSettings updates animation strength multipliers in one RPC.
func (c *Client) PatchSettings(ctx context.Context, opts ...SettingOption) error {
	if len(opts) == 0 {
		return nil
	}
	req := &ravatarv1.PatchSettingsRequest{}
	for _, opt := range opts {
		if opt != nil {
			opt(req)
		}
	}
	_, err := c.raw.PatchSettings(c.outgoing(ctx), req)
	return err
}

func checkFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s must be finite", name)
	}
	return nil
}

func checkUnit(name string, v float64) error {
	if err := checkFinite(name, v); err != nil {
		return err
	}
	if v < -1 || v > 1 {
		return fmt.Errorf("%s must be between -1 and 1", name)
	}
	return nil
}
