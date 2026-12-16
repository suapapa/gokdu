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
	"github.com/suapapa/guppet/internal/debuglog"
	"github.com/suapapa/guppet/internal/direct"
	"github.com/suapapa/guppet/internal/doctor"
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
	if len(args) > 0 {
		debuglog.Debugf("command %s", args[0])
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: guppet <health|doctor|play|plan|sheet|speak|direct> [flags]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch args[0] {
	case "health":
		return cmdHealth(ctx, args[1:])
	case "doctor":
		return cmdDoctor(ctx, args[1:])
	case "play":
		return cmdPlay(ctx, args[1:])
	case "plan":
		return cmdPlan(ctx, args[1:])
	case "sheet":
		return cmdSheet(ctx, args[1:])
	case "speak":
		return cmdSpeak(ctx, args[1:])
	case "direct":
		return cmdDirect(ctx, args[1:])
	case "-h", "--help", "help":
		fmt.Println("usage: guppet <health|doctor|play|plan|sheet|speak|direct> [flags]")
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
	debuglog.Debugf("health dial %s", *addr)
	client, err := avatar.Dial(ctx, *addr)
	if err != nil {
		return err
	}
	defer client.Close()
	info, err := client.Info(ctx)
	if err != nil {
		return err
	}
	debuglog.Debugf("health status=%s version=%s character=%s headless=%v", info.Status, info.Version, info.Character, info.Headless)
	fmt.Printf("status=%s version=%s character=%s headless=%v addr=%s\n", info.Status, info.Version, info.Character, info.Headless, *addr)
	return nil
}

func cmdDoctor(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr(), "Ravatar gRPC address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	report := doctor.Run(ctx, doctor.Options{
		Addr:     *addr,
		RepoRoot: cwd,
	})
	if err := report.Write(os.Stdout); err != nil {
		return err
	}
	if !report.OK() {
		return fmt.Errorf("doctor found %d issue(s)", report.FailedCount())
	}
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
	debuglog.Debugf("play load cue %s", cuePath)
	sheet, err := cue.Load(cuePath)
	if err != nil {
		return err
	}
	audioPath := cue.ResolveAudio(cuePath, sheet.Audio.Path)
	debuglog.Debugf("play decode %s", audioPath)
	pcm, err := audio.DecodeFile(audioPath)
	if err != nil {
		return err
	}
	sheet.Audio.DurationMS = pcm.Duration().Milliseconds()
	debuglog.Debugf("play audio duration_ms=%d samples=%d rate=%d channels=%d cues=%d", sheet.Audio.DurationMS, len(pcm.Samples), pcm.SampleRate, pcm.Channels, len(sheet.Cues))
	if err := cue.Validate(sheet); err != nil {
		return err
	}
	if dry {
		debuglog.Debugf("play dry-run")
		sync.DryRun(os.Stdout, sheet)
		return nil
	}
	if addr == "" {
		addr = sheet.Avatar.Addr
	}
	if addr == "" {
		addr = defaultAddr()
	}
	debuglog.Debugf("play dial %s", addr)
	client, err := avatar.Dial(ctx, addr)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.Health(ctx); err != nil {
		return fmt.Errorf("ravatar health: %w", err)
	}
	debuglog.Debugf("play health ok")
	player, err := audio.NewPlayer(pcm)
	if err != nil {
		return err
	}
	defer player.Close()
	start := player.Play
	if sheet.Record {
		start = player.PlayMuted
	}
	if err := start(); err != nil {
		return err
	}
	debuglog.Debugf("play speaker started")
	runner := &sync.Runner{Avatar: client, PCM: pcm}
	errCh := make(chan error, 1)
	go func() {
		errCh <- runner.Run(ctx, sheet, player, sync.Options{Log: os.Stderr, ResetAtEnd: resetEnd})
	}()
	if err := player.Wait(ctx); err != nil {
		return err
	}
	debuglog.Debugf("play speaker finished")
	select {
	case err := <-errCh:
		if err == nil {
			debuglog.Debugf("play cues finished")
		}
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
	text := fs.String("text", "", "script text")
	audioPath := fs.String("audio", "", "audio path")
	out := fs.String("o", "", "output cue sheet")
	addr := fs.String("addr", defaultAddr(), "Ravatar gRPC address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *audioPath == "" || *out == "" || ((*scriptPath == "") == (*text == "")) {
		return fmt.Errorf("plan requires --audio, -o, and exactly one of --script or --text")
	}
	if *scriptPath != "" && strings.EqualFold(filepath.Ext(*scriptPath), ".srt") {
		return writeSRTPlan(ctx, *scriptPath, *audioPath, *out, *addr)
	}
	src, err := readScriptInput(*scriptPath, *text)
	if err != nil {
		return err
	}
	sourceLabel := "--text"
	if *scriptPath != "" {
		sourceLabel = *scriptPath
	}
	return writePlanText(ctx, sourceLabel, src, *audioPath, *out, *addr)
}

func writeSRTPlan(ctx context.Context, scriptPath, audioPath, out, addr string) error {
	src, err := os.ReadFile(scriptPath)
	if err != nil {
		return err
	}
	client, err := direct.NewFromEnv()
	if err != nil {
		return fmt.Errorf("srt planning: %w", err)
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
	sheet, err := plan.FromSRT(ctx, plan.SRTInput{
		ID:        strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)),
		Source:    string(src),
		AudioPath: rel,
		PCM:       pcm,
		Addr:      addr,
		Director:  client,
	})
	if err != nil {
		return err
	}
	sheet.Avatar.Character = ""
	debuglog.Debugf("plan srt wrote %s cues=%d duration_ms=%d", out, len(sheet.Cues), sheet.Audio.DurationMS)
	return cue.Save(out, sheet)
}

func writePlan(ctx context.Context, scriptPath, audioPath, out, addr string) error {
	src, err := os.ReadFile(scriptPath)
	if err != nil {
		return err
	}
	return writePlanText(ctx, scriptPath, string(src), audioPath, out, addr)
}

func writePlanText(ctx context.Context, sourceLabel, src, audioPath, out, addr string) error {
	debuglog.Debugf("plan script %s audio %s", sourceLabel, audioPath)
	directed, err := directScript(ctx, src)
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
		Script:    directed,
		AudioPath: rel,
		PCM:       pcm,
		Addr:      addr,
	})
	if err != nil {
		return err
	}
	sheet.Avatar.Character = ""
	debuglog.Debugf("plan wrote %s cues=%d duration_ms=%d", out, len(sheet.Cues), sheet.Audio.DurationMS)
	for _, ev := range sheet.Cues {
		debuglog.Debugf("plan cue at_ms=%d do=%s name=%s", ev.AtMS, ev.Do, ev.Name)
	}
	return cue.Save(out, sheet)
}

func cmdSheet(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("sheet", flag.ContinueOnError)
	scriptPath := fs.String("script", "", "script path")
	text := fs.String("text", "", "script text")
	outDir := fs.String("out-dir", "", "output directory; empty creates a temporary directory")
	voice := fs.String("voice", tts.DefaultVoice, "TTS voice")
	speed := fs.Float64("speed", tts.DefaultSpeed, "TTS speed")
	instructions := fs.String("instructions", "", "TTS style instructions")
	addr := fs.String("addr", defaultAddr(), "Ravatar gRPC address stored in the sheet")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dir := *outDir
	createdTemp := false
	if dir == "" {
		tmp, err := os.MkdirTemp("", "guppet-sheet-*")
		if err != nil {
			return err
		}
		dir = tmp
		createdTemp = true
	}
	cuePath, err := writeSpokenSheet(ctx, *scriptPath, *text, dir, *voice, *speed, *instructions, *addr)
	if err != nil {
		if createdTemp {
			_ = os.RemoveAll(dir)
		}
		return err
	}
	fmt.Println(cuePath)
	return nil
}

func writeSpokenSheet(ctx context.Context, scriptPath, text, outDir, voice string, speed float64, instructions, addr string) (string, error) {
	if (scriptPath == "") == (text == "") {
		return "", fmt.Errorf("requires exactly one of --script or --text")
	}
	var src []byte
	var err error
	if text != "" {
		src = []byte(text)
	} else {
		src, err = os.ReadFile(scriptPath)
		if err != nil {
			return "", err
		}
	}
	debuglog.Debugf("speak input %q", string(src))
	directed, err := directScript(ctx, string(src))
	if err != nil {
		return "", err
	}
	src = []byte(directed)
	spoken, err := script.SpokenText(string(src))
	if err != nil {
		return "", err
	}
	debuglog.Debugf("speak spoken %q voice=%s speed=%g out=%s", spoken, voice, speed, outDir)
	client, err := tts.NewFromEnv()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	mp3Path := filepath.Join(outDir, "speech.mp3")
	debuglog.Debugf("tts synthesize start")
	if _, err := client.Synthesize(ctx, tts.Options{
		Input:        spoken,
		Voice:        voice,
		Speed:        speed,
		Instructions: instructions,
		Output:       mp3Path,
	}); err != nil {
		return "", err
	}
	debuglog.Debugf("tts wrote %s", mp3Path)
	cuePath := filepath.Join(outDir, "sheet.yaml")
	scriptCopy := filepath.Join(outDir, "script.txt")
	if err := os.WriteFile(scriptCopy, src, 0o644); err != nil {
		return "", err
	}
	if err := writePlan(ctx, scriptCopy, mp3Path, cuePath, addr); err != nil {
		return "", err
	}
	return cuePath, nil
}

func directScript(ctx context.Context, src string) (string, error) {
	debuglog.Debugf("direct apply start")
	out, changed, err := direct.Apply(ctx, src)
	if err != nil {
		return "", err
	}
	debuglog.Debugf("direct apply changed=%v", changed)
	if changed {
		fmt.Fprintf(os.Stderr, "directed script:\n%s\n", out)
	}
	return out, nil
}

func readScriptInput(scriptPath, text string) (string, error) {
	if (scriptPath == "") == (text == "") {
		return "", fmt.Errorf("requires exactly one of --script or --text")
	}
	if text != "" {
		return text, nil
	}
	src, err := os.ReadFile(scriptPath)
	if err != nil {
		return "", err
	}
	return string(src), nil
}

func cmdDirect(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("direct", flag.ContinueOnError)
	scriptPath := fs.String("script", "", "script path")
	text := fs.String("text", "", "script text")
	out := fs.String("o", "", "output path; empty writes the directed script to stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src, err := readScriptInput(*scriptPath, *text)
	if err != nil {
		if strings.Contains(err.Error(), "exactly one of --script or --text") {
			return fmt.Errorf("direct requires exactly one of --script or --text")
		}
		return err
	}
	tagged, err := script.Parse(src)
	if err != nil {
		return err
	}
	hasTag := false
	for _, sentence := range tagged.Sentences {
		if len(sentence.Tags) > 0 {
			hasTag = true
			break
		}
	}
	debuglog.Debugf("direct input %q tagged=%v", src, hasTag)
	directed := src
	if !hasTag {
		client, err := direct.NewFromEnv()
		if err != nil {
			return fmt.Errorf("direct: %w", err)
		}
		directed, err = client.Annotate(ctx, src)
		if err != nil {
			return err
		}
		debuglog.Debugf("direct result %q", directed)
	}
	if *out == "" {
		fmt.Println(directed)
		return nil
	}
	return os.WriteFile(*out, []byte(directed+"\n"), 0o644)
}

func cmdSpeak(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("speak", flag.ContinueOnError)
	scriptPath := fs.String("script", "", "script path")
	text := fs.String("text", "", "script text")
	outDir := fs.String("out-dir", "work/speak", "output directory")
	voice := fs.String("voice", tts.DefaultVoice, "TTS voice")
	speed := fs.Float64("speed", tts.DefaultSpeed, "TTS speed")
	instructions := fs.String("instructions", "", "TTS style instructions")
	addr := fs.String("addr", defaultAddr(), "Ravatar gRPC address")
	noPlay := fs.Bool("no-play", false, "write audio and cue sheet without playing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cuePath, err := writeSpokenSheet(ctx, *scriptPath, *text, *outDir, *voice, *speed, *instructions, *addr)
	if err != nil {
		if strings.Contains(err.Error(), "exactly one of --script or --text") {
			return fmt.Errorf("speak requires exactly one of --script or --text")
		}
		return err
	}
	fmt.Printf("wrote %s\n", cuePath)
	if *noPlay {
		debuglog.Debugf("speak skip playback")
		return nil
	}
	debuglog.Debugf("speak play %s", cuePath)
	return playSheet(ctx, cuePath, *addr, false, true)
}
