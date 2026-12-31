[Documentation](../README.md) › [Development](README.md)

# Data on disk

Everything LookyLook remembers is in `%LOCALAPPDATA%\LookyLook`, as plain JSON files that any version must still be able to open. There is no database. A folder called `Blackbox` from an older version is renamed once.

> Never rename a JSON field that is on disk. The short names in `model.go` (`Tick`, `AppS`, `ConnS`) are in every recording ever made. Adding a new field is safe.

Since 0.6.0 a second can hold `kt`, a list of drives with name and degrees, and since 0.6.1 `om`, the MB that the recorder itself uses. Since 0.7.2 a line in `min/` and `hour/` can hold `u`, the bytes in and out for each address without a name, up to 20 addresses for each program. Older versions skip all three.

## Recordings

| Path | Holds | Kept |
| --- | --- | --- |
| `raw/YYYYMMDD/HHMM.jsonl` | Every second, in blocks of 5 minutes (UTC). Closed blocks are compressed to `.jsonl.gz` | 7 days, or the choice in Settings |
| `roll/YYYYMMDD.jsonl` | A line a minute for the whole PC | 30 days, or longer if seconds are kept longer |
| `min/` | A line a minute for each program | 8 days |
| `hour/` | A line an hour for each program | 120 days |
| `tune/YYYYMMDD.jsonl` | The numbers Tuning compares, a line a minute | 45 days. Days from before a change stay longer, until you keep, undo or forget it |
| `inc/<id>.json` | The frames around a lag moment | With its moment |
| `icons/<id>.png` | Program icons | Until the folder is deleted |
| `lag/<time>.jsonl.gz` | The oldest lag moments, 500 to a file, without their frames. A thousand take about 100 KB. Since 1.5.1 | Never deleted. The Lag page reads back the newest 5,000 or so |

## Single files

| File | Holds |
| --- | --- |
| `settings.json` | Choices made in Settings, apart from the looks. Bare is here too, because the window has to know it before it opens. Since 0.7.0 it also has `mode` (full, mini, or empty until you have chosen) and `ask` (choose at every start) |
| `apps.json` | Every program seen, with what is known about it |
| `incidents.json` | Lag moments, the yes or no given to each, whether it is archived, and since 0.6.7 why it was set aside as normal use (`aside`). Past 3,000 the oldest 500 move to lag/ |
| `flags.json`, `baseline.json` | Warnings, when each was archived and how it was marked, and what is normal on this PC |
| `habits.json`, `links.json` | Usual ranges and busy hours, and what moves together |
| `signatures.json` | Results of signature checks |
| `devices.json` | Hardware and drivers |
| `net.json` | Devices at home, per network |
| `tune.json` | Changes being measured, results, and how each setting was |
| `session.key` | The page's session |
| `lookylook.log` | What the program noted about itself. It starts afresh at 1 MB and keeps one older file |
| `archived.json` | Which Windows log entries are archived, and up to when. Since 1.5.1 |
| `window/` | The window's place and colour, and the storage of the page in it. Since 0.5.6 |
| `looks.json` | The looks that Edge had kept, handed over once to the new window. Since 0.5.6 |
| `update-failed.txt` | Why the last update went back. Read once and deleted |
| `boards.json` | Every board with its panels, links and settings, and the last 20 removed panels. Since 0.6.0 |
| `browser.json` | What the Firefox add-on reported, up to 400 pairs of extension and destination, and a fingerprint of its key. Since 0.6.1 |
| `mini.json` | How the mini window is set up: rows switched off, graphs, size, background, whether clicks go through, its place, and the colours the page gave it. Since 0.7.0 |
| `beats.json` | Trouble that came back on a steady interval, up to 40 stretches of the past week. Since 0.7.2 |
| `findings.json` | Which findings on Programs are archived or marked, and how things stood then. Up to 1,000. Since 0.6.2 |
| `logmarks.json` | Which Windows log entries are marked as a real problem or a false alarm. Since 0.6.2 |

Versions up to 0.6.6 also kept `claude.key`, `asked.json` and a `claude/` folder. The key is deleted at the first start of a newer version. The other two are no longer read or written, and stay until you delete them.

The chosen style, chart colours, dark or light, lanes and table sorting are kept in the page's own storage, which is inside `window/`. An Edge window has a separate one.

## The size limit

The folder stays under the limit in Settings, 1 GB by default. It is checked every hour, and the oldest seconds go first. The last two hours of seconds always stay.

## In memory

The last quarter of an hour is kept packed in 16 packs of 60 seconds (`ring.go`). Anything older is read from disk a second at a time. After a large question the memory is given back within about half a minute (`mem.go`).

## Which file answers a question

| Stretch asked for | Source |
| --- | --- |
| Board, up to 2 hours | Seconds |
| Board, longer | Minutes in `roll` |
| Program history up to 40 minutes | Seconds |
| Program history up to 26 hours | `min` |
| Program history, longer | `hour` |
