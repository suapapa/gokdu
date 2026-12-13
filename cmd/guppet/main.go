package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/suapapa/guppet/internal/audio"
	"github.com/suapapa/guppet/internal/avatar"
	"github.com/suapapa/guppet/internal/cue"
	"github.com/suapapa/guppet/internal/envfile"
	"github.com/suapapa/guppet/internal/plan"
	"github.com/suapapa/guppet/internal/script"
	"github.com/suapapa/guppet/internal/sync"
	"github.com/suapapa/guppet/internal/tts"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "guppet: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if err := envfile.Load(".env"); err != nil {
		return err
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: guppet <health|play|plan|speak> [flags]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch args[0] {
	case "health":
		return cmdHealth(ctx, args[1:])
	case "play":
		return cmdPlay(ctx, args[1:])
	case "plan":
		return cmdPlan(ctx, args[1:])
	case "speak":
		return cmdSpeak(ctx, args[1:])
	case "-h", "--help", "help":
		fmt.Println("usage: guppet <health|play|plan|speak> [flags]")
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func defaultAddr() string {
	if v := strings.TrimSpace(os.Getenv("GUPPET_RAVARTAR_ADDR")); v != "" {
		return v
	}
	return avatar.DefaultAddr
}

func cmdHealth(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("health", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr(), "Ravatar gRPC address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client, err := avatar.Dial(ctx, *addr)
	if err != nil {
		return err
	}
	defer client.Close()
	info, err := client.Info(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("status=%s version=%s character=%s headless=%v addr=%s\n", info.Status, info.Version, info.Character, info.Headless, *addr)
	return nil
}

func cmdPlay(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("play", flag.ContinueOnError)
	cuePath := fs.String("cue", "", "cue sheet path")
	addr := fs.String("addr", "", "Ravatar gRPC address")
	dry := fs.Bool("dry-run", false, "print cues without playing")
	resetEnd := fs.Bool("reset-end", true, "return to the normal expression when playback ends")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *cuePath == "" {
		return fmt.Errorf("play requires --cue")
	}
	return playSheet(ctx, *cuePath, *addr, *dry, *resetEnd)
}

func playSheet(ctx context.Context, cuePath, addr string, dry, resetEnd bool) error {
	sheet, err := cue.Load(cuePath)
	if err != nil {
		return err
	}
	audioPath := cue.ResolveAudio(cuePath, sheet.Audio.Path)
	pcm, err := audio.DecodeFile(audioPath)
	if err != nil {
		return err
	}
	sheet.Audio.DurationMS = pcm.Duration().Milliseconds()
	if err := cue.Validate(sheet); err != nil {
		return err
	}
	if dry {
		sync.DryRun(os.Stdout, sheet)
		return nil
	}
	if addr == "" {
		addr = sheet.Avatar.Addr
	}
	if addr == "" {
		addr = defaultAddr()
	}
	client, err := avatar.Dial(ctx, addr)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.Health(ctx); err != nil {
		return fmt.Errorf("ravartar health: %w", err)
	}
	if sheet.Avatar.Character != "" {
		if err := client.SwitchCharacter(ctx, sheet.Avatar.Character); err != nil {
			return err
		}
	}
	player, err := audio.NewPlayer(pcm)
	if err != nil {
		return err
	}
	defer player.Close()
	if err := player.Play(); err != nil {
		return err
	}
	runner := &sync.Runner{Avatar: client, PCM: pcm}
	errCh := make(chan error, 1)
	go func() {
		errCh <- runner.Run(ctx, sheet, player, sync.Options{Log: os.Stderr, ResetAtEnd: resetEnd})
	}()
	if err := player.Wait(ctx); err != nil {
		return err
	}
	select {
	case err := <-errCh:
		return err
	case <-time.After(2 * time.Second):
		return fmt.Errorf("cue runner did not finish")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func cmdPlan(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	scriptPath := fs.String("script", "", "script path")
	audioPath := fs.String("audio", "", "audio path")
	out := fs.String("o", "", "output cue sheet")
	addr := fs.String("addr", defaultAddr(), "Ravatar gRPC address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *scriptPath == "" || *audioPath == "" || *out == "" {
		return fmt.Errorf("plan requires --script, --audio, and -o")
	}
	return writePlan(ctx, *scriptPath, *audioPath, *out, *addr)
}

func writePlan(ctx context.Context, scriptPath, audioPath, out, addr string) error {
	src, err := os.ReadFile(scriptPath)
	if err != nil {
		return err
	}
	pcm, err := audio.DecodeFile(audioPath)
	if err != nil {
		return err
	}
	rel := audioPath
	if absAudio, err1 := filepath.Abs(audioPath); err1 == nil {
		if absOut, err2 := filepath.Abs(out); err2 == nil {
			if r, err3 := filepath.Rel(filepath.Dir(absOut), absAudio); err3 == nil {
				rel = r
			}
		}
	}
	sheet, err := plan.Rules{}.Plan(ctx, plan.Input{
		ID:        strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)),
		Script:    string(src),
		AudioPath: rel,
		PCM:       pcm,
		Addr:      addr,
	})
	if err != nil {
		return err
	}
	return cue.Save(out, sheet)
}

func cmdSpeak(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("speak", flag.ContinueOnError)
	scriptPath := fs.String("script", "", "script path")
	outDir := fs.String("out-dir", "", "output directory")
	voice := fs.String("voice", tts.DefaultVoice, "TTS voice")
	speed := fs.Float64("speed", tts.DefaultSpeed, "TTS speed")
	instructions := fs.String("instructions", "", "TTS style instructions")
	addr := fs.String("addr", defaultAddr(), "Ravatar gRPC address")
	noPlay := fs.Bool("no-play", false, "write audio and cue sheet without playing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *scriptPath == "" || *outDir == "" {
		return fmt.Errorf("speak requires --script and --out-dir")
	}
	src, err := os.ReadFile(*scriptPath)
	if err != nil {
		return err
	}
	spoken, err := script.SpokenText(string(src))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	client, err := tts.NewFromEnv()
	if err != nil {
		return err
	}
	mp3Path := filepath.Join(*outDir, "speech.mp3")
	if _, err := client.Synthesize(ctx, tts.Options{
		Input:        spoken,
		Voice:        *voice,
		Speed:        *speed,
		Instructions: *instructions,
		Output:       mp3Path,
	}); err != nil {
		return err
	}
	cuePath := filepath.Join(*outDir, "sheet.yaml")
	scriptCopy := filepath.Join(*outDir, "script.txt")
	if err := os.WriteFile(scriptCopy, src, 0o644); err != nil {
		return err
	}
	if err := writePlan(ctx, scriptCopy, mp3Path, cuePath, *addr); err != nil {
		return err
	}
	fmt.Printf("wrote %s and %s\n", mp3Path, cuePath)
	if *noPlay {
		return nil
	}
	return playSheet(ctx, cuePath, *addr, false, true)
}
