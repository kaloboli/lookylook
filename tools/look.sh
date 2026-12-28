#!/bin/bash
# look.sh out w h acts...: a picture of the running demo
cd "$(dirname "$0")/.."
K=$(cat "$(cat /tmp/bb.dir)/session.key")
env -u HTTPS_PROXY -u HTTP_PROXY -u https_proxy -u http_proxy SESSION="$K" node tools/shot.js "http://127.0.0.1:47811/" "$@"
