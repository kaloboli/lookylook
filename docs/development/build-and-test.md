[Documentation](../README.md) › [Development](README.md)

# Build and test

One command builds LookyLook, and it needs only Go 1.23 or newer.

## Build

On Windows:

```
go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o LookyLook.exe ./cmd/lookylook
```

From Linux or a Mac, `./build.sh` does the same for Windows.

## Look at it without Windows

```
go run ./cmd/lookylook -hours 3 -dir /tmp/demo
```

This runs the demo with 3 hours of scripted history and prints a link to open. On Linux and Mac there is only the demo, since the readings exist for Windows alone.

## Test

| Layer | How | Covers |
| --- | --- | --- |
| Logic | `go test ./...` | Detector verdicts, false alarms, dropouts, statistics, storage, home network, Tuning |
| Windows code | The `win_*_test.go` files, run in Wine or on Windows | Structures and calls that Linux can't check |
| Whole program in Wine | A build with `-tags standin` and `standin.dll` | Traces, counters, NVIDIA, pings and network cards that Wine lacks |
| Page | Scripts in `tools/` | Memory, styles and contrast, mouse, screenshots |
| Real PC | Settings, Copy report | Everything above can't show |
| On GitHub | `.github/workflows/test.yml`, on every push to main and every pull request | The tests with the rules for arranging the Board and for the Firefox add-on, on Linux and on Windows. On Windows it also opens the real window, works its buttons, switches Bare on and off, goes from the welcome screen to the mini window and back, and keeps pictures |

Build the stand-in library in tools/standin with:

```
zig cc -target x86_64-windows-gnu -shared -o standin.dll standin.c standin.def -lws2_32
```

Put it in `C:\standin`. The first letter in `C:\standin\ping.txt` steers the pings: `u` fine, `i` internet drops, `o` only 1.1.1.1 silent, `l` router drops.

| Script in `tools/` | Does |
| --- | --- |
| `mem.sh`, `heap.js` | Memory of the program, and of the page |
| `themes.js` | Contrast and colours of every preset, dark and light, and all 1,800 pairs of style and chart colours, also for colour-blind eyes |
| `race.sh` | Looks for data races |
| `mouse.js`, `shot.js` | Drives the mouse, takes screenshots |
| `pings.sh` | Runs the ping loop through its four situations |
| `palettes.js` | Writes the presets' colours from `ui/style.js` into `ui/themes.css` |
| `start.sh`, `look.sh` | Starts the demo in a new folder, and takes a picture of it, with a script run in the page first if you like |
| `archive.js`, `pages.js`, `fit.js`, `sorts.js` | Scripts for look.sh: archiving with undo and search, whether everything fits, and every sortable column |
| `win.sh` | Runs a Windows build under Wine with a clean environment |
| `release/` | Makes signing keys, signs and publishes a release, and checks one the way LookyLook does. Needs Go 1.24 |
| `layout.js` | Tries thousands of random moves on the Board's arranging rules, without a page |
| `ranges.js` | Reads typed times and steps through days in three time zones, without a page |
| `addon.js` | Replays browsing through the add-on's rules, with leaking and well-behaved extensions |
| `verdicts.js` | A script for look.sh: Real problem, False alarm and archiving on Programs, Flags and the Windows log |
| `dial.js` | A script for look.sh: draws the Dial at 46 panel sizes and checks that every text on it is whole and covers no other |

The scripts run from any folder.

## Release

GitHub builds, signs and publishes a release after the maintainer has approved that one. The steps, and how the keys are kept, are in [Making a release](../releasing.md). Before one:

- Run the tests, and check memory more than once.
- Update the pages here that the change touches.
