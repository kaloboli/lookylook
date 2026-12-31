[Documentation](../README.md) › [Development](README.md)

# Architecture

LookyLook is one Go program without dependencies. It reads Windows, turns the readings into one tick a second, judges and stores each tick, and serves its own page to its own window on the same PC.

## The path of a second

1. Collectors in `win_*.go` read Windows, each at its own pace.
2. `agg.go` closes the second and makes one `Tick` out of it.
3. `hub.go` passes the tick to storage, the lag detector, the flags, program history and Tuning.
4. `server.go` sends it to every open page as an event.
5. The page in `ui/` draws it.

```mermaid
flowchart LR
  W["Windows readings<br>win_*.go"] --> T["One tick a second<br>agg.go"]
  D["Demo<br>sim.go, demo_*.go"] --> T
  T --> H["Hub<br>hub.go"]
  H --> M["Disk and memory<br>store.go, ring.go"]
  H --> L["Lag and its causes<br>detect.go, dropout.go"]
  H --> F["Flags and Windows log<br>flags.go, events.go"]
  H --> P["Program history<br>apphist.go, insight.go"]
  H --> U["Tuning<br>minutes.go, tune.go"]
  H <--> S["Server<br>server.go"]
  S <--> G["Page<br>ui/, in its window"]
```

Every reading passes through the hub, and the page sees only what the server gives it.

## Folders

The Go code is in `internal/`, one folder per subject since 0.6.0. The rest of the repository:

| Folder | Holds |
| --- | --- |
| `cmd/lookylook` | Where the program starts, and its Windows icon and manifest |
| `internal/` | All other Go code, see the next table |
| `ui/` | The page |
| `addon/firefox` | The Firefox add-on. watch.js decides what is a leak and what is noise, background.js listens and reports |
| `assets/` | Lists of programs, address owners and device makers, icons, and licences |
| `embed.go` | Builds `ui/`, the lists and the licences into the program |
| `docs/` | These pages, the release steps, what changed in each version, and pictures |
| `tools/` | Scripts for testing, measuring and pictures |
| `tools/standin` | Pretends to be the parts of Windows that Wine lacks |
| `tools/release` | Signs and publishes releases |
| `.github/` | The tests, builds and releases on GitHub, and how to report a security problem |

Files called `win_*.go` are built for Windows only, `other_*.go` for everything else, and `demo_*.go` is a subject's part of the demo.

## Which file does what

| Folder in `internal/` | What it does | Files to know |
| --- | --- | --- |
| `app` | The program itself: starting, tray icon, window, the page's server, installing, switching to a new version, taking over from Blackbox | `main_windows.go`, `server.go`, `win_window.go`, `win_options.go`, `win_setup.go`, `win_update.go`, `win_moved.go` |
| `model` | What is recorded, one tick a second, and the version number | `model.go`, `version.go` |
| `record` | Measures the PC and adds it up into ticks. `reach.go` tries the ordinary connection beside a lost ping. Windows only, but for `agg.go` and `reach.go` | `agg.go`, `reach.go`, `win_recorder.go`, `win_etw.go`, `win_drives.go` |
| `win` | Calls into Windows | `win_api.go`, `win_reg.go` |
| `decode` | Reads what Windows and Core Temp give back. Runs anywhere, and so do its tests | `decode.go`, `heat.go` |
| `store` | Keeps ticks on disk and packed in memory, a line a minute for Tuning, and gives memory back | `store.go`, `ring.go`, `minutes.go`, `mem.go` |
| `hub` | The centre. Passes ticks on and answers the page: history per program, what stands out, archiving and marks, averages and percentiles, boards, a stretch written out as text, and which programs share a steady beat | `hub.go`, `api.go`, `apphist.go`, `insight.go`, `archive.go`, `marks.go`, `calm.go`, `boards.go`, `brief.go`, `beat.go` |
| `detect` | Finds lag and judges causes. `dropout.go` is the internet part. `judge.go` says what is normal use and no lag, and judges recorded moments again. `beat.go` finds a steady interval in a list of times | `detect.go`, `dropout.go`, `judge.go`, `beat.go` |
| `power` | Watts per program, measured or estimated | `power.go` |
| `flags`, `events` | Suspicious changes, and the Windows log in plain words | `flags.go`, `files.go`, `events.go` |
| `know` | What a program is, and names for addresses | `know.go`, `sites.go` |
| `home` | Devices at home | `net.go`, `net_judge.go`, `net_names.go` |
| `browser` | Browser extensions: what Firefox's own files say, and what the add-on reports | `browser.go`, `firefox.go` |
| `devices` | Hardware and drivers | `devices.go`, `notes.go` |
| `tune` | Tuning: the suggestions, router guides, before and after | `tune.go`, `tune_items.go`, `tune_parts.go`, `tune_router.go`, `compare.go`, `win_tune.go` |
| `update` | Finding, fetching and checking a new version | `update.go` |
| `mini` | The mini window. The recorder draws it itself, pixel by pixel, without WebView2. What it shows and how it is laid out runs anywhere, and so do those tests | `mini.go`, `draw.go`, `win_mini.go` |
| `demo` | The demo, which is also the test bench | `sim.go`, `dropouts.go` |

## The page

| File in `ui/` | What it does |
| --- | --- |
| `early.js` | Sets style and dark or light before the first paint, and turns old theme names into the nearest preset |
| `core.js` | Helpers every page uses |
| `app.js` | Start, routes and the live feed |
| `views.js` | Timeline, lanes and the other three views |
| `range.js` | The time shown: its button, the slider, the moments, and reading what is typed |
| `board.js` | The Board's arrangement, its rules, undo, and the links between panels |
| `panels.js`, `arrange.js`, `board.css` | The kinds of panel, the dragging while arranging, and how both look |
| `calm.js` | The average while Ctrl is held, and the percentile while Alt is |
| `bare.html`, `bare.js`, `bare.css` | Bare, the Board as text. A page of its own that loads none of the other files, which is where the saving comes from |
| `pages.js` | Programs, Lag, Flags, Windows log, Settings |
| `devices.js`, `homenet.js`, `tune.js` | Hardware, Devices at home, Tuning |
| `extensions.js` | Browser extensions, on the Network page |
| `names.js` | What each service in Network is, in a few plain words |
| `restyle.js`, `restyle.css` | The panel that changes the looks beside the real Board, with its Undo |
| `why.js` | From anything orange to its explanation, and the check whether that holds up |
| `start.js`, `start.css` | The welcome screen, and going to and from the mini window |
| `menu.js` | Right-click menus, keys and mouse |
| `sort.js`, `icons.js`, `looks.js` | Sorting, icons, dark or light, styles, chart colours and fonts |
| `style.css`, `themes.css`, `icons.css` | Layout, colours of each preset in dark and light, icon styles |
| `archive.js` | Archiving and marks on every page: the box on a row, the Delete key, Real problem and False alarm, Undo |
| `style.js` | Works out every colour from a kind, its hues and a strength, for the window and for the charts on it. The sliders and the presets share it |
| `update.js`, `carry.js`, `tune.css` | The line about a new version, handing over the looks kept in Edge, and the layout of Tuning |

## Where a platform plugs in

The shared code reaches the operating system through three interfaces. A version for another system implements these, plus its own collectors that feed `agg.go`.

| Interface | In | Covers |
| --- | --- | --- |
| `hub.Control` | `internal/hub/hub.go` | Autostart, opening the window, icons, applying settings, and the colours of the mini window |
| `home.IO` | `internal/home/net.go` | The home network: link, pings, address checks, names, router status |
| `tune.IO` | `internal/tune/tune.go` | Reading, switching and restoring settings, and listening for Wi-Fi networks nearby |

The `other_*.go` files are the stand-ins for systems that aren't Windows. With them the demo runs on Linux and on a Mac today.
