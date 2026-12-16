#!/usr/bin/env python3
"""Record the Ravatar window while guppet speak or play runs."""

from __future__ import annotations

import json
import os
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path


LEAD_S = 0.45
TAIL_S = 0.90
FPS = 20
FACE_W = 160
FACE_H = 200


def die(message: str, code: int = 1) -> None:
    print(f"record-ravatar: {message}", file=sys.stderr)
    raise SystemExit(code)


def repo_root() -> Path:
    return Path(__file__).resolve().parents[3]


def run(cmd: list[str], **kwargs) -> subprocess.CompletedProcess[str]:
    return subprocess.run(cmd, text=True, **kwargs)


def need(cmd: str) -> None:
    if shutil.which(cmd) is None:
        die(f"{cmd} is required")


def flag_value(args: list[str], names: tuple[str, ...]) -> str | None:
    for i, arg in enumerate(args):
        for name in names:
            if arg == name and i + 1 < len(args):
                return args[i + 1]
            prefix = name + "="
            if arg.startswith(prefix):
                return arg[len(prefix) :]
    return None


def has_flag(args: list[str], names: tuple[str, ...]) -> bool:
    return any(arg == name or arg.startswith(name + "=") for arg in args for name in names)


def strip_out(args: list[str]) -> tuple[list[str], str | None]:
    kept: list[str] = []
    out: str | None = None
    i = 0
    while i < len(args):
        arg = args[i]
        if arg == "--out":
            if i + 1 >= len(args):
                die("--out requires a path")
            out = args[i + 1]
            i += 2
            continue
        if arg.startswith("--out="):
            out = arg.split("=", 1)[1]
            i += 1
            continue
        kept.append(arg)
        i += 1
    return kept, out


def drop_flag(args: list[str], name: str) -> list[str]:
    return [arg for arg in args if arg != name]


def ensure_binary(root: Path) -> Path:
    binary = root / "bin" / "guppet"
    if binary.is_file() and os.access(binary, os.X_OK):
        return binary
    built = run(
        ["go", "build", "-o", str(binary), "./cmd/guppet"],
        cwd=root,
        capture_output=True,
    )
    if built.returncode != 0:
        die(built.stderr.strip() or "go build failed")
    return binary


def process_args(pids: set[int]) -> dict[int, list[str]]:
    if not pids:
        return {}
    pid_list = ",".join(str(pid) for pid in sorted(pids))
    out = run(["ps", "-ww", "-o", "pid=,args=", "-p", pid_list], capture_output=True)
    if out.returncode != 0:
        return {}
    result: dict[int, list[str]] = {}
    for line in out.stdout.splitlines():
        parts = line.strip().split(None, 1)
        if not parts:
            continue
        try:
            pid = int(parts[0])
        except ValueError:
            continue
        result[pid] = parts[1].split() if len(parts) > 1 else []
    return result


def find_window() -> str:
    script = r"""
import Cocoa
import Foundation
let opts: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
guard let info = CGWindowListCopyWindowInfo(opts, kCGNullWindowID) as? [[String: Any]] else {
  exit(1)
}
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
if let data = try? JSONSerialization.data(withJSONObject: matches, options: []),
   let text = String(data: data, encoding: .utf8) {
  print(text)
  exit(0)
}
exit(2)
"""
    found = run(["swift", "-e", script], capture_output=True)
    if found.returncode != 0 or not found.stdout.strip():
        die("Ravatar window not found")
    try:
        candidates = json.loads(found.stdout)
    except json.JSONDecodeError:
        die("Ravatar window not found")

    pids = {int(w.get("pid", 0)) for w in candidates if int(w.get("pid", 0)) > 0}
    args_by_pid = process_args(pids)

    usable = []
    for w in candidates:
        wid = int(w.get("id", 0))
        pid = int(w.get("pid", 0))
        width = float(w.get("width", 0))
        height = float(w.get("height", 0))
        if wid <= 0 or width < 100 or height < 100:
            continue
        if "--ui-panel" in args_by_pid.get(pid, []):
            continue
        usable.append(w)

    if not usable:
        die("Ravatar window not found")

    chosen = max(
        usable,
        key=lambda w: (
            1 if w.get("name") == "Ravatar" else 0,
            float(w.get("width", 0)) * float(w.get("height", 0)),
        ),
    )
    return str(int(chosen["id"]))


def parse_sheet(path: Path) -> tuple[str, list[dict]]:
    text = path.read_text(encoding="utf-8")
    if path.suffix.lower() == ".json":
        data = json.loads(text)
        audio = data.get("audio", {}).get("path", "")
        cues = []
        for cue in data.get("cues", []):
            cues.append(
                {
                    "at_ms": int(cue.get("at_ms", 0)),
                    "do": str(cue.get("do", "")),
                    "name": str(cue.get("name", "")),
                }
            )
        return audio, cues

    audio = ""
    cues: list[dict] = []
    current: dict | None = None
    in_audio = False
    in_cues = False
    for raw in text.splitlines():
        line = raw.rstrip()
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        if stripped == "audio:":
            in_audio = True
            in_cues = False
            continue
        if stripped == "cues:":
            in_cues = True
            in_audio = False
            if current:
                cues.append(current)
                current = None
            continue
        if line[:1] not in (" ", "\t") and stripped.endswith(":"):
            in_audio = False
            in_cues = False
            if current:
                cues.append(current)
                current = None
            continue
        if in_audio and stripped.startswith("path:"):
            audio = stripped.split(":", 1)[1].strip().strip("'\"")
        if in_cues and stripped.startswith("- "):
            if current:
                cues.append(current)
            current = {"at_ms": 0, "do": "", "name": ""}
            stripped = stripped[2:].strip()
            if not stripped:
                continue
        if in_cues and current is not None and ":" in stripped:
            key, value = stripped.split(":", 1)
            key = key.strip()
            value = value.strip().strip("'\"")
            if key == "at_ms":
                current["at_ms"] = int(value)
            elif key in ("do", "name"):
                current[key] = value
    if current:
        cues.append(current)
    return audio, cues


def resolve_audio(sheet: Path, audio: str) -> Path:
    if not audio:
        die(f"cue sheet {sheet} has no audio path")
    path = Path(audio)
    if not path.is_absolute():
        path = sheet.parent / path
    if not path.is_file():
        die(f"audio file not found: {path}")
    return path


def probe_duration(path: Path) -> float:
    probed = run(
        [
            "ffprobe",
            "-v",
            "error",
            "-show_entries",
            "format=duration",
            "-of",
            "default=noprint_wrappers=1:nokey=1",
            str(path),
        ],
        capture_output=True,
    )
    if probed.returncode != 0:
        die(probed.stderr.strip() or f"could not read duration of {path}")
    return float(probed.stdout.strip())


def first_sound_s(path: Path) -> float:
    detected = run(
        [
            "ffmpeg",
            "-hide_banner",
            "-i",
            str(path),
            "-af",
            "silencedetect=noise=-40dB:d=0.08",
            "-f",
            "null",
            "-",
        ],
        capture_output=True,
    )
    text = detected.stderr
    if "silence_start: 0" in text or "silence_start: 0.0" in text:
        for line in text.splitlines():
            if "silence_end:" in line:
                part = line.split("silence_end:", 1)[1].strip().split()[0]
                return max(0.0, float(part))
    return 0.0


def visible_anchor_ms(cues: list[dict]) -> tuple[int, str] | None:
    for cue in sorted(cues, key=lambda item: item["at_ms"]):
        action = cue.get("do", "")
        name = cue.get("name", "")
        if action == "motion":
            return int(cue["at_ms"]), "motion"
        if action == "expression" and name and name != "normal":
            return int(cue["at_ms"]), name
        if action == "pointer":
            return int(cue["at_ms"]), "pointer"
    return None


def face_diffs(video: Path) -> list[float]:
    cmd = [
        "ffmpeg",
        "-hide_banner",
        "-loglevel",
        "error",
        "-i",
        str(video),
        "-vf",
        f"fps={FPS},scale={FACE_W}:{FACE_H},format=gray",
        "-f",
        "rawvideo",
        "-",
    ]
    raw = subprocess.check_output(cmd)
    frame_size = FACE_W * FACE_H
    count = len(raw) // frame_size
    if count < 4:
        die("recording has too few frames")

    x0, x1 = int(FACE_W * 0.28), int(FACE_W * 0.72)
    y0, y1 = int(FACE_H * 0.16), int(FACE_H * 0.50)

    def crop(index: int) -> bytes:
        frame = raw[index * frame_size : (index + 1) * frame_size]
        parts = []
        for y in range(y0, y1):
            row = y * FACE_W
            parts.append(frame[row + x0 : row + x1])
        return b"".join(parts)

    diffs = [0.0]
    prev = crop(0)
    for index in range(1, count):
        current = crop(index)
        total = sum(abs(a - b) for a, b in zip(current, prev))
        diffs.append(total / len(current))
        prev = current
    return diffs


def performance_onset(diffs: list[float]) -> float:
    active = [value > 1.5 for value in diffs]
    clusters: list[tuple[int, int]] = []
    start: int | None = None
    gap = 0
    for index, flag in enumerate(active):
        if flag:
            if start is None:
                start = index
            gap = 0
            continue
        if start is None:
            continue
        gap += 1
        if gap > 3:
            clusters.append((start, index - gap))
            start = None
            gap = 0
    if start is not None:
        clusters.append((start, len(active) - 1))

    merged: list[tuple[int, int]] = []
    for cluster in clusters:
        if merged and cluster[0] - merged[-1][1] <= int(0.45 * FPS):
            merged[-1] = (merged[-1][0], cluster[1])
        else:
            merged.append(cluster)

    for begin, end in merged:
        span = (end - begin + 1) / FPS
        if span >= 0.30:
            return begin / FPS
    die("could not find the avatar performance in the recording")
    return 0.0


def align_audio(video: Path, audio: Path, cues: list[dict]) -> float:
    onset = performance_onset(face_diffs(video))
    anchor = visible_anchor_ms(cues)
    if anchor is not None and anchor[0] <= 500:
        return max(0.0, onset - anchor[0] / 1000.0)
    return max(0.0, onset - first_sound_s(audio))


def mux(video: Path, audio: Path, dest: Path, audio_start: float) -> None:
    audio_duration = probe_duration(audio)
    video_duration = probe_duration(video)
    trim_start = max(0.0, audio_start - LEAD_S)
    delay_ms = max(0, round((audio_start - trim_start) * 1000))
    clip = min(video_duration - trim_start, (audio_start - trim_start) + audio_duration + TAIL_S)
    if clip <= 0.2:
        die("aligned clip is too short")
    dest.parent.mkdir(parents=True, exist_ok=True)
    encoded = run(
        [
            "ffmpeg",
            "-y",
            "-i",
            str(video),
            "-i",
            str(audio),
            "-filter_complex",
            (
                f"[0:v]trim=start={trim_start:.3f}:duration={clip:.3f},setpts=PTS-STARTPTS[v];"
                f"[1:a]aresample=48000,adelay={delay_ms}:all=1,apad[a]"
            ),
            "-map",
            "[v]",
            "-map",
            "[a]",
            "-c:v",
            "libx264",
            "-pix_fmt",
            "yuv420p",
            "-crf",
            "18",
            "-c:a",
            "aac",
            "-b:a",
            "160k",
            "-shortest",
            "-movflags",
            "+faststart",
            str(dest),
        ],
        capture_output=True,
    )
    if encoded.returncode != 0:
        die(encoded.stderr.strip() or "ffmpeg mux failed")


def stop_recorder(proc: subprocess.Popen[bytes]) -> None:
    if proc.poll() is not None:
        return
    proc.send_signal(signal.SIGINT)
    try:
        proc.wait(timeout=8)
    except subprocess.TimeoutExpired:
        proc.terminate()
        try:
            proc.wait(timeout=3)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=3)


def record_and_play(window_id: str, raw: Path, play_cmd: list[str], cwd: Path) -> None:
    recorder = subprocess.Popen(
        ["screencapture", "-v", "-x", "-o", "-l", window_id, str(raw)],
        stdout=subprocess.DEVNULL,
        stderr=subprocess.PIPE,
    )
    try:
        time.sleep(1.2)
        if recorder.poll() is not None:
            err = recorder.stderr.read().decode("utf-8", "replace") if recorder.stderr else ""
            die(err.strip() or "screencapture exited before playback")
        played = run(play_cmd, cwd=cwd, capture_output=True)
        if played.stdout:
            print(played.stdout, end="")
        if played.stderr:
            print(played.stderr, end="", file=sys.stderr)
        time.sleep(TAIL_S)
        if played.returncode != 0:
            die(f"playback failed with status {played.returncode}")
    finally:
        stop_recorder(recorder)
    if not raw.is_file() or raw.stat().st_size == 0:
        die("recording file was not written")


def main(argv: list[str]) -> None:
    for tool in ("screencapture", "ffmpeg", "ffprobe", "swift", "python3"):
        need(tool)

    args = list(argv)
    if args and Path(args[0]).name in ("guppet", "guppet.exe"):
        args = args[1:]
    if not args or args[0] not in ("speak", "play"):
        die("usage: record-ravatar.py speak|play [flags] [--out FILE]")

    command = args[0]
    flags, out_arg = strip_out(args[1:])
    if has_flag(flags, ("--dry-run",)):
        die("play --dry-run does not move the avatar")

    root = repo_root()
    os.chdir(root)
    binary = ensure_binary(root)

    addr = flag_value(flags, ("--addr", "-addr"))
    health_cmd = [str(binary), "health"]
    if addr:
        health_cmd.extend(["--addr", addr])
    health = run(health_cmd, cwd=root, capture_output=True)
    if health.returncode != 0:
        die((health.stderr or health.stdout).strip() or "Ravatar health check failed")

    window_id = find_window()

    if command == "speak":
        if has_flag(flags, ("--text", "-text")) == has_flag(flags, ("--script", "-script")):
            die("speak requires exactly one of --script or --text")
        out_dir = Path(flag_value(flags, ("--out-dir", "-out-dir")) or "work/speak")
        if not out_dir.is_absolute():
            out_dir = root / out_dir
        speak_flags = drop_flag(flags, "--no-play")
        speak_flags = drop_flag(speak_flags, "-no-play")
        generated = run(
            [str(binary), "speak", *speak_flags, "--no-play", "--out-dir", str(out_dir)],
            cwd=root,
            capture_output=True,
        )
        if generated.stdout:
            print(generated.stdout, end="")
        if generated.stderr:
            print(generated.stderr, end="", file=sys.stderr)
        if generated.returncode != 0:
            die(f"speak failed with status {generated.returncode}")
        sheet = out_dir / "sheet.yaml"
        play_cmd = [str(binary), "play", "--cue", str(sheet)]
        if addr:
            play_cmd.extend(["--addr", addr])
        default_out = out_dir / "avatar.mp4"
    else:
        cue = flag_value(flags, ("--cue", "-cue"))
        if not cue:
            die("play requires --cue")
        sheet = Path(cue)
        if not sheet.is_absolute():
            sheet = root / sheet
        if not sheet.is_file():
            die(f"cue sheet not found: {sheet}")
        play_cmd = [str(binary), "play", *flags]
        default_out = sheet.parent / "avatar.mp4"

    if not sheet.is_file():
        die(f"cue sheet not found: {sheet}")
    audio_name, cues = parse_sheet(sheet)
    audio = resolve_audio(sheet, audio_name)
    dest = Path(out_arg) if out_arg else default_out
    if not dest.is_absolute():
        dest = root / dest

    with tempfile.TemporaryDirectory(prefix="record-ravatar-") as tmp:
        raw = Path(tmp) / "avatar-raw.mov"
        record_and_play(window_id, raw, play_cmd, root)
        audio_start = align_audio(raw, audio, cues)
        mux(raw, audio, dest, audio_start)

    duration = probe_duration(dest)
    print(f"wrote {dest}")
    print(f"duration_s={duration:.2f}")


if __name__ == "__main__":
    main(sys.argv[1:])
