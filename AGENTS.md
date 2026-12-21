# AGENTS.md

Guidance for coding agents working in **gokdu** — a Go CLI that times Gaksi expressions, gestures, and lip sync to a script or audio file.

> Read [`DESIGN.md`](DESIGN.md) for the timeline, cue sheet, and playback design.

## Core Invariants

1. **Avatar transport is gRPC only.** Talk to Gaksi through `github.com/suapapa/gaksi/packages/go`. Do not add a REST client.
2. **Default address is `127.0.0.1:7781`.** Always pass an explicit address to `gaksi.Dial`. Override with `--addr` or `GOKDU_GAKSI_ADDR`. Playback and cue generation must not call `SwitchCharacter` or change window size or zoom.
3. **Playback clock follows rendered samples.** Cue events and envelope lip sync are scheduled from the audio position, not from wall-clock sleeps alone.
4. **Cue sheets are the execution source.** Scripts and tags produce a JSON/YAML sheet. Playback reads the saved sheet.
5. **Secrets stay out of source.** Load `.env` from the working directory. `OPENAI_APIKEY` authenticates both direction tagging and speech synthesis. `GAKSI_API_TOKEN` is sent only when set. Never commit `.env` or print key values.
6. **TTS shares the OpenAI configuration.** Speech requests go to `OPENAI_ENDPOINT` (default `https://api.openai.com/v1`) with `/audio/speech` appended, using `OPENAI_TTS_MODEL` (default `tts`), voice default `clone:Jia-1`, MP3 output, language `Auto`, and the trailing input suffix used by `tts.sh`.
7. **Sibling repository `../gaksi` is a control target.** Do not modify it from this project.

## Workspace Layout

```text
gokdu/
├── AGENTS.md
├── README.md
├── DESIGN.md
├── cmd/gokdu/          # CLI: health, doctor, play, plan, sheet, speak, direct
├── internal/cue/        # Cue sheet load, save, validate
├── internal/script/     # Direction tag parser
├── internal/debuglog/   # DEBUG progress logs
├── internal/direct/     # LLM tags for plain scripts
├── internal/doctor/     # Environment and readiness checks
├── internal/plan/       # Rule-based CuePlanner
├── internal/align/      # Silence regions and sentence timing
├── internal/tts/        # Speech API client
├── internal/audio/      # WAV/MP3 decode, speaker playback, RMS
├── internal/avatar/     # gRPC wrapper
├── internal/sync/       # Cue scheduler
├── internal/envfile/    # .env loader
├── pkg/gaksi/         # Public Gaksi control library
└── examples/cues/       # Sample cue sheets
```

## Coding Standards

- Keep `gofmt` clean and `go test ./...` passing.
- Return errors from fallible functions. Do not ignore playback, decode, or RPC failures.
- Validate cue sheets before playback: known expression and motion names, `duration_ms > 0` when set, pointer coordinates in `-1..1`.
- `smile` closes the eyes. During speech, send it as a timed reaction rather than a held base expression.
- Do not use the procedural `talk` motion while envelope lip sync is active.
- Live lip sync opens `RPC().StreamTalk` and sends frames on the playback clock. Do not use the batch `StreamTalk` helper, which sends every frame immediately and closes the stream.
- Relative audio paths in a cue sheet resolve from the sheet's directory.

## Commands

```sh
go test ./...
go run ./cmd/gokdu health
go run ./cmd/gokdu doctor
make doctor
go run ./cmd/gokdu play --cue FILE
go run ./cmd/gokdu plan --script FILE --audio FILE -o FILE
go run ./cmd/gokdu speak --script FILE --out-dir DIR
go run ./cmd/gokdu direct --text TEXT
```

`speak` and `sheet` need `OPENAI_APIKEY`, `OPENAI_ENDPOINT`, and `OPENAI_TTS_MODEL` in the environment or in `.env`; `OPENAI_ENDPOINT` defaults to `https://api.openai.com/v1` and `OPENAI_TTS_MODEL` defaults to `tts`. Plain scripts and `.srt` cue sheets require `OPENAI_APIKEY`; `OPENAI_MODEL` defaults to `gpt-6.1-terra`. Missing `OPENAI_APIKEY` or invalid `OPENAI_*` settings abort cue generation. `play` and `doctor` check a running Gaksi gRPC server on the configured address.

## Document Index

| Document | Read when working on… |
| --- | --- |
| [`DESIGN.md`](DESIGN.md) | Architecture, cue sheet schema, sync behavior, and phase plan |
| [`README.md`](README.md) | Setup, commands, and script tags |
