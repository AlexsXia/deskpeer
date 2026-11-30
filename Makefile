GO ?= go
MYGO ?= $(GO) tool mygo

.PHONY: all test vet fmt build agent server server-linux service probe client cross run mac-dev mac-dev-run

all: test vet build client

build: server agent service probe

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./cmd ./internal

server:
	$(GO) build -o dist/deskpeer-server-windows-amd64.exe ./cmd/deskpeer-server

server-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "-s -w" -o dist/deskpeer-server-linux-amd64 ./cmd/deskpeer-server

service:
	$(GO) build -trimpath -ldflags "-s -w" -o dist/deskpeer-service-windows-amd64.exe ./cmd/deskpeer-service

probe:
	$(GO) build -trimpath -ldflags "-s -w" -o dist/deskpeer-probe-windows-amd64.exe ./cmd/deskpeer-probe

agent:
	$(GO) build -o dist/deskpeer-agent-windows-amd64.exe ./cmd/deskpeer-agent

client:
	$(MYGO) build -skip-installer

mac-dev:
	@identity="$$(security find-identity -v -p codesigning | awk -F'"' '/GoNavi Dev Signing/{print $$2; exit}')"; \
	if [ -z "$$identity" ]; then identity="$$(security find-identity -v -p codesigning | awk -F'"' '/Apple Development/{print $$2; exit}')"; fi; \
	if [ -z "$$identity" ]; then echo "No macOS code signing identity; TCC permissions would reset on every build." >&2; exit 1; fi; \
	CGO_ENABLED=1 $(MYGO) build -skip-dmg -sign "$$identity"

mac-dev-run:
	@identity="$$(security find-identity -v -p codesigning | awk -F'"' '/GoNavi Dev Signing/{print $$2; exit}')"; \
	if [ -z "$$identity" ]; then identity="$$(security find-identity -v -p codesigning | awk -F'"' '/Apple Development/{print $$2; exit}')"; fi; \
	if [ -z "$$identity" ]; then echo "No macOS code signing identity; TCC permissions would reset on every reload." >&2; exit 1; fi; \
	CGO_ENABLED=1 $(MYGO) dev -sign "$$identity"

cross:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -o dist/deskpeer-agent-linux-amd64 ./cmd/deskpeer-agent
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) build -o dist/deskpeer-agent-darwin-amd64 ./cmd/deskpeer-agent
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build -o dist/deskpeer-agent-darwin-arm64 ./cmd/deskpeer-agent

run:
	$(GO) run ./cmd/deskpeer-server serve
