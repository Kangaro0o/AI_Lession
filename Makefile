SHELL := /bin/sh
GO ?= go
LDFLAGS ?= -s -w
CGO_ENABLED ?= 0

.PHONY: all test vet build clean run

all: vet test build

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

build: build/classroom-darwin-arm64 build/classroom-darwin-amd64 build/classroom-windows-amd64.exe

build/classroom-darwin-arm64:
	mkdir -p build
	CGO_ENABLED=$(CGO_ENABLED) GOOS=darwin GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ ./cmd/classroom

build/classroom-darwin-amd64:
	mkdir -p build
	CGO_ENABLED=$(CGO_ENABLED) GOOS=darwin GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ ./cmd/classroom

build/classroom-windows-amd64.exe:
	mkdir -p build
	CGO_ENABLED=$(CGO_ENABLED) GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ ./cmd/classroom

run:
	$(GO) run ./cmd/classroom

clean:
	rm -rf build
