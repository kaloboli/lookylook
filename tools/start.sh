#!/bin/bash
# start.sh hours: build and start the demo in a new folder; the folder and process id are kept in /tmp/bb.*
cd "$(dirname "$0")/.." && go build -o /tmp/bb-demo ./cmd/lookylook || exit 1
kill "$(cat /tmp/bb.pid)" 2>/dev/null; sleep 1
D=$(mktemp -d /tmp/bb-run-XXXXXX)
echo "$D" > /tmp/bb.dir
/tmp/bb-demo -dir "$D" -hours "$1" > /tmp/bb.out 2>&1 &
echo $! > /tmp/bb.pid
sleep 9
