package ravatar

import (
	"context"
	"io"
	"math"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/suapapa/ravatar/packages/go/ravatarv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"
)

type fakeServer struct {
	ravatarv1.UnimplementedRavatarServer
	mu          sync.Mutex
	healthResp  *ravatarv1.HealthResponse
	lastAuth    string
	exprReq     *ravatarv1.SetExpressionRequest
	motionName  string
	pointerReq  *ravatarv1.SetPointerRequest
	charName    string
	resetReqs   []*ravatarv1.ResetRequest
	paramsReq   *ravatarv1.PatchParamsRequest
	clearPins   *ravatarv1.ClearPinsRequest
	partReq     *ravatarv1.SetPartVisibleRequest
	windowReq   *ravatarv1.PatchWindowRequest
	togglesReq  *ravatarv1.PatchTogglesRequest
	settingsReq *ravatarv1.PatchSettingsRequest
	talkReqs    []*ravatarv1.TalkRequest
	talkFrames  []*ravatarv1.TalkFrame
	watchStates []*ravatarv1.State
}

func (s *fakeServer) recordAuth(ctx context.Context) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return
	}
	if vals := md.Get("authorization"); len(vals) > 0 {
		s.mu.Lock()
		s.lastAuth = vals[0]
		s.mu.Unlock()
	}
}

func (s *fakeServer) Health(_ context.Context, _ *ravatarv1.HealthRequest) (*ravatarv1.HealthResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.healthResp != nil {
		return s.healthResp, nil
	}
	return &ravatarv1.HealthResponse{
		Status:    "ok",
		Version:   "0.1.0",
		Character: "go-gopher",
		Headless:  false,
	}, nil
}

func (s *fakeServer) GetState(ctx context.Context, _ *ravatarv1.GetStateRequest) (*ravatarv1.State, error) {
	s.recordAuth(ctx)
	react := "smile"
	motion := "nod"
	return &ravatarv1.State{
		Character:    "go-gopher",
		Language:     "ko",
		Mode:         "follow",
		Expr:         "normal",
		ReactExpr:    &react,
		ActiveMotion: &motion,
		Talking:      true,
		LiveTalkOpen: 0.4,
		Fps:          60,
		Pins:         map[string]float64{"ParamAngleX": 12},
		Window:       &ravatarv1.WindowState{Width: 640, Height: 480, Zoom: 1.25},
		Pointer:      &ravatarv1.Pointer{Kind: "normalized", Nx: 0.2, Ny: -0.1},
		Settings:     &ravatarv1.RigSettings{Breath: 1, Physics: 1, Hair: 1, Wind: 0.2},
		Auto:         &ravatarv1.AutoFlags{Blink: true, Breath: true, Idle: true, Physics: true},
	}, nil
}

func (s *fakeServer) WatchState(req *ravatarv1.WatchStateRequest, stream ravatarv1.Ravatar_WatchStateServer) error {
	s.recordAuth(stream.Context())
	s.mu.Lock()
	states := append([]*ravatarv1.State(nil), s.watchStates...)
	s.mu.Unlock()
	for _, st := range states {
		if err := stream.Send(st); err != nil {
			return err
		}
	}
	_ = req.GetIntervalMs()
	return nil
}

func (s *fakeServer) ListCharacters(ctx context.Context, _ *ravatarv1.ListCharactersRequest) (*ravatarv1.ListCharactersResponse, error) {
	s.recordAuth(ctx)
	ko := "고퍼"
	en := "Go Gopher"
	return &ravatarv1.ListCharactersResponse{
		Active: "go-gopher",
		Characters: []*ravatarv1.Character{
			{
				Slug: "go-gopher",
				Dir:  "/chars/go-gopher",
				Name: &ravatarv1.LocalizedText{Ko: &ko, En: &en},
			},
		},
	}, nil
}

func (s *fakeServer) SwitchCharacter(ctx context.Context, req *ravatarv1.SwitchCharacterRequest) (*ravatarv1.SwitchCharacterResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.charName = req.GetCharacter()
	s.mu.Unlock()
	return &ravatarv1.SwitchCharacterResponse{}, nil
}

func (s *fakeServer) SetExpression(ctx context.Context, req *ravatarv1.SetExpressionRequest) (*ravatarv1.SetExpressionResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.exprReq = req
	s.mu.Unlock()
	return &ravatarv1.SetExpressionResponse{}, nil
}

func (s *fakeServer) PlayMotion(ctx context.Context, req *ravatarv1.PlayMotionRequest) (*ravatarv1.PlayMotionResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.motionName = req.GetName()
	s.mu.Unlock()
	return &ravatarv1.PlayMotionResponse{}, nil
}

func (s *fakeServer) SetPointer(ctx context.Context, req *ravatarv1.SetPointerRequest) (*ravatarv1.SetPointerResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.pointerReq = req
	s.mu.Unlock()
	return &ravatarv1.SetPointerResponse{}, nil
}

func (s *fakeServer) Reset(ctx context.Context, req *ravatarv1.ResetRequest) (*ravatarv1.State, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.resetReqs = append(s.resetReqs, req)
	s.mu.Unlock()
	return &ravatarv1.State{Character: "go-gopher"}, nil
}

func (s *fakeServer) PatchParams(ctx context.Context, req *ravatarv1.PatchParamsRequest) (*ravatarv1.PatchParamsResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.paramsReq = req
	s.mu.Unlock()
	return &ravatarv1.PatchParamsResponse{}, nil
}

func (s *fakeServer) ClearPins(ctx context.Context, req *ravatarv1.ClearPinsRequest) (*ravatarv1.ClearPinsResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.clearPins = req
	s.mu.Unlock()
	return &ravatarv1.ClearPinsResponse{}, nil
}

func (s *fakeServer) SetPartVisible(ctx context.Context, req *ravatarv1.SetPartVisibleRequest) (*ravatarv1.SetPartVisibleResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.partReq = req
	s.mu.Unlock()
	return &ravatarv1.SetPartVisibleResponse{}, nil
}

func (s *fakeServer) PatchWindow(ctx context.Context, req *ravatarv1.PatchWindowRequest) (*ravatarv1.WindowState, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.windowReq = req
	s.mu.Unlock()
	return &ravatarv1.WindowState{}, nil
}

func (s *fakeServer) PatchToggles(ctx context.Context, req *ravatarv1.PatchTogglesRequest) (*ravatarv1.PatchTogglesResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.togglesReq = req
	s.mu.Unlock()
	return &ravatarv1.PatchTogglesResponse{}, nil
}

func (s *fakeServer) PatchSettings(ctx context.Context, req *ravatarv1.PatchSettingsRequest) (*ravatarv1.PatchSettingsResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.settingsReq = req
	s.mu.Unlock()
	return &ravatarv1.PatchSettingsResponse{}, nil
}

func (s *fakeServer) Talk(ctx context.Context, req *ravatarv1.TalkRequest) (*ravatarv1.TalkResponse, error) {
	s.recordAuth(ctx)
	s.mu.Lock()
	s.talkReqs = append(s.talkReqs, req)
	s.mu.Unlock()
	return &ravatarv1.TalkResponse{}, nil
}

func (s *fakeServer) StreamTalk(stream ravatarv1.Ravatar_StreamTalkServer) error {
	s.recordAuth(stream.Context())
	for {
		frame, err := stream.Recv()
		if err == io.EOF {
			return stream.SendAndClose(&ravatarv1.TalkResponse{})
		}
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.talkFrames = append(s.talkFrames, frame)
		s.mu.Unlock()
	}
}

func dialTestServer(t *testing.T, srv *fakeServer, opts ...Option) *Client {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	gs := grpc.NewServer()
	ravatarv1.RegisterRavatarServer(gs, srv)
	go func() {
		_ = gs.Serve(lis)
	}()
	t.Cleanup(func() {
		gs.Stop()
		_ = lis.Close()
	})
	allOpts := append([]Option{
		WithDialOptions(grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		})),
	}, opts...)
	client, err := Dial(context.Background(), "passthrough:///bufnet", allOpts...)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestHealthStateCharactersAndAuth(t *testing.T) {
	t.Setenv("RAVARTAR_API_TOKEN", "")
	t.Setenv("RAVATAR_API_TOKEN", "env-token")
	srv := &fakeServer{
		watchStates: []*ravatarv1.State{
			{Character: "go-gopher", Expr: "normal"},
			{Character: "go-gopher", Expr: "smile"},
		},
	}
	client := dialTestServer(t, srv)
	ctx := context.Background()

	if client.Raw() == nil {
		t.Fatal("Raw() returned nil")
	}
	if err := client.Health(ctx); err != nil {
		t.Fatalf("Health: %v", err)
	}
	info, err := client.Info(ctx)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Status != "ok" || info.Character != "go-gopher" {
		t.Fatalf("info = %+v", info)
	}

	st, err := client.State(ctx)
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if st.Expression != "normal" || st.Reaction != "smile" || st.ActiveMotion != "nod" || st.Window.Zoom != 1.25 || st.Pins["ParamAngleX"] != 12 {
		t.Fatalf("state = %+v", st)
	}

	var watched []string
	if err := client.WatchState(ctx, 20*time.Millisecond, func(s State) error {
		watched = append(watched, s.Expression)
		return nil
	}); err != nil {
		t.Fatalf("WatchState: %v", err)
	}
	if len(watched) != 2 || watched[0] != "normal" || watched[1] != "smile" {
		t.Fatalf("watched = %v", watched)
	}

	active, chars, err := client.Characters(ctx)
	if err != nil {
		t.Fatalf("Characters: %v", err)
	}
	if active != "go-gopher" || len(chars) != 1 || chars[0].Name.Preferred() != "Go Gopher" {
		t.Fatalf("characters = %q %+v", active, chars)
	}
	if err := client.SwitchCharacter(ctx, "hiyori"); err != nil {
		t.Fatalf("SwitchCharacter: %v", err)
	}

	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.lastAuth != "Bearer env-token" {
		t.Fatalf("lastAuth = %q", srv.lastAuth)
	}
	if srv.charName != "hiyori" {
		t.Fatalf("charName = %q", srv.charName)
	}
}

func TestHealthNonOKReturnsError(t *testing.T) {
	srv := &fakeServer{healthResp: &ravatarv1.HealthResponse{Status: "starting"}}
	client := dialTestServer(t, srv, WithToken(""))
	err := client.Health(context.Background())
	if err == nil || err.Error() != `ravatar health status "starting"` {
		t.Fatalf("Health err = %v", err)
	}
}

func TestExpressionsMotionsGazeAndReset(t *testing.T) {
	srv := &fakeServer{}
	client := dialTestServer(t, srv, WithToken("tok"))
	ctx := context.Background()

	if err := client.SetExpression(ctx, ExprNormal); err != nil {
		t.Fatalf("SetExpression: %v", err)
	}
	if srv.exprReq.GetName() != ExprNormal || srv.exprReq.DurationMs != nil {
		t.Fatalf("exprReq = %+v", srv.exprReq)
	}

	if err := client.React(ctx, ExprSmile, 900*time.Millisecond); err != nil {
		t.Fatalf("React: %v", err)
	}
	if srv.exprReq.GetName() != ExprSmile || srv.exprReq.GetDurationMs() != 900 {
		t.Fatalf("react exprReq = %+v", srv.exprReq)
	}
	if err := client.React(ctx, ExprSmile, 0); err == nil {
		t.Fatal("expected error for zero reaction duration")
	}

	if err := client.PlayMotion(ctx, MotionNod); err != nil {
		t.Fatalf("PlayMotion: %v", err)
	}
	if srv.motionName != MotionNod {
		t.Fatalf("motionName = %q", srv.motionName)
	}

	if err := client.LookAt(ctx, 0.3, -0.5); err != nil {
		t.Fatalf("LookAt: %v", err)
	}
	if srv.pointerReq.GetClear() || srv.pointerReq.GetNx() != 0.3 || srv.pointerReq.GetNy() != -0.5 {
		t.Fatalf("pointerReq = %+v", srv.pointerReq)
	}
	if err := client.LookAt(ctx, 1.5, 0); err == nil {
		t.Fatal("expected out-of-range LookAt error")
	}
	if err := client.LookAt(ctx, math.NaN(), 0); err == nil {
		t.Fatal("expected NaN LookAt error")
	}
	if err := client.LookAtScreen(ctx, 320, 240); err != nil {
		t.Fatalf("LookAtScreen: %v", err)
	}
	if srv.pointerReq.GetX() != 320 || srv.pointerReq.GetY() != 240 {
		t.Fatalf("pointerReq screen = %+v", srv.pointerReq)
	}
	if err := client.ClearLook(ctx); err != nil {
		t.Fatalf("ClearLook: %v", err)
	}
	if !srv.pointerReq.GetClear() {
		t.Fatal("expected Clear=true")
	}

	if err := client.Reset(ctx); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if err := client.ResetView(ctx); err != nil {
		t.Fatalf("ResetView: %v", err)
	}
	if err := client.ResetParams(ctx); err != nil {
		t.Fatalf("ResetParams: %v", err)
	}
	if len(srv.resetReqs) != 3 {
		t.Fatalf("resetReqs len = %d", len(srv.resetReqs))
	}
	if !srv.resetReqs[1].GetView() || srv.resetReqs[1].GetParams() {
		t.Fatalf("ResetView req = %+v", srv.resetReqs[1])
	}
	if srv.resetReqs[2].GetView() || !srv.resetReqs[2].GetParams() {
		t.Fatalf("ResetParams req = %+v", srv.resetReqs[2])
	}
}

func TestParamsWindowTogglesAndSettings(t *testing.T) {
	srv := &fakeServer{}
	client := dialTestServer(t, srv, WithToken("tok"))
	ctx := context.Background()

	if err := client.SetParams(ctx, map[string]float64{"ParamAngleX": 15}, true); err != nil {
		t.Fatalf("SetParams: %v", err)
	}
	if len(srv.paramsReq.GetParams()) != 1 || !srv.paramsReq.GetPin() {
		t.Fatalf("paramsReq = %+v", srv.paramsReq)
	}
	if err := client.ClearPins(ctx, "ParamAngleX"); err != nil {
		t.Fatalf("ClearPins: %v", err)
	}
	if len(srv.clearPins.GetKeys()) != 1 || srv.clearPins.GetKeys()[0] != "ParamAngleX" {
		t.Fatalf("clearPins = %+v", srv.clearPins)
	}
	if err := client.SetPartVisible(ctx, "PartHair", false); err != nil {
		t.Fatalf("SetPartVisible: %v", err)
	}
	if srv.partReq.GetId() != "PartHair" || srv.partReq.GetVisible() {
		t.Fatalf("partReq = %+v", srv.partReq)
	}

	if err := client.PatchWindow(ctx,
		WithZoom(1.4),
		WithPan(0.1, -0.2),
		WithWindowPos(10, 20),
		WithWindowSize(800, 600),
		WithAlwaysOnTop(true),
		WithTransparentOverlay(true),
		WithClickThrough(true),
	); err != nil {
		t.Fatalf("PatchWindow: %v", err)
	}
	if srv.windowReq.GetZoom() != 1.4 || srv.windowReq.GetPanX() != 0.1 || srv.windowReq.GetWidth() != 800 || !srv.windowReq.GetAlwaysOnTop() {
		t.Fatalf("windowReq = %+v", srv.windowReq)
	}

	if err := client.SetMode(ctx, "follow"); err != nil {
		t.Fatalf("SetMode: %v", err)
	}
	if srv.togglesReq.GetMode() != "follow" {
		t.Fatalf("togglesReq = %+v", srv.togglesReq)
	}
	if err := client.SetBackground(ctx, "transparent"); err != nil {
		t.Fatalf("SetBackground: %v", err)
	}
	if srv.togglesReq.GetBg() != "transparent" {
		t.Fatalf("togglesReq bg = %+v", srv.togglesReq)
	}
	if err := client.PatchSettings(ctx, WithBreathStrength(0.8), WithWindStrength(0.3)); err != nil {
		t.Fatalf("PatchSettings: %v", err)
	}
	if srv.settingsReq.GetBreath() != 0.8 || srv.settingsReq.GetWind() != 0.3 {
		t.Fatalf("settingsReq = %+v", srv.settingsReq)
	}
}

func TestLipControlsAndStreaming(t *testing.T) {
	srv := &fakeServer{}
	client := dialTestServer(t, srv, WithToken("lip-tok"))
	ctx := context.Background()

	if err := client.SetTalking(ctx, true); err != nil {
		t.Fatalf("SetTalking: %v", err)
	}
	if err := client.SetMouth(ctx, 1.5, WithLipForm(0.25), WithLipTTL(180*time.Millisecond)); err != nil {
		t.Fatalf("SetMouth: %v", err)
	}
	if len(srv.talkReqs) != 2 {
		t.Fatalf("talkReqs len = %d", len(srv.talkReqs))
	}
	if !srv.talkReqs[0].GetTalking() {
		t.Fatal("expected Talking=true")
	}
	if srv.talkReqs[1].GetOpen() != 1 || srv.talkReqs[1].GetForm() != 0.25 || srv.talkReqs[1].GetTtlMs() != 180 {
		t.Fatalf("SetMouth req = %+v", srv.talkReqs[1])
	}

	lips, err := client.OpenLipStream(ctx, WithLipForm(0.15), WithLipTTL(150*time.Millisecond))
	if err != nil {
		t.Fatalf("OpenLipStream: %v", err)
	}
	if err := lips.Send(0.7); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if err := lips.SendPCM16([]int16{8000, -8000, 8000, -8000}, 1.0); err != nil {
		t.Fatalf("SendPCM16: %v", err)
	}
	if err := lips.CloseMouth(); err != nil {
		t.Fatalf("CloseMouth: %v", err)
	}
	if err := lips.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := lips.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := lips.Send(0.5); err == nil {
		t.Fatal("expected Send error after Close")
	}

	srv.mu.Lock()
	frames := append([]*ravatarv1.TalkFrame(nil), srv.talkFrames...)
	auth := srv.lastAuth
	srv.talkFrames = nil
	srv.mu.Unlock()

	if auth != "Bearer lip-tok" {
		t.Fatalf("auth = %q", auth)
	}
	if len(frames) != 3 {
		t.Fatalf("frames len = %d", len(frames))
	}
	if frames[0].GetOpen() != 0.7 || frames[0].GetForm() != 0.15 || frames[0].GetTtlMs() != 150 {
		t.Fatalf("frame[0] = %+v", frames[0])
	}
	if frames[1].GetOpen() <= 0 {
		t.Fatalf("expected positive PCM mouth open, got %v", frames[1].GetOpen())
	}
	if frames[2].GetOpen() != 0 {
		t.Fatalf("expected closed mouth frame, got %v", frames[2].GetOpen())
	}

	// Empty stream close still sends a closing zero frame.
	emptyLips, err := client.OpenLipStream(ctx)
	if err != nil {
		t.Fatalf("OpenLipStream empty: %v", err)
	}
	if err := emptyLips.Close(); err != nil {
		t.Fatalf("empty Close: %v", err)
	}
	srv.mu.Lock()
	emptyFrames := len(srv.talkFrames)
	srv.talkFrames = nil
	srv.mu.Unlock()
	if emptyFrames != 1 {
		t.Fatalf("empty stream frames = %d", emptyFrames)
	}

	// StreamLips drives frames until callback returns more=false.
	calls := 0
	if err := client.StreamLips(ctx, 5*time.Millisecond, func(time.Duration) (float64, bool) {
		calls++
		if calls <= 2 {
			return 0.5, true
		}
		return 0, false
	}, WithLipForm(0.1)); err != nil {
		t.Fatalf("StreamLips: %v", err)
	}
	srv.mu.Lock()
	streamed := len(srv.talkFrames)
	srv.mu.Unlock()
	if streamed != 3 {
		t.Fatalf("StreamLips frames = %d", streamed)
	}
}
