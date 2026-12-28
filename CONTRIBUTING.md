# Working on LookyLook

One Go program without outside libraries. It records, stores, judges, and serves its own page on `127.0.0.1:47811`, shown in a window of its own.

## Start here

You need Go 1.23 or newer. You don't need Windows for most of it: on Linux or a Mac, the same program runs with scripted data.

```
go run ./cmd/lookylook -hours 3   # the demo; open the link it prints
go test ./...                     # replays scripted lag through the detector and checks each verdict
./build.sh                        # LookyLook.exe, from any system
```

On Windows, `LookyLook.exe -demo` shows the demo, and `-portable` runs the real thing without installing it.

## Where things are

The program starts in `cmd/lookylook`. The Go files named below are in `internal/app`. `embed.go` builds `ui/`, the lists in `assets/` and the licences into the program.

| Files | What they do |
|---|---|
| `win_*.go`, `main_windows.go` | Everything that touches Windows: kernel traces, counters, network, devices, tuning, installing, updating |
| `agg.go`, `model.go` | Collects readings into one Tick a second. The JSON names are on disk: never rename them |
| `hub.go`, `store.go`, `ring.go`, `mem.go` | Passes ticks on, keeps them on disk and packed in memory, gives memory back |
| `detect.go`, `dropout.go` | Finds lag and judges causes. `dropout.go` is the internet part |
| `apphist*.go`, `insight.go` | History per program |
| `net*.go` | Devices at home |
| `minutes.go`, `compare.go`, `tune*.go` | Tuning: a line a minute, before and after, the suggestions, router guides |
| `archive.go`, `flags.go` | What is put away, and what is suspicious |
| `brief.go`, `claude.go` | The text Claude gets, and talking to Claude |
| `update.go` | Finding, fetching and checking a new version |
| `sim.go`, `demo_*.go` | The demo, which is also the test bench |
| `ui/` | The page. Plain JavaScript and CSS, no build step |
| `tools/standin/` | Pretends to be the parts of Windows that Wine lacks |
| `tools/` | Scripts for measuring and taking pictures. `tools/release` signs releases |

The Board is three files: `ui/board.js` has the arrangement, its rules and the links, `ui/panels.js` the kinds of panel, `ui/arrange.js` the dragging. A new kind of panel is one entry in `TYPES`. `node tools/layout.js` tries thousands of random moves on the rules.

## Rules

- Standard library only.
- The page shows text with `textContent`, never `innerHTML`. It talks only to its own server, and every change carries the `X-LookyLook` header.
- Plain words, sentence case, no exclamation marks. Orange means lag and nothing else. The six resource colours are the same everywhere.
- Every table uses `sortHead` and `sorted`, every amount `amount()`, and everything has a right-click menu through `ctx()`.
- Say what isn't known. Causes carry a confidence, and estimates are marked.
- Suspicious things are flagged and explained, never blocked or closed.
- Nothing is sent anywhere unless the person asked for it. Names and addresses are taken out before Claude sees a recording. Never ask for a router's password.
- Tuning claims need a source next to them in `tune_items.go` and `tune_parts.go`. A suggestion is a setting with a value, in a program or page that is named, and it is judged by something `compare.go` measures: no cleaning, no buying, no cables. Tuning by the maker's own app or by a lower voltage is fine, manual memory timings are not, because unstable memory damages files quietly. The risk is always named. Anything that leads into the BIOS starts with the BitLocker recovery key; a test guards that.
- Don't trim the working set to make memory look small. It causes the hitches this program exists to find.
- Small version steps. The middle number goes up only for something really new.

## Traps

- Two copies share port 47811. A test copy left running makes the next one look broken.
- After a change to the store or history, check that an older version's recordings still open, and that the previous version can still read the new ones: an update that fails goes back to it.
- Go keeps memory after a big question unless told otherwise, see `mem.go`. Measure several times.
- A preview inside the page inherits the chosen look unless it is scoped, see `icons.css` and `themes.css`.
- A lost ping takes 950 ms to show. Pings are aligned to the second so that they land in the right one.
- Something that can't be read is not the same as something that's right, see `right` in `tune.go`.
- Under Wine, `TestNoFalseAlarms` fails in its clean-up only, and no network adapters are found. `tools/win.sh` starts Wine with a clean environment, because it can crash on a crowded one.

## Written with Claude

Claude, Anthropic's AI model, wrote nearly all of this code, and commits it wrote say so. Changes made with AI are welcome on the same terms as any other: you have read it, you have run it, and you can explain it. Say in the pull request which parts were generated and what you tested on.

## Licence

LookyLook is under the GNU General Public License, version 3 or later. By sending a change you agree that it is published under the same licence, and that you have the right to do so.
