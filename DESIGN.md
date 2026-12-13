# guppet 설계

guppet은 대본이나 음성에 맞춰 Ravatar의 표정, 제스처, 립싱크를 시간축으로 연출하는 Go CLI이다. 모듈 경로는 `github.com/suapapa/guppet`이다.

이 문서는 구현 전에 고정한 설계이다. 아바타 제어는 REST를 쓰지 않고, `github.com/suapapa/ravartar/packages/go`의 gRPC 클라이언트만 사용한다.

## 1. 확인한 실행 상태

2026-12-13에 로컬에서 확인했다.

| 항목 | 결과 |
| --- | --- |
| 프로세스 | PID 48222, 작업 디렉터리 `/Users/suapapa/ws_suapapa/ravartar` |
| 실행 명령 | `./target/release/ravartar --no-api --grpc-bind 0.0.0.0:9999` |
| 수신 | `*:9999` |
| `127.0.0.1:9999` | `packages/go`의 `Dial` 후 `Health`가 성공했다 |
| Health | `status=ok`, `version=0.1.0`, `character=go-gopher`, `headless=false` |
| State | `mode=follow`, `expr=normal`, `talking=false`, `live_talk_open=0`, 약 60 FPS |
| REST `127.0.0.1:7780` | 연결되지 않는다. `--no-api`와 `--grpc-bind`를 함께 준 상태라 gRPC만 열려 있다 |
| 패키지 기본 주소 | `ravartar.DefaultAddr`는 `127.0.0.1:7781`이다. 이번 실행 주소와 다르다 |
| 설정 파일 | `~/Library/Application Support/io.ravartar.ravartar/config.json`의 `grpc_bind_addr`는 `127.0.0.1:7781`이다. 현재 프로세스는 CLI 플래그로 `0.0.0.0:9999`에 떠 있다 |
| 인증 | 이 셸의 `RAVARTAR_API_TOKEN`은 비어 있고, `Health`와 `GetState`는 토큰 없이 성공했다 |

`127.0.0.1:9999`로 접속하는 판단은 맞다. 서버는 모든 인터페이스의 9999번에 떠 있으므로 루프백 주소로도 닿는다. guppet의 기본 대상은 `127.0.0.1:9999`로 두고, 패키지 기본값 `127.0.0.1:7781`은 쓰지 않는다. 주소는 플래그와 환경 변수로 바꿀 수 있게 한다.

`packages/go`는 `https://github.com/suapapa/ravartar`에 있고, 모듈 조회 시 `v0.0.0-20261213032634-c2611c2b71ff`가 확인된다. 구현 시 이 모듈을 의존성으로 추가한다. 로컬 개발에서 아직 배포되지 않은 클라이언트 변경을 써야 할 때만 `replace`를 검토한다.

## 2. 확정 사항

- 오디오는 guppet이 macOS 스피커로 직접 재생한다.
- TTS는 `tts.sh`와 같은 speech API를 쓰고, 기본 목소리는 `clone:Jia-1`이다. 요청 형식은 `internal/tts`에 옮겨 두었다.
- 인증 키는 소스에 넣지 않는다. TTS는 `TTS_API_KEY`, Ravatar 토큰이 필요해지면 `RAVARTAR_API_TOKEN`을 읽는다.
- 아바타 명령은 gRPC로만 보낸다. REST 클라이언트는 만들지 않는다.

## 3. Ravatar gRPC 사용 범위

클라이언트는 `github.com/suapapa/ravartar/packages/go`의 `ravartar.Client`를 감싼다. 생성 스텁을 직접 다시 만들지 않는다.

연결:

```go
client, err := ravartar.Dial(ctx, "127.0.0.1:9999")
```

토큰이 있으면 `ravartar.WithToken(os.Getenv("RAVARTAR_API_TOKEN"))`을 넘긴다. `Health`는 토큰 없이 호출할 수 있다.

연출에 쓰는 호출:

| 목적 | 클라이언트 메서드 | 비고 |
| --- | --- | --- |
| 생존 확인 | `Health` | 재생 전에 호출한다. 실패하면 시작하지 않는다 |
| 현재 상태 | `State` | 디버그와 종료 후 확인 |
| 표정 | `SetExpression(ctx, name, durationMs)` | `durationMs`가 nil이면 기본 표정, 값이 있으면 그 시간만 리액션 |
| 모션 | `PlayMotion(ctx, name)` | `nod`, `tilt`, `breeze`, `hop`. `talk`는 립싱크와 겹치므로 기본 연출에서 쓰지 않는다 |
| 립싱크 한 프레임 | `Talk` | `open` 0..1, 선택 `form` -1..1, `ttl_ms` |
| 립싱크 스트림 | `RPC().StreamTalk` | 재생 시계에 맞춰 프레임을 보낸다 |
| 시선 | `SetPointer` | 정규화 좌표 또는 해제 |
| 파라미터 | `PatchParams`, `ClearPins` | 필요 시 |
| 초기화 | `Reset` | 재생 시작 전과 종료 후, 선택 |

표정 이름: `normal`, `smile`, `tsun`, `shy`, `wink`, `surprised`, `angry`, `sleepy`.

모션 길이는 서버가 재생한다. `nod` 1.5초, `tilt` 2.4초, `hop` 1.1초, `breeze` 5.5초. 원샷 모션은 한 번에 하나만 유지되고, 새 모션이 이전 모션을 대체한다. 리액션 표정도 한 번에 하나다.

`smile`은 눈을 감은 표정이라, 말하는 동안 기본 표정으로 유지하지 않고 `duration_ms`가 있는 짧은 리액션으로 보낸다.

실시간 립싱크는 `open`이 유지되는 동안 절차적 `talk` 움직임을 대신한다. `ttl_ms` 안에 다음 프레임이 없으면 입이 닫힌다. 기본 전송 간격은 30ms, `ttl_ms`는 150으로 둔다.

`packages/go`의 `StreamTalk(ctx, frames)`는 미리 만든 프레임을 모두 보낸 뒤 스트림을 닫는다. 재생 위치에 맞춰 보내려면 이 메서드를 쓰지 않고, `RPC().StreamTalk`로 스트림을 연 채 시계에 맞춰 `Send`한다. 재생이 끝나면 `CloseAndRecv`한다. 스트림이 비어 있으면 서버가 오류를 내므로, 립싱크를 켠 재생에서는 최소 한 프레임을 보낸다.

서버는 타임라인을 갖지 않는다. 명령은 도착한 즉시 적용된다. 싱크는 guppet의 스케줄러가 맡는다.

## 4. 구성

```text
guppet/
├── DESIGN.md
├── go.mod
├── cmd/guppet/main.go
├── internal/
│   ├── cue/          # 큐시트 스키마, JSON/YAML, 검증
│   ├── script/       # 대본 태그 파싱
│   ├── plan/         # CuePlanner
│   ├── tts/          # tts.sh와 같은 speech API. 이미 있음
│   ├── align/        # 녹음과 대본 정렬
│   ├── audio/        # MP3/WAV 디코드, 스피커 재생, 재생 위치, RMS
│   ├── avatar/       # packages/go를 감싸는 AvatarClient
│   ├── sync/         # SyncRunner
│   └── cli/
├── examples/cues/
└── testdata/
```

의존 방향은 CLI가 각 패키지를 조합하고, `sync`가 `audio`, `cue`, `avatar`를 사용한다. `avatar`만 Ravatar 패키지에 의존한다.

## 5. 인터페이스

```go
type TTSProvider interface {
    Synthesize(ctx context.Context, req TTSRequest) (TTSResult, error)
}

type CuePlanner interface {
    Plan(ctx context.Context, in PlanInput) (cue.Sheet, error)
}

type AvatarClient interface {
    Health(ctx context.Context) error
    SetExpression(ctx context.Context, name string, durationMS *uint64) error
    PlayMotion(ctx context.Context, name string) error
    SetPointer(ctx context.Context, nx, ny float64, clear bool) error
    OpenLips(ctx context.Context) (LipStream, error)
    Reset(ctx context.Context) error
    Close() error
}

type LipStream interface {
    Send(open float64, form *float64, ttlMS uint64) error
    Close() error
}

type Clock interface {
    Position() time.Duration
}

type SyncRunner interface {
    Run(ctx context.Context, sheet cue.Sheet, clock Clock) error
}
```

`AvatarClient`의 첫 구현은 gRPC 하나다. 테스트에서는 호출 시각을 기록하는 가짜 구현을 쓴다.

`internal/tts.Client`는 speech API를 호출하고 MP3 파일을 쓴다. `TTSProvider`는 이 클라이언트를 감싸고, 결과에는 파일 경로와 재생 길이를 넣는다. speech API는 단어 타임스탬프를 주지 않으므로 `Marks`는 비워 두고, 정렬 단계가 길이와 문장 경계로 시각을 채운다.

## 6. 큐시트

사람이 고치고 다시 실행할 수 있는 JSON/YAML이다. 시간은 오디오 시작 기준 밀리초다.

```yaml
version: 1
id: greeting-01
audio:
  path: takes/greeting-01.mp3
  duration_ms: 4200
avatar:
  addr: 127.0.0.1:9999
  character: go-gopher
lipsync:
  mode: envelope
  interval_ms: 30
  ttl_ms: 150
  gain: 1.0
  form: 0.15
late_policy: fire
cues:
  - at_ms: 0
    do: expression
    name: normal
  - at_ms: 180
    do: expression
    name: smile
    duration_ms: 900
  - at_ms: 220
    do: motion
    name: nod
  - at_ms: 1600
    do: expression
    name: surprised
    duration_ms: 700
  - at_ms: 1680
    do: motion
    name: tilt
  - at_ms: 2500
    do: pointer
    nx: 0.35
    ny: -0.1
  - at_ms: 3400
    do: pointer
    clear: true
  - at_ms: 4000
    do: expression
    name: normal
```

검증은 서버와 같은 이름과 범위를 쓴다. 알 수 없는 표정이나 모션, `duration_ms: 0`, 범위 밖 좌표, 오디오 길이보다 뒤인 `at_ms`는 재생 전에 거부한다. 같은 `at_ms`는 파일 순서대로 보낸다.

대본 태그는 큐시트를 만드는 입력이다. 실행 기준은 저장된 큐시트다.

```text
안녕하세요. [smile:900] [nod] 오늘은 새 기능을 소개할게요.
[surprised] [tilt] 잠깐, 이건 예상 밖인데요.
```

## 7. 재생과 싱크

재생기는 디코드한 PCM을 스피커로 보내고, 실제로 재생된 샘플 위치를 `Clock`으로 제공한다. 기준은 벽시계가 아니라 이 위치다. 첫 샘플이 나가기 시작한 시점을 0으로 둔다.

스케줄러는 재생 위치가 각 큐의 `at_ms`에 도달하면 gRPC 명령을 보낸다. 80ms 넘게 늦은 이벤트는 로그에 남기고, `late_policy`가 `fire`이면 즉시 보내고 `skip`이면 버린다.

립싱크는 큐 이벤트와 분리한다. `lipsync.mode`가 `envelope`이면 현재 재생 위치 주변 PCM의 RMS를 `open`으로 바꿔 `LipStream`에 보낸다. `procedural`은 시작 시 절차적 말하기를 켜는 용도로만 남기고, 기본 연출은 `envelope`이다. `off`이면 스트림을 열지 않는다.

TTS 결과는 MP3이므로 재생기는 MP3와 WAV를 모두 읽는다. 립싱크 RMS는 디코드된 PCM에서 계산한다.

재생이 끝나거나 취소되면 립싱크 스트림을 닫는다. 마지막 `ttl_ms`가 지나면 입이 닫힌다. 종료 시 표정을 `normal`로 되돌릴지는 CLI 옵션으로 둔다.

## 8. CLI

초기 명령:

- `guppet health` — `127.0.0.1:9999`에 `Health`를 호출하고 캐릭터를 출력한다.
- `guppet play --cue FILE` — 큐시트와 그 안의 오디오를 재생하며 명령을 보낸다. `--addr` 기본값은 `127.0.0.1:9999`, `--dry-run`은 호출 대신 예정 명령을 출력한다.
- `guppet plan --script FILE --audio FILE -o FILE` — 태그 기반 큐시트를 만든다.
- `guppet speak --script FILE --out-dir DIR` — `clone:Jia-1`로 MP3를 만들고, 큐시트를 저장한 뒤 재생한다. `--voice`, `--speed`, `--instructions`는 `tts.sh`와 같은 뜻이다.

## 9. 구현 순서

Phase 1은 `health`와 `play`이다. 손으로 쓴 큐시트를 gRPC로 보내고, 스피커 재생 위치에 맞춰 표정과 모션을 호출하며, RMS 립싱크를 `StreamTalk`로 보낸다. 가짜 아바타로 호출 시각을 검증하고, 서버가 떠 있을 때만 라이브 확인을 한다.

Phase 2는 `plan`이다. 대본 태그를 큐시트로 바꾸고, 녹음 오디오는 무음 구간과 문장 경계로 시각을 맞춘다. 대본이 없는 녹음의 STT 정렬은 인터페이스만 두고 구현은 뒤로 미룬다.

Phase 3은 `speak`이다. 태그를 제거한 문장을 TTS에 넘기고, 합성 길이로 타임라인을 만든 뒤 태그 위치의 연출을 넣는다. 규칙 연출은 문장 부호와 명시 태그를 쓰고, 태그가 규칙보다 우선한다. LLM 연출은 같은 `CuePlanner`의 다른 구현으로 추가하고, 결과는 큐시트 검증을 통과해야 한다.

## 10. 구현 시 주의

- `Dial`에 주소를 비워 넘기면 `127.0.0.1:7781`로 간다. guppet은 항상 명시한 주소를 넘긴다.
- 현재 서버는 `0.0.0.0:9999`에 바인드되어 있다. 클라이언트는 그래도 `127.0.0.1:9999`로 접속한다.
- Ravatar를 다시 띄울 때도 gRPC가 9999에 있어야 기본 설정과 맞는다. `--no-api`만 주고 `--grpc-bind`를 빼면 gRPC도 꺼진다.
- 생성된 MP3에는 단어 시각이 없다. Phase 3의 첫 정렬은 문장과 길이 기반이다.
