# guppet

대본이나 음성에 맞춰 Ravatar의 표정, 제스처, 립싱크를 시간축으로 연출하는 Go CLI입니다.

오디오는 이 도구가 macOS 스피커로 직접 재생하고, 재생 위치에 맞춰 `127.0.0.1:9999`의 Ravatar gRPC로 명령을 보냅니다.

## 준비

- Go 1.27
- gRPC로 떠 있는 Ravatar. 현재 기본 주소는 `127.0.0.1:9999`입니다.
- 음성 합성에는 작업 디렉터리의 `.env`에 `TTS_API_KEY`가 필요합니다. `.env.example`을 복사해 값을 채우면 됩니다.
- 태그 없는 문장에 표정과 모션을 붙이려면 `.env`에 `OPENAI_ENDPOINT`, `OPENAI_APIKEY`, `OPENAI_MODEL`을 넣습니다. `OPENAI_ENDPOINT`는 OpenAI 호환 base URL입니다.

```sh
cp .env.example .env
```

이미 셸에 같은 이름의 환경 변수가 있으면 그 값을 그대로 쓰고, `.env` 값으로 덮어쓰지 않습니다. `.env`는 git에 넣지 않습니다.

Ravatar 토큰이 설정되어 있으면 `RAVARTAR_API_TOKEN`을 사용합니다. 주소는 `--addr` 또는 `GUPPET_RAVARTAR_ADDR`로 바꿀 수 있습니다.

## 빌드

프로젝트 루트에서 빌드합니다.

```sh
make build
```

같은 결과는 아래 명령으로도 만들 수 있습니다.

```sh
go mod download
go build -o bin/guppet ./cmd/guppet
```

`make help`는 빌드, 테스트, 설치, 상태 확인, 문장 재생 대상을 보여 줍니다.

빌드된 파일은 `bin/guppet`입니다. `.env`는 명령을 실행하는 작업 디렉터리에서 읽으므로, 저장소 루트에서 실행합니다.

```sh
./bin/guppet health
./bin/guppet play --cue examples/cues/greeting.yaml
```

PATH에 설치하려면 다음을 사용합니다.

```sh
go install ./cmd/guppet
```

설치 위치는 `go env GOBIN`이 비어 있으면 `$(go env GOPATH)/bin`입니다.

## 문장 하나를 바로 재생

Ravatar가 `127.0.0.1:9999`에서 떠 있고, 저장소 루트에 `.env`가 있으면 아래처럼 실행합니다.

```sh
./bin/guppet speak --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
```

이 명령은 문장을 `clone:Jia-1` 목소리로 합성하고, 인사에는 짧은 미소, 소개에는 끄덕임을 넣은 뒤 스피커로 재생하면서 아바타에 맞춥니다. `.env`에 OpenAI 설정이 있으면 태그 없는 문장에 표정과 모션 태그를 먼저 붙입니다. 결과 파일은 `work/speak/`에 저장됩니다. 재생은 현재 캐릭터와 창 크기, 확대 비율을 바꾸지 않습니다.

큐시트만 임시로 만들려면 다음을 사용합니다. 출력된 경로가 생성된 `sheet.yaml`입니다.

```sh
./bin/guppet sheet --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
```

만들어 둔 큐시트는 다음처럼 재생합니다.

```sh
./bin/guppet play --cue /path/to/sheet.yaml
```

같은 동작을 소스에서 바로 실행할 수도 있습니다.

```sh
go run ./cmd/guppet speak --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
```

## 명령

```sh
go run ./cmd/guppet health
go run ./cmd/guppet play --cue examples/cues/greeting.yaml
go run ./cmd/guppet play --cue FILE --dry-run
go run ./cmd/guppet sheet --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
go run ./cmd/guppet plan --script line.txt --audio take.wav -o sheet.yaml
go run ./cmd/guppet plan --script talk.srt --audio take.wav -o sheet.yaml
go run ./cmd/guppet speak --script line.txt --out-dir takes/demo
go run ./cmd/guppet speak --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
go run ./cmd/guppet direct --text "안녕하세요. 오늘은 새 기능을 소개할게요."
```

| 명령 | 하는 일 |
| --- | --- |
| `health` | Ravatar 상태와 캐릭터를 출력합니다 |
| `play` | 큐시트와 오디오를 재생하며 표정, 모션, 립싱크를 보냅니다. 캐릭터와 크기는 바꾸지 않습니다. 녹화용 시트는 스피커를 끄고 재생합니다 |
| `plan` | 대본 태그와 오디오 길이로 큐시트를 만듭니다. `.srt` 대본은 자막 시각과 기존 음성으로 녹화용 큐시트를 만듭니다 |
| `sheet` | 문장이나 대본으로 큐시트만 만듭니다. `--out-dir`이 없으면 임시 디렉터리에 저장하고 경로를 출력합니다 |
| `speak` | 태그를 뺀 대본을 `clone:Jia-1` 목소리로 합성하고, 큐시트를 만든 뒤 재생합니다 |
| `direct` | 태그 없는 문장에 표정과 모션 태그를 붙여 출력합니다. `OPENAI_ENDPOINT`, `OPENAI_APIKEY`, `OPENAI_MODEL`이 필요합니다 |

`speak` 옵션 `--voice`, `--speed`, `--instructions`는 `tts.sh`와 같은 뜻입니다. `--no-play`는 파일만 만들고 재생하지 않습니다.

`LOG_LEVEL`이 `DEBUG`이면 진행 상태를 표준 오류로 출력합니다. 명령, 연출, 합성, 큐, 재생 단계가 보이며 키 값은 출력하지 않습니다.

```sh
LOG_LEVEL=DEBUG ./bin/guppet speak --script examples/demo.txt --no-play
```

## 대본 태그

```text
안녕하세요. [smile:900] [nod] 오늘은 새 기능을 소개할게요.
[surprised] [tilt] 잠깐, 이건 예상 밖인데요?
```

표정: `normal`, `smile`, `tsun`, `shy`, `wink`, `surprised`, `angry`, `sleepy`

모션: `nod`, `tilt`, `hop`, `breeze`

`[smile:900]`처럼 뒤에 밀리초를 붙이면 그 시간만 표정이 유지됩니다. 숫자를 생략한 `smile`은 900ms 리액션입니다. `[look:0.3,-0.1]`은 시선을 옮깁니다.

SRT와 기존 음성을 주면 `plan`은 음성 길이만큼의 녹화용 큐시트만 만듭니다. 자막 시각은 음성 시작을 0으로 맞추고, 표정과 제스처의 시작 시각과 유지 시간은 LLM이 정합니다. `OPENAI_ENDPOINT`, `OPENAI_APIKEY`, `OPENAI_MODEL`이 필요합니다. 만든 시트를 `play`로 재생하면 스피커는 꺼지고, 립싱크는 그 음성의 파형을 따릅니다. 화면 녹화는 재생이 시작된 뒤 직접 하면 됩니다.

```sh
./bin/guppet plan --script talk.srt --audio take.wav -o talk.yaml
./bin/guppet play --cue talk.yaml
```

태그가 없는 문장은 키워드 규칙으로 표정과 모션을 고릅니다. `OPENAI_ENDPOINT`, `OPENAI_APIKEY`, `OPENAI_MODEL`이 모두 있으면 `speak`, `sheet`, `plan`이 문장 의미에 맞춰 `[smile:900]`, `[nod]` 같은 태그를 넣습니다. 이미 태그가 있는 대본은 그대로 둡니다. 붙인 대본만 보려면 `direct`를 사용합니다.

```sh
./bin/guppet direct --text "안녕하세요. 오늘은 새 기능을 소개할게요. 잠깐, 이건 예상 밖인데요?"
```

## 큐시트

실행 기준은 JSON 또는 YAML 큐시트입니다. 시간은 오디오 시작 기준 밀리초입니다. 예시는 [`examples/cues/greeting.yaml`](examples/cues/greeting.yaml)에 있습니다.

설계 내용은 [`DESIGN.md`](DESIGN.md)를 참고하세요.

## 테스트

```sh
make test
```
