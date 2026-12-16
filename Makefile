BIN_DIR := bin
BIN := $(BIN_DIR)/guppet
PKG := ./cmd/guppet
TEXT ?= 안녕하세요 오늘은 새로운 기능을 소개할게요

.PHONY: all build test fmt tidy install clean health doctor sheet speak play direct help

all: build

help:
	@echo "make build    실행 파일을 $(BIN) 에 만듭니다"
	@echo "make test     go test ./..."
	@echo "make fmt      gofmt 로 소스를 정리합니다"
	@echo "make tidy     go mod tidy"
	@echo "make install  go install $(PKG)"
	@echo "make health   Ravatar 상태를 확인합니다"
	@echo "make doctor   Ravatar, OpenAI, TTS, 녹화 준비 상태를 확인합니다"
	@echo "make sheet    TEXT 문장의 큐시트만 임시 생성합니다"
	@echo "make play     CUE 큐시트를 재생합니다"
	@echo "make speak    TEXT 문장을 합성하고 재생합니다"
	@echo "make direct   TEXT 문장에 표정과 모션 태그를 붙입니다"
	@echo "make clean    $(BIN_DIR) 과 work 산출물을 지웁니다"

build:
	go mod download
	mkdir -p $(BIN_DIR)
	go build -o $(BIN) $(PKG)

test:
	go test ./...

fmt:
	gofmt -w cmd internal pkg

tidy:
	go mod tidy

install:
	go install $(PKG)

health: build
	./$(BIN) health

doctor: build
	./$(BIN) doctor

sheet: build
	./$(BIN) sheet --text "$(TEXT)"

play: build
	./$(BIN) play --cue "$(CUE)"

speak: build
	./$(BIN) speak --text "$(TEXT)"

direct: build
	./$(BIN) direct --text "$(TEXT)"

clean:
	rm -rf $(BIN_DIR) work
