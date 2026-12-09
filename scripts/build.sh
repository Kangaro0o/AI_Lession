#!/bin/sh
# Build the three classroom executables.  Run from anywhere.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
export CGO_ENABLED=0
LDFLAGS="-s -w"

GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "$LDFLAGS" -o build/classroom-darwin-arm64 ./cmd/classroom
GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o build/classroom-darwin-amd64 ./cmd/classroom
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o build/classroom-windows-amd64.exe ./cmd/classroom

ls -lh build/classroom-*
