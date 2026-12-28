#!/bin/sh
# Builds LookyLook.exe. Needs only Go 1.23 or newer, no other packages.
set -e
cd "$(dirname "$0")"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o "${1:-LookyLook.exe}" ./cmd/lookylook
