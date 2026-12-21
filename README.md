<img src="assets/hero.png" alt="gokdu" width="128" height="128" />

# gokdu

이름은 꼭두각시에서 왔습니다. 무대 위에서 웃고 말하는 쪽이 각시([gaksi](https://github.com/suapapa/gaksi))라면, 뒤에서 그 줄을 당기는 손이 꼭두(gokdu)입니다. 각시가 표정을 바꾸고 고개를 끄덕이는 동안, 꼭두는 대본의 박자에 맞춰 줄을 당깁니다.

대본이나 음성에 맞춰 [Gaksi](https://github.com/suapapa/gaksi)의 표정, 제스처, 립싱크를 시간축으로 연출하는 Go CLI입니다.

오디오는 이 도구가 macOS 스피커로 직접 재생하고, 재생 위치에 맞춰 `127.0.0.1:7781`의 Gaksi gRPC로 명령을 보냅니다. SRT로 만든 녹화용 큐시트는 재생할 때 스피커를 끕니다.

## 데모

[나노바나나3로 딸깍 버튜버가 될 수 있다고? 해봤습니다.](https://youtube.com/shorts/IW1g0E1q7Zc?si=7ivSkEYowP8nGeMj)

[![꼭두 데모 영상](https://img.youtube.com/vi/IW1g0E1q7Zc/hqdefault.jpg)](https://youtube.com/shorts/IW1g0E1q7Zc?si=7ivSkEYowP8nGeMj)

## 준비

- Go 1.27
- gRPC로 떠 있는 [Gaksi](https://github.com/suapapa/gaksi). 현재 기본 주소는 `127.0.0.1:7781`입니다.
- 음성 합성은 태그 붙이기와 `OPENAI_APIKEY`, `OPENAI_ENDPOINT`를 공유합니다. 모델은 `OPENAI_TTS_MODEL`로 고르며 기본값은 `tts`입니다. `.env.example`을 복사해 값을 채우면 됩니다.
- 태그 없는 문장에 표정과 모션을 붙이려면 `.env`에 `OPENAI_APIKEY`를 넣습니다. `OPENAI_ENDPOINT`는 OpenAI 호환 base URL(기본 `https://api.openai.com/v1`)이고, `OPENAI_MODEL`의 기본값은 `gpt-6.1-terra`입니다. `OPENAI_APIKEY`가 없거나 `OPENAI_*` 설정이 잘못되면 태그 없는 대본이나 `.srt`로 큐시트를 만들지 않습니다.

```sh
cp .env.example .env
```

이미 셸에 같은 이름의 환경 변수가 있으면 그 값을 그대로 쓰고, `.env` 값으로 덮어쓰지 않습니다. `.env`는 git에 넣지 않습니다.

Gaksi 토큰이 설정되어 있으면 `GAKSI_API_TOKEN`을 사용합니다. 주소는 `--addr` 또는 `GOKDU_GAKSI_ADDR`로 바꿀 수 있습니다.

## 빌드

프로젝트 루트에서 빌드합니다.

```sh
make build
```

같은 결과는 아래 명령으로도 만들 수 있습니다.

```sh
go mod download
go build -o bin/gokdu ./cmd/gokdu
```

`make help`는 빌드, 테스트, 설치, 상태 확인, 문장 재생 대상을 보여 줍니다.

빌드된 파일은 `bin/gokdu`입니다. `.env`는 명령을 실행하는 작업 디렉터리에서 읽으므로, 저장소 루트에서 실행합니다.

```sh
./bin/gokdu health
./bin/gokdu doctor
./bin/gokdu play --cue examples/cues/greeting.yaml
```

PATH에 설치하려면 다음을 사용합니다.

```sh
go install ./cmd/gokdu
```

설치 위치는 `go env GOBIN`이 비어 있으면 `$(go env GOPATH)/bin`입니다.

## 문장 하나를 바로 재생

Gaksi가 `127.0.0.1:7781`에서 떠 있고, 저장소 루트에 `.env`가 있으면 아래처럼 실행합니다.

```sh
./bin/gokdu speak --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
```

이 명령은 문장을 `clone:Jia-1` 목소리로 합성하고, 인사에는 짧은 미소, 소개에는 끄덕임을 넣은 뒤 스피커로 재생하면서 아바타에 맞춥니다. 태그 없는 문장은 OpenAI(`OPENAI_APIKEY`, 기본 엔드포인트 `https://api.openai.com/v1`, 기본 모델 `gpt-6.1-terra`)로 표정과 모션 태그를 먼저 붙이며, `OPENAI_APIKEY`가 없거나 `OPENAI_*` 설정이 잘못되면 큐시트를 만들지 않습니다. 결과 파일은 `work/speak/`에 저장됩니다. 재생은 현재 캐릭터와 창 크기, 확대 비율을 바꾸지 않습니다.

큐시트만 임시로 만들려면 다음을 사용합니다. 출력된 경로가 생성된 `sheet.yaml`입니다.

```sh
./bin/gokdu sheet --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
```

만들어 둔 큐시트는 다음처럼 재생합니다.

```sh
./bin/gokdu play --cue /path/to/sheet.yaml
```

같은 동작을 소스에서 바로 실행할 수도 있습니다.

```sh
go run ./cmd/gokdu speak --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
```

## 명령

```sh
go run ./cmd/gokdu health
go run ./cmd/gokdu doctor
go run ./cmd/gokdu play --cue examples/cues/greeting.yaml
go run ./cmd/gokdu play --cue FILE --dry-run
go run ./cmd/gokdu sheet --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
go run ./cmd/gokdu plan --script line.txt --audio take.wav -o sheet.yaml
go run ./cmd/gokdu plan --text "안녕하세요 오늘은 새로운 기능을 소개할게요" --audio take.wav -o sheet.yaml
go run ./cmd/gokdu plan --script talk.srt --audio take.wav -o sheet.yaml
go run ./cmd/gokdu speak --script line.txt --out-dir takes/demo
go run ./cmd/gokdu speak --text "안녕하세요 오늘은 새로운 기능을 소개할게요"
go run ./cmd/gokdu direct --text "안녕하세요. 오늘은 새 기능을 소개할게요."
```

| 명령 | 하는 일 |
| --- | --- |
| `health` | Gaksi 상태와 캐릭터를 출력합니다 |
| `doctor` | Gaksi 연결, OpenAI 설정/연결, TTS 연결, 화면 녹화 준비 상태를 점검해 출력합니다 (`make doctor`) |
| `play` | 큐시트와 오디오를 재생하며 표정, 모션, 립싱크를 보냅니다. 캐릭터와 크기는 바꾸지 않습니다. 녹화용 시트는 스피커를 끄고 재생합니다 |
| `plan` | 대본 태그와 오디오 길이로 큐시트를 만듭니다. `.srt` 대본은 자막 시각과 기존 음성으로 녹화용 큐시트를 만듭니다 |
| `sheet` | 문장이나 대본으로 큐시트만 만듭니다. `--out-dir`이 없으면 임시 디렉터리에 저장하고 경로를 출력합니다 |
| `speak` | 태그를 뺀 대본을 `clone:Jia-1` 목소리로 합성하고, 큐시트를 만든 뒤 재생합니다 |
| `direct` | 태그 없는 문장에 표정과 모션 태그를 붙여 출력합니다. `OPENAI_APIKEY`가 필요하며 `OPENAI_ENDPOINT` 기본값은 `https://api.openai.com/v1`, `OPENAI_MODEL` 기본값은 `gpt-6.1-terra`입니다 |

`speak` 옵션 `--voice`, `--speed`, `--instructions`는 `tts.sh`와 같은 뜻입니다. `--no-play`는 파일만 만들고 재생하지 않습니다.

## 아바타 녹화

`speak`나 `play`를 실행하면서 Gaksi 창을 녹화하려면 저장소 루트에서 다음을 사용합니다. Gaksi 창이 화면에 보여야 합니다.

```sh
python3 skills/record-gaksi/scripts/record-gaksi.py speak --text "안녕하세요"
python3 skills/record-gaksi/scripts/record-gaksi.py play --cue work/speak/sheet.yaml
```

녹화기는 문장을 먼저 합성한 뒤 Gaksi 창만 녹화하고, 큐시트를 재생합니다. 결과 MP4에는 합성 음성이 들어갑니다. 기본 저장 위치는 `speak`의 출력 디렉터리, 또는 큐시트와 같은 디렉터리의 `avatar.mp4`입니다. `--out FILE`로 경로를 바꿀 수 있습니다. `speak`에 넘기는 `--text`, `--script`, `--out-dir`, `--voice`, `--speed`, `--instructions`, `--addr`는 그대로 전달됩니다.

## SRT로 녹화용 큐시트 만들기

SRT 자막과 이미 있는 음성 파일을 주면, 그 음성 길이만큼의 큐시트만 만듭니다. 음성은 합성하지 않습니다. 만든 시트는 아바타 화면을 직접 녹화할 때 재생합니다.

`.env`에 `OPENAI_APIKEY`가 필요합니다(`OPENAI_ENDPOINT` 기본값은 `https://api.openai.com/v1`, `OPENAI_MODEL` 기본값은 `gpt-6.1-terra`). `OPENAI_APIKEY`가 없거나 `OPENAI_*` 설정이 잘못되면 큐시트를 만들지 않습니다.

```sh
./bin/gokdu plan --script talk.srt --audio take.wav -o talk.yaml
./bin/gokdu play --cue talk.yaml
```

- 자막의 시작과 끝 시각을 큐시트 타임라인으로 씁니다. 음성 파일의 0초가 SRT의 `00:00:00,000`과 같습니다.
- 큐시트 길이는 음성 파일 전체 길이입니다.
- 자막 본문은 대사로 읽고, 표정과 제스처, 시작 시각, 유지 시간은 LLM이 정합니다. 동작은 해당 자막의 시작보다 앞서거나 끝난 뒤로 이어질 수 있습니다.
- 시작 시각이 음성 시작보다 앞이면 0으로 두고, 유지 시간이 음성 끝을 넘으면 끝에서 자릅니다. 시작 시각이 음성 길이보다 뒤면 그 큐는 넣지 않습니다.
- `smile`은 눈을 감는 표정이라 말하는 동안 짧은 리액션으로 보내고, 유지 시간은 900ms를 넘기지 않습니다.
- 제스처가 겹치면 나중에 시작한 동작이 이전 동작을 대체합니다. 제스처 길이는 시트에 `duration_ms`로 남습니다. 서버는 모션을 정해진 길이로 재생하고, 동작이 먼저 끝나면 대기 자세로 돌아갑니다.
- 출력 경로가 `.json`이면 JSON, 그 밖에는 YAML로 저장합니다. 오디오 경로는 시트 디렉터리 기준 상대 경로로 적습니다.
- SRT를 읽지 못하거나 자막 시각이 잘못되면 오류를 내고 큐시트를 쓰지 않습니다.

녹화용 시트를 `play`로 재생하면 실행 직후 음성 0초부터 진행합니다. 스피커는 끄고, 시계는 재생 위치를 따릅니다. 립싱크는 기존 음성의 파형을 쓰며, 첫 자막 전과 마지막 자막 뒤는 입을 닫고 대기합니다. 캐릭터, 창 크기, 확대 비율은 바꾸지 않습니다. 화면 녹화는 재생이 시작된 뒤 직접 하면 됩니다.

`LOG_LEVEL`이 `DEBUG`이면 진행 상태를 표준 오류로 출력합니다. 명령, 연출, 합성, 큐, 재생 단계가 보이며 키 값은 출력하지 않습니다.

```sh
LOG_LEVEL=DEBUG ./bin/gokdu speak --script examples/demo.txt --no-play
```

## 대본 태그

```text
안녕하세요. [smile:900] [nod] 오늘은 새 기능을 소개할게요.
[surprised] [tilt] 잠깐, 이건 예상 밖인데요?
```

표정: `normal`, `smile`, `tsun`, `shy`, `wink`, `surprised`, `angry`, `sleepy`

모션: `nod`, `tilt`, `hop`, `breeze`

`[smile:900]`처럼 뒤에 밀리초를 붙이면 그 시간만 표정이 유지됩니다. 숫자를 생략한 `smile`은 900ms 리액션입니다. `[look:0.3,-0.1]`은 시선을 옮깁니다.

태그가 없는 문장은 `OPENAI_APIKEY`로 OpenAI(`OPENAI_ENDPOINT` 기본 `https://api.openai.com/v1`, `OPENAI_MODEL` 기본 `gpt-6.1-terra`)를 호출해 문장 의미에 맞춰 `[smile:900]`, `[nod]` 같은 태그를 넣습니다. `OPENAI_APIKEY`가 없거나 `OPENAI_*` 설정이 잘못되면 `speak`, `sheet`, `plan`은 큐시트를 만들지 않고 오류를 반환합니다. 이미 태그가 있는 대본은 OpenAI 호출 없이 그대로 두고 규칙으로 큐시트를 만듭니다. 붙인 대본만 보려면 `direct`를 사용합니다.

```sh
./bin/gokdu direct --text "안녕하세요. 오늘은 새 기능을 소개할게요. 잠깐, 이건 예상 밖인데요?"
```

## 큐시트

실행 기준은 JSON 또는 YAML 큐시트입니다. 시간은 오디오 시작 기준 밀리초입니다. 예시는 [`examples/cues/greeting.yaml`](examples/cues/greeting.yaml)에 있습니다.

설계 내용은 [`DESIGN.md`](DESIGN.md)를 참고하세요.

## Go 라이브러리 (`pkg/gaksi`)

다른 Go 애플리케이션에서 `github.com/suapapa/gokdu/pkg/gaksi` 패키지를 사용하면 포인터 헬퍼나 protobuf 구조체를 직접 다루지 않고 Gaksi를 제어할 수 있습니다.

```go
av, err := gaksi.Dial(ctx, gaksi.DefaultAddr)
if err != nil {
	return err
}
defer av.Close()

_ = av.SetExpression(ctx, gaksi.ExprNormal)
_ = av.React(ctx, gaksi.ExprSmile, 900*time.Millisecond)
_ = av.PlayMotion(ctx, gaksi.MotionNod)
_ = av.LookAt(ctx, 0.3, -0.1)
_ = av.SetZoom(ctx, 1.3)

lips, err := av.OpenLipStream(ctx, gaksi.WithLipForm(0.15))
if err == nil {
	_ = lips.Send(0.75)
	_ = lips.CloseMouth()
	_ = lips.Close()
}
```

기본적으로 `GAKSI_API_TOKEN` 환경 변수가 있으면 Bearer 토큰으로 전송하며, `gaksi.WithToken(...)` 옵션으로 직접 지정할 수도 있습니다.

## 테스트

```sh
make test
```
