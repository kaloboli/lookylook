[Documentation](../README.md) › [Development](README.md)

# Local API

The page talks to the recorder over a small HTTP API on `127.0.0.1:47811` (then 47812, 47813, or any free port). It is made for the page, not for other programs, and may change with any version. The code is in `internal/app/server.go`.

## Getting in

1. The recorder opens `/in?k=<one-time key>`. The key works once and for 2 minutes.
2. That sets a strict cookie, which every other request needs.
3. Every `POST` also needs the header `X-LookyLook: 1`. Bodies are limited to 256 KB.

Only `/ping` and `/version` answer without a cookie. A newer LookyLook uses them to find an older one, and an update uses them to see whether the new version came up.

The Firefox add-on posts to `/addon` with a key of its own instead of the cookie, up to 512 KB at a time. Until somebody presses Allow, the answer is 202 and nothing is kept. Requests from web pages are refused.

## Reading

| Address | Answers with |
| --- | --- |
| `/api/boot` | Everything the page needs to start |
| `/api/stream` | The live feed, as server-sent events: `tick`, `app`, `incident`, `beat`, `drop`, `flag`, `event`, `source`, `devices`, `net` |
| `/api/range`, `/api/at`, `/api/span` | The timeline for a stretch, one second in full, and the programs over a stretch |
| `/api/calm` | Every program and its connections as an average over a stretch, or as a percentile with p |
| `/api/who` | Who used a resource, over days |
| `/api/score` | The By program view |
| `/api/program`, `/api/hours` | One program's history, and its busy hours |
| `/api/about`, `/api/insights` | The program card, and what stands out |
| `/api/incident` | The frames of one lag moment |
| `/api/devices` | Hardware |
| `/api/net` | Devices at home |
| `/api/browser` | Browser extensions, and whether the add-on is connected |
| `/api/tune` | Suggestions, changes and results |
| `/api/fonts` | Fonts on this PC |
| `/api/brief` | A stretch written out as text, for Copy the recording as text. Takes from and to, at most 40 days apart |
| `/api/report` | The text behind Copy report |
| `/icon/<id>.png` | A program's icon |
| `/api/lags` | Every lag moment on record, the oldest from their files, for the Lag page |
| `/api/licences` | The licences of LookyLook and of what is inside it |
| `/chosen.js` | The looks taken over from Edge, as a script that runs before anything is drawn |

## Changing

| Address | Does |
| --- | --- |
| `/open` | Brings up the window |
| `/api/settings`, `/api/autostart` | Saves settings, turns Start with Windows on or off |
| `/api/mode` | Chooses between the whole window (full) and the mini one (mini), and whether to ask at every start. /api/settings leaves both alone, so a page with old settings can't undo the choice |
| `/api/dress` | Gives the mini window the colours that the page shows |
| `/api/flag`, `/api/vote` | Marks a flag as known, stores yes or no on a verdict |
| `/api/devices/check` | Looks for newer drivers |
| `/api/net` | Everything on Devices at home: look, rename, known, tell, forget, wipe |
| `/api/tune` | Everything in Tuning, with `air` for looking at the Wi-Fi networks nearby: `begin`, `switch`, `own`, `done`, `undo`, `keep`, `forget`, `hide`, `show`, `router`, `look` |
| `/api/open` | Opens a listed Windows page, file place or link |
| `/api/archive` | Archives a list of lag moments, beats, flags, log entries or findings, or puts them back. Open pages hear of it through an arch event on the stream |
| `/api/mark` | Marks findings, flags or log entries: 1 a real problem, -1 a false alarm, 0 neither. Open pages hear of it through a mark event on the stream |
| `/api/update` | Looks for a new version (check) or installs it (install). Open pages hear of it through an update event on the stream |
| `/api/looks` | Takes the looks from Edge, once |
| `/api/boards` | Keeps the arrangement of all boards, up to 128 KB. The page gets it back with `/api/boot` and checks it itself |
| `/api/browser` | allow lets the add-on in, forget disconnects it, known silences one extension for one destination |
