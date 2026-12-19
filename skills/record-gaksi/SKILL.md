---
name: record-gaksi
description: Records the Gaksi window while gokdu speak or play runs, then saves an MP4 with the spoken audio. Use when the user asks to record the avatar, capture Gaksi during speech, 아바타를 녹화, 영상 녹화, or runs /record-gaksi.
argument-hint: speak --text "..."
---

# Record gaksi

Run from the gokdu repository root. Use the recorder instead of starting screen capture by hand.

```sh
python3 skills/record-gaksi/scripts/record-gaksi.py speak --text "안녕하세요"
python3 skills/record-gaksi/scripts/record-gaksi.py speak --script line.txt --out-dir work/speak
python3 skills/record-gaksi/scripts/record-gaksi.py play --cue work/speak/sheet.yaml
```

Pass through the same `speak` or `play` flags the user gave, including `-text` and `--text`. Drop a leading `./bin/gokdu` or `gokdu` if the user included the command name.

`--out FILE` chooses the MP4 path. Without it, `speak` writes `<out-dir>/avatar.mp4` and `play` writes `avatar.mp4` next to the cue sheet.

The recorder needs a visible Gaksi window, `screencapture`, `ffmpeg`, `ffprobe`, and `swift`. It synthesizes first when the command is `speak`, records only the Gaksi window, plays the cue sheet, then places the cue audio on the clip.

When it finishes, report the MP4 path and its duration. If Gaksi is not running or the window is missing, report that error and stop.
