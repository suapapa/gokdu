package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

const swiftProbeScript = `import CoreGraphics
import Foundation
let access = CGPreflightScreenCaptureAccess()
let opts: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
let info = CGWindowListCopyWindowInfo(opts, kCGNullWindowID) as? [[String: Any]] ?? []
var matches: [[String: Any]] = []
for w in info {
  let owner = w[kCGWindowOwnerName as String] as? String ?? ""
  if owner.lowercased() != "ravatar" {
    continue
  }
  let name = w[kCGWindowName as String] as? String ?? ""
  let id = w[kCGWindowNumber as String] as? Int ?? 0
  let pid = w[kCGWindowOwnerPID as String] as? Int ?? 0
  let layer = w[kCGWindowLayer as String] as? Int ?? 0
  let bounds = w[kCGWindowBounds as String] as? [String: Any] ?? [:]
  let width = (bounds["Width"] as? NSNumber)?.doubleValue ?? 0.0
  let height = (bounds["Height"] as? NSNumber)?.doubleValue ?? 0.0
  matches.append([
    "id": id,
    "pid": pid,
    "owner": owner,
    "name": name,
    "layer": layer,
    "width": width,
    "height": height,
  ])
}
let out: [String: Any] = [
  "screen_capture_access": access,
  "windows": matches,
]
if let data = try? JSONSerialization.data(withJSONObject: out, options: []),
   let text = String(data: data, encoding: .utf8) {
  print(text)
  exit(0)
}
exit(2)
`

type macWindow struct {
	ID     int     `json:"id"`
	PID    int     `json:"pid"`
	Owner  string  `json:"owner"`
	Name   string  `json:"name"`
	Layer  int     `json:"layer"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// MacProbeResult captures macOS screen capture permission and visible Ravatar windows.
type MacProbeResult struct {
	ScreenCaptureAccess bool        `json:"screen_capture_access"`
	Windows             []macWindow `json:"windows"`
}

func defaultProbeMacRecording(ctx context.Context) (MacProbeResult, error) {
	out, err := runSwiftProbeCmd(ctx, false)
	if err != nil && shouldRetrySwiftCache(err) {
		out, err = runSwiftProbeCmd(ctx, true)
	}
	if err != nil {
		return MacProbeResult{}, err
	}
	var res MacProbeResult
	if err := json.Unmarshal(out, &res); err != nil {
		return MacProbeResult{}, fmt.Errorf("parse mac window probe: %w", err)
	}
	return res, nil
}

func runSwiftProbeCmd(ctx context.Context, useTmpCache bool) ([]byte, error) {
	args := make([]string, 0, 4)
	if useTmpCache {
		args = append(args, "-module-cache-path", "/tmp/guppet-swift-module-cache")
	}
	args = append(args, "-e", swiftProbeScript)
	cmd := exec.CommandContext(ctx, "swift", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, msg)
	}
	out := bytes.TrimSpace(stdout.Bytes())
	if len(out) == 0 {
		return nil, errors.New("swift probe produced empty output")
	}
	return out, nil
}

func shouldRetrySwiftCache(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "ModuleCache") || strings.Contains(msg, "Operation not permitted")
}

func defaultProcessArgs(ctx context.Context, pids []int) (map[int][]string, error) {
	if len(pids) == 0 {
		return map[int][]string{}, nil
	}
	sorted := slices.Clone(pids)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	parts := make([]string, 0, len(sorted))
	for _, pid := range sorted {
		if pid > 0 {
			parts = append(parts, strconv.Itoa(pid))
		}
	}
	if len(parts) == 0 {
		return map[int][]string{}, nil
	}
	out, err := exec.CommandContext(ctx, "ps", "-ww", "-o", "pid=,args=", "-p", strings.Join(parts, ",")).Output()
	if err != nil && len(out) == 0 {
		return map[int][]string{}, nil
	}
	return parsePSArgs(string(out)), nil
}

func parsePSArgs(output string) map[int][]string {
	result := make(map[int][]string)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 {
			continue
		}
		if len(fields) > 1 {
			result[pid] = fields[1:]
		} else {
			result[pid] = nil
		}
	}
	return result
}

func selectRavatarWindow(windows []macWindow, argsByPID map[int][]string) (*macWindow, bool) {
	var best *macWindow
	for i := range windows {
		w := windows[i]
		if w.ID <= 0 || w.Width < 100 || w.Height < 100 {
			continue
		}
		if slices.Contains(argsByPID[w.PID], "--ui-panel") {
			continue
		}
		if best == nil || betterWindow(w, *best) {
			candidate := w
			best = &candidate
		}
	}
	if best == nil {
		return nil, false
	}
	return best, true
}

func betterWindow(a, b macWindow) bool {
	aNamed := a.Name == "Ravatar"
	bNamed := b.Name == "Ravatar"
	if aNamed != bNamed {
		return aNamed
	}
	return a.Width*a.Height > b.Width*b.Height
}
