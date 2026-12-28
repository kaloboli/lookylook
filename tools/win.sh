#!/bin/bash
# win.sh exe args...: run a Windows program under Wine with a clean environment
exec env -i HOME="${WINEHOME:-/tmp/wp}" PATH=/usr/bin:/bin DISPLAY=:99 WINEARCH=win64 WINEDEBUG=-all LANG=C /usr/lib/wine/wine64 "$@"
