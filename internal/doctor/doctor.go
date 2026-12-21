// Package doctor checks whether Gaksi, OpenAI, TTS, and recording prerequisites are ready.
package doctor

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/suapapa/gokdu/internal/avatar"
	"github.com/suapapa/gokdu/internal/direct"
	"github.com/suapapa/gokdu/internal/tts"
)

// Status represents the outcome of a single diagnostic check.
type Status string

const (
	StatusOK   Status = "OK"
	StatusWarn Status = "WARN"
	StatusFail Status = "FAIL"
)

const defaultTimeout = 5 * time.Second

var recorderRelPath = filepath.Join("skills", "record-gaksi", "scripts", "record-gaksi.py")

var requiredRecordTools = []string{"python3", "screencapture", "ffmpeg", "ffprobe", "swift"}

// Check is a single diagnostic result in a doctor report.
type Check struct {
	Name   string
	Status Status
	Detail string
	Hint   string
}

// Report collects diagnostic check results.
type Report struct {
	Checks []Check
}

// OK reports whether no checks failed.
func (r Report) OK() bool {
	return r.FailedCount() == 0
}

// FailedCount returns the number of checks with StatusFail.
func (r Report) FailedCount() int {
	n := 0
	for _, c := range r.Checks {
		if c.Status == StatusFail {
			n++
		}
	}
	return n
}

// Write formats the report to w.
func (r Report) Write(w io.Writer) error {
	for _, c := range r.Checks {
		tag := fmt.Sprintf("[%s]", c.Status)
		if _, err := fmt.Fprintf(w, "%-6s %-8s %s\n", tag, c.Name, c.Detail); err != nil {
			return err
		}
		if strings.TrimSpace(c.Hint) != "" {
			if _, err := fmt.Fprintf(w, "                hint: %s\n", c.Hint); err != nil {
				return err
			}
		}
	}
	return nil
}

// Options configures doctor checks.
type Options struct {
	Addr     string
	RepoRoot string
	Timeout  time.Duration
}

// GaksiInfo holds details returned by a healthy Gaksi gRPC server.
type GaksiInfo struct {
	Addr      string
	Status    string
	Version   string
	Character string
	Headless  bool
	HasToken  bool
}

// Runner executes doctor checks using injectable probes for testing.
type Runner struct {
	CheckGaksi        func(ctx context.Context, addr string) (GaksiInfo, error)
	CheckOpenAI       func(ctx context.Context, client *direct.Client) error
	CheckTTS          func(ctx context.Context, rawURL string) error
	LookPath          func(file string) (string, error)
	Stat              func(name string) (os.FileInfo, error)
	ProbeMacRecording func(ctx context.Context) (MacProbeResult, error)
	ProcessArgs       func(ctx context.Context, pids []int) (map[int][]string, error)
	GOOS              string
	Getenv            func(string) string
}

// Run executes all diagnostic checks with default probes.
func Run(ctx context.Context, opts Options) Report {
	r := Runner{
		CheckGaksi:        defaultCheckGaksi,
		CheckOpenAI:       defaultCheckOpenAI,
		CheckTTS:          defaultCheckTTS,
		LookPath:          exec.LookPath,
		Stat:              os.Stat,
		ProbeMacRecording: defaultProbeMacRecording,
		ProcessArgs:       defaultProcessArgs,
		GOOS:              runtime.GOOS,
		Getenv:            os.Getenv,
	}
	return r.Run(ctx, opts)
}

// Run executes all diagnostic checks using r's configured probes.
func (r Runner) Run(ctx context.Context, opts Options) Report {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	gaksiCheck, headless := r.runGaksi(ctx, opts.Addr, timeout)
	openaiCheck := r.runOpenAI(ctx, timeout)
	ttsCheck := r.runTTS(ctx, timeout)
	recordCheck := r.runRecord(ctx, opts.RepoRoot, headless, timeout)

	return Report{
		Checks: []Check{
			gaksiCheck,
			openaiCheck,
			ttsCheck,
			recordCheck,
		},
	}
}

func (r Runner) getenv(key string) string {
	if r.Getenv != nil {
		return r.Getenv(key)
	}
	return os.Getenv(key)
}

func (r Runner) lookPath(file string) (string, error) {
	if r.LookPath != nil {
		return r.LookPath(file)
	}
	return exec.LookPath(file)
}

func (r Runner) stat(name string) (os.FileInfo, error) {
	if r.Stat != nil {
		return r.Stat(name)
	}
	return os.Stat(name)
}

func (r Runner) goos() string {
	if r.GOOS != "" {
		return r.GOOS
	}
	return runtime.GOOS
}

func (r Runner) runGaksi(ctx context.Context, addr string, timeout time.Duration) (Check, *bool) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = strings.TrimSpace(r.getenv("GOKDU_GAKSI_ADDR"))
	}
	if addr == "" {
		addr = avatar.DefaultAddr
	}
	checkFn := r.CheckGaksi
	if checkFn == nil {
		checkFn = defaultCheckGaksi
	}
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	info, err := checkFn(checkCtx, addr)
	if info.Addr == "" {
		info.Addr = addr
	}
	var headless *bool
	if info.Status != "" || err == nil {
		h := info.Headless
		headless = &h
	}
	if err != nil {
		hint := fmt.Sprintf("start Gaksi with gRPC listening on %s (or set --addr / GOKDU_GAKSI_ADDR)", addr)
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "unauthenticated") || strings.Contains(lower, "permission") || strings.Contains(lower, "token") {
			hint = "check GAKSI_API_TOKEN or start Gaksi without token auth"
		}
		return Check{
			Name:   "gaksi",
			Status: StatusFail,
			Detail: fmt.Sprintf("addr=%s error=%v", info.Addr, err),
			Hint:   hint,
		}, headless
	}
	detail := fmt.Sprintf("addr=%s status=%s version=%s character=%s headless=%v", info.Addr, info.Status, info.Version, info.Character, info.Headless)
	if info.HasToken || strings.TrimSpace(r.getenv("GAKSI_API_TOKEN")) != "" {
		detail += " token=set"
	}
	return Check{
		Name:   "gaksi",
		Status: StatusOK,
		Detail: detail,
	}, headless
}

func (r Runner) runOpenAI(ctx context.Context, timeout time.Duration) Check {
	cfg := direct.EnvFromLookup(r.getenv)
	epLabel := cfg.Endpoint
	if cfg.EndpointDefault {
		epLabel += " (default)"
	}
	modelLabel := cfg.Model
	if cfg.ModelDefault {
		modelLabel += " (default)"
	}

	client, err := direct.NewFromLookup(r.getenv)
	if err != nil {
		hint := "set OPENAI_APIKEY in .env or your environment"
		if !cfg.HasAPIKey {
			if typos := r.openAPITypoVars(); len(typos) > 0 {
				hint = fmt.Sprintf("found %s; rename to OPENAI_APIKEY / OPENAI_ENDPOINT / OPENAI_MODEL", strings.Join(typos, ", "))
			}
		} else {
			hint = "fix OPENAI_ENDPOINT (absolute http(s) URL) or OPENAI_MODEL in .env"
		}
		return Check{
			Name:   "openai",
			Status: StatusFail,
			Detail: fmt.Sprintf("endpoint=%s model=%s error=%v", epLabel, modelLabel, err),
			Hint:   hint,
		}
	}

	client.HTTP = &http.Client{Timeout: timeout}
	checkFn := r.CheckOpenAI
	if checkFn == nil {
		checkFn = defaultCheckOpenAI
	}
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := checkFn(checkCtx, client); err != nil {
		return Check{
			Name:   "openai",
			Status: StatusFail,
			Detail: fmt.Sprintf("endpoint=%s model=%s error=%v", epLabel, modelLabel, err),
			Hint:   "verify OPENAI_APIKEY, OPENAI_ENDPOINT, and OPENAI_MODEL",
		}
	}
	return Check{
		Name:   "openai",
		Status: StatusOK,
		Detail: fmt.Sprintf("endpoint=%s model=%s key=set", epLabel, modelLabel),
	}
}

func (r Runner) openAPITypoVars() []string {
	var found []string
	for _, key := range []string{"OPENAPI_APIKEY", "OPENAPI_ENDPOINT", "OPENAPI_MODEL"} {
		if strings.TrimSpace(r.getenv(key)) != "" {
			found = append(found, key)
		}
	}
	return found
}

func (r Runner) runTTS(ctx context.Context, timeout time.Duration) Check {
	cfg := direct.EnvFromLookup(r.getenv)
	hasKey := cfg.HasAPIKey
	speechURL, urlErr := tts.SpeechURL(r.getenv("OPENAI_ENDPOINT"))
	if urlErr != nil {
		speechURL = ""
	}
	checkFn := r.CheckTTS
	if checkFn == nil {
		checkFn = defaultCheckTTS
	}
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	model := cfg.Model
	if strings.TrimSpace(r.getenv("OPENAI_TTS_MODEL")) != "" {
		model = strings.TrimSpace(r.getenv("OPENAI_TTS_MODEL"))
	}

	var reachErr error
	if speechURL != "" {
		reachErr = checkFn(checkCtx, speechURL)
	}
	keyState := "missing"
	if hasKey {
		keyState = "set"
	}
	if !hasKey || reachErr != nil || urlErr != nil {
		detail := fmt.Sprintf("endpoint=%s model=%s key=%s reachable=%v", speechURL, model, keyState, reachErr == nil)
		if urlErr != nil {
			detail += fmt.Sprintf(" error=%v", urlErr)
		}
		if reachErr != nil {
			detail += fmt.Sprintf(" error=%v", reachErr)
		}
		var hints []string
		if !hasKey {
			hints = append(hints, "set OPENAI_APIKEY in .env for `gokdu speak` and `gokdu sheet`")
		}
		if urlErr != nil {
			hints = append(hints, "fix OPENAI_ENDPOINT (absolute http(s) URL) in .env")
		}
		if reachErr != nil {
			hints = append(hints, fmt.Sprintf("check network/TLS connectivity to %s", speechURL))
		}
		return Check{
			Name:   "tts",
			Status: StatusFail,
			Detail: detail,
			Hint:   strings.Join(hints, "; "),
		}
	}
	return Check{
		Name:   "tts",
		Status: StatusOK,
		Detail: fmt.Sprintf("endpoint=%s model=%s key=set reachable=true", speechURL, model),
	}
}

func (r Runner) runRecord(ctx context.Context, repoRoot string, gaksiHeadless *bool, timeout time.Duration) Check {
	if goOS := r.goos(); goOS != "darwin" {
		return Check{
			Name:   "record",
			Status: StatusFail,
			Detail: fmt.Sprintf("os=%s (macOS required)", goOS),
			Hint:   "recording requires macOS screencapture and CoreGraphics",
		}
	}

	var missingTools []string
	hasSwift := false
	for _, tool := range requiredRecordTools {
		if _, err := r.lookPath(tool); err != nil {
			missingTools = append(missingTools, tool)
		} else if tool == "swift" {
			hasSwift = true
		}
	}

	scriptMissing := false
	if strings.TrimSpace(repoRoot) != "" {
		info, err := r.stat(filepath.Join(repoRoot, recorderRelPath))
		if err != nil || info.IsDir() {
			scriptMissing = true
		}
	}

	var probe MacProbeResult
	var probeErr error
	var win *macWindow
	if hasSwift {
		probeFn := r.ProbeMacRecording
		if probeFn == nil {
			probeFn = defaultProbeMacRecording
		}
		checkCtx, cancel := context.WithTimeout(ctx, timeout)
		probe, probeErr = probeFn(checkCtx)
		cancel()

		if probeErr == nil {
			var pids []int
			for _, w := range probe.Windows {
				if w.PID > 0 && !slices.Contains(pids, w.PID) {
					pids = append(pids, w.PID)
				}
			}
			var argsByPID map[int][]string
			if len(pids) > 0 {
				argsFn := r.ProcessArgs
				if argsFn == nil {
					argsFn = defaultProcessArgs
				}
				argsCtx, argsCancel := context.WithTimeout(ctx, timeout)
				argsByPID, _ = argsFn(argsCtx, pids)
				argsCancel()
			}
			w, ok := selectGaksiWindow(probe.Windows, argsByPID)
			if ok {
				win = w
			}
		}
	}

	toolsSummary := "ok"
	if len(missingTools) > 0 {
		toolsSummary = "missing(" + strings.Join(missingTools, ",") + ")"
	}
	screenSummary := "unknown"
	switch {
	case !hasSwift:
		screenSummary = "unknown (swift missing)"
	case probeErr != nil:
		screenSummary = fmt.Sprintf("error (%v)", probeErr)
	case probe.ScreenCaptureAccess:
		screenSummary = "granted"
	default:
		screenSummary = "denied"
	}

	windowSummary := "unknown"
	switch {
	case !hasSwift:
		windowSummary = "unknown (swift missing)"
	case probeErr != nil:
		windowSummary = "unknown"
	case win != nil:
		windowSummary = fmt.Sprintf("id=%d size=%.0fx%.0f title=%q", win.ID, win.Width, win.Height, win.Name)
	case gaksiHeadless != nil && *gaksiHeadless:
		windowSummary = "missing (gaksi headless=true)"
	default:
		windowSummary = "missing"
	}

	detail := fmt.Sprintf("tools=%s screen_capture=%s window=%s", toolsSummary, screenSummary, windowSummary)
	if scriptMissing {
		detail += " script=missing"
	}

	ready := len(missingTools) == 0 && !scriptMissing && probeErr == nil && probe.ScreenCaptureAccess && win != nil
	if ready {
		return Check{
			Name:   "record",
			Status: StatusOK,
			Detail: detail,
		}
	}

	var hints []string
	if len(missingTools) > 0 {
		hints = append(hints, "install missing tools: "+strings.Join(missingTools, ", "))
	}
	if scriptMissing {
		hints = append(hints, "run from the repository root containing "+recorderRelPath)
	}
	if hasSwift && probeErr != nil {
		hints = append(hints, "verify Swift CoreGraphics window probing works")
	}
	if hasSwift && probeErr == nil && !probe.ScreenCaptureAccess {
		hints = append(hints, "grant Screen Recording permission in System Settings -> Privacy & Security -> Screen Recording")
	}
	if hasSwift && probeErr == nil && win == nil {
		if gaksiHeadless != nil && *gaksiHeadless {
			hints = append(hints, "Gaksi is running headless; restart it with a visible window")
		} else {
			hints = append(hints, "open a visible on-screen Gaksi window (not minimized or hidden)")
		}
	}

	return Check{
		Name:   "record",
		Status: StatusFail,
		Detail: detail,
		Hint:   strings.Join(hints, "; "),
	}
}

func defaultCheckGaksi(ctx context.Context, addr string) (GaksiInfo, error) {
	hasToken := strings.TrimSpace(os.Getenv("GAKSI_API_TOKEN")) != ""
	client, err := avatar.Dial(ctx, addr)
	if err != nil {
		return GaksiInfo{Addr: addr, HasToken: hasToken}, err
	}
	defer client.Close()

	h, err := client.Info(ctx)
	if err != nil {
		return GaksiInfo{Addr: addr, HasToken: hasToken}, err
	}
	info := GaksiInfo{
		Addr:      addr,
		Status:    h.Status,
		Version:   h.Version,
		Character: h.Character,
		Headless:  h.Headless,
		HasToken:  hasToken,
	}
	if h.Status != "ok" {
		return info, fmt.Errorf("gaksi health status %q", h.Status)
	}
	if _, err := client.State(ctx); err != nil {
		return info, fmt.Errorf("state check: %w", err)
	}
	return info, nil
}

func defaultCheckOpenAI(ctx context.Context, client *direct.Client) error {
	return client.Check(ctx)
}

func defaultCheckTTS(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("empty TTS host")
	}
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "http":
			port = "80"
		default:
			return fmt.Errorf("unsupported TTS scheme %q", u.Scheme)
		}
	}
	addr := net.JoinHostPort(host, port)
	dialer := &net.Dialer{}
	var conn net.Conn
	if strings.EqualFold(u.Scheme, "https") {
		conn, err = (&tls.Dialer{NetDialer: dialer}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	return conn.Close()
}
