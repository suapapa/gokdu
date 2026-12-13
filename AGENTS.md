# AGENTS.md

Guidance for coding agents working in **guppet** — a Go CLI that times Ravatar expressions, gestures, and lip sync to a script or audio file.

> Read [`DESIGN.md`](DESIGN.md) for the timeline, cue sheet, and playback design.

## Core Invariants

1. **Avatar transport is gRPC only.** Talk to Ravatar through `github.com/suapapa/ravartar/packages/go`. Do not add a REST client.
2. **Default address is `127.0.0.1:9999`.** `ravartar.DefaultAddr` is `127.0.0.1:7781` and must not be used as the guppet default. Always pass an explicit address to `ravartar.Dial`. Override with `--addr` or `GUPPET_RAVARTAR_ADDR`. Playback and cue generation must not call `SwitchCharacter` or change window size or zoom.
3. **Playback clock follows rendered samples.** Cue events and envelope lip sync are scheduled from the audio position, not from wall-clock sleeps alone.
4. **Cue sheets are the execution source.** Scripts and tags produce a JSON/YAML sheet. Playback reads the saved sheet.
5. **Secrets stay out of source.** Load `.env` from the working directory. `TTS_API_KEY` authenticates speech synthesis. `OPENAI_APIKEY` authenticates direction tagging. `RAVARTAR_API_TOKEN` is sent only when set. Never commit `.env` or print key values.
6. **TTS matches `tts.sh`.** Speech requests go to `https://llm.homin.dev/v1/audio/speech` with model `tts`, voice default `clone:Jia-1`, MP3 output, language `Auto`, and the trailing input suffix used by that script.
7. **Sibling repository `../ravartar` is a control target.** Do not modify it from this project.

## Workspace Layout

```text
guppet/
├── AGENTS.md
├── README.md
├── DESIGN.md
├── cmd/guppet/          # CLI: health, play, plan, speak
├── internal/cue/        # Cue sheet load, save, validate
├── internal/script/     # Direction tag parser
├── internal/debuglog/   # DEBUG progress logs
├── internal/direct/     # LLM tags for plain scripts
├── internal/plan/       # Rule-based CuePlanner
├── internal/align/      # Silence regions and sentence timing
├── internal/tts/        # Speech API client
├── internal/audio/      # WAV/MP3 decode, speaker playback, RMS
├── internal/avatar/     # gRPC wrapper
├── internal/sync/       # Cue scheduler
├── internal/envfile/    # .env loader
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
go run ./cmd/guppet health
go run ./cmd/guppet play --cue FILE
go run ./cmd/guppet plan --script FILE --audio FILE -o FILE
go run ./cmd/guppet speak --script FILE --out-dir DIR
go run ./cmd/guppet direct --text TEXT
```

`speak` needs `TTS_API_KEY` in the environment or in `.env`. Plain scripts are tagged by the LLM when `OPENAI_ENDPOINT`, `OPENAI_APIKEY`, and `OPENAI_MODEL` are set. `play` needs a running Ravatar gRPC server on the configured address.

## Document Index

| Document | Read when working on… |
| --- | --- |
| [`DESIGN.md`](DESIGN.md) | Architecture, cue sheet schema, sync behavior, and phase plan |
| [`README.md`](README.md) | Setup, commands, and script tags |
