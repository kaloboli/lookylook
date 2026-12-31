[Documentation](../README.md) › [Development](README.md)

# How to add things

Most additions are one entry in one list. This page says which list, what else has to change, and what to check. Update the matching page here in the same go.

## One entry in a list

| To add | Where | Entry holds |
| --- | --- | --- |
| A program's description | `assets/programs.txt` | File names, kind, whether it can be closed (`k`, `h`, `s`, `y`), what it is |
| An address owner | `assets/owners.txt` | Name, tab, address ranges. Every name also needs a line in `ui/names.js`, and a test checks that |
| What a service in Network is | `ui/names.js` | The name as the app shows it, a \|, and what it is in a few words |
| Why LookyLook itself connects somewhere | `OWN` in `ui/names.js` | The service's name, and the reason in a few words. Only what is certain |
| A plain title for a Windows log entry | `evWords` in `events.go` | Source, id, rank 0 to 3, category, title, explanation |
| A Windows log entry that explains lag | `evCauses` in `detect.go` | Source, ids, kind, lane, text, fix, score |
| A name and fix for a driver | `driverNames` in `detect.go` | File name, plain name, what to do |
| A fix for a program that causes lag | `appFix` in `detect.go` | Part of the file name, what to do |
| A router brand | `routers` in `tune_router.go` | How it is recognised, and where its settings are |
| A lane made from an existing reading | `LANES` in `ui/views.js`, and `PRESET` if it belongs in one | Name, resource, scale, how to read and show the value |
| A ready-made board | `TEMPLATES` in `ui/board.js` | Its panels: kind, place and size on 24 columns by 24 rows, settings, and which one it follows |

## A new reading

1. Collect it in a `win_*.go` file, under the same guard as the others.
2. Add a field to `Tick` in `model.go` with a short new JSON name and `omitempty`. Never reuse an old name.
3. Fill it in `agg.go`, and in `sim.go` so that the demo shows it.
4. Report its state as a source, so that Settings can say whether it works.
5. Decide how a minute sums it up in the store, then give it a lane.
6. Check that an old recording without the field still opens.

## A new kind of lag

1. Add a rule to `rules` in `detect.go`: name, seconds to start, quiet seconds to end, condition.
2. Teach the cause finder what evidence belongs to it.
3. Add a scripted scenario and check the verdict in a test.
4. Run `TestNoFalseAlarms`. A detector that cries wolf is worse than one that misses.

## A new flag

Call `f.add(Flag{…})` in `flags.go` with a rule name, a severity from 1 to 3, a title, why it stands out, the innocent reasons, and what to do next. If it depends on what is normal here, let it learn for the first 24 hours like the others.

## A new Tuning suggestion

1. Check that it is a setting with a value, and that a number in `compare.go` can show whether it helped. If not, leave it out.
2. Read the setting in `Facts()` in `win_tune.go`. If it can't be read, say so. Don't treat it as right.
3. Add an `Item` in `tune_items.go` (Windows and BIOS) or `tune_parts.go` (a part of the PC): now, to, why, gain with its kind and source, risk, danger, undo, steps, and the metric that measures it.
4. Say in `places` in `tune_parts.go` which part it belongs to and which program or page it is in.
5. Add it to `itemNames` in `tune.go`, so that a change nobody announced is noticed.
6. If LookyLook can switch it safely, add it to `tuneSpots` in `win_tune.go`, or beside the power plan switches there, and test that Undo puts back exactly what was there.
7. If it leads into the BIOS, start with the BitLocker recovery key. A test guards this.
8. Ask what could lock somebody out, and write that under danger.

## A new thing to measure

Add a field to the minute line in `minutes.go` and a `Metric` to `allMetrics` in `compare.go`, with its unit, whether higher is better, and the minutes needed on each side.

## A new kind of panel

1. Add one entry to `TYPES` in `ui/panels.js`: its name, a line on what it shows, and the smallest size it can be read at.
2. Write `make`, which builds it once, and `draw`, which fills it. Mark it as a chart if it has to be redrawn when resized.
3. Say in `gives` what can be picked in it, and in `takes` what can filter it: a program, a service, a device or a stretch of time. A panel that takes something reads it with `given()`.
4. If it has settings, check them in `tidy`, because they come back from disk.
5. Add the kind to the list in `tools/layout.js` and run it.

## A new sign of a leaking extension

1. Add it to `judge()` in `addon/firefox/watch.js`, with a short name for `what`.
2. Add the words for it to `describe()` in `internal/browser/browser.go` and to `popup.js` in the add-on. Both have the same sentences.
3. Add one extension that does it and one that only looks like it to `tools/addon.js`, and run it. Update checks, lists and sync must stay quiet.

## A new page

1. Add its link to `ui/index.html`, and its name and function to `route()` in `ui/app.js`.
2. Build it with the shared helpers for tables, amounts, icons and right-click menus.
3. Add an address in `server.go` if it needs data of its own.
4. Give it the three-part review from [Code rules](code-rules.md).

## A new style preset

1. Add its key, name, one or two hues and strength to `PRESETS` in `ui/style.js`. Hues in the orange band are moved out of it.
2. Run `node tools/palettes.js`, which writes the dark and the light colours into `ui/themes.css`. Never edit those by hand.
3. Run `node tools/themes.js`, which checks contrast, and that every set of chart colours stays readable on it and apart from lag.

A new kind also goes into `KINDS` in the same file. What only that kind has, such as the sheen of metal, hangs on the `data-kind` attribute.

## A new set of chart colours

1. Add its key, name, hues and strength to `CHARTS` in `ui/style.js`. Vivid, pastel and muted take seven hues in the order of `LANE`, two-tone and gradient two, monochrome one.
2. Run `node tools/themes.js`, which tries it on every style, dark and light.
3. If you changed one of the two Spectrum sets, also run `node tools/palettes.js`. Those are what a style picks by itself, and they are written into `ui/themes.css`.

A new kind also goes into `HUES`, and `shades()` and `bars()` say how it is made and how far apart its colours must be.

## Archiving for another list

1. Give the thing a stable id and an `arch` field that is stored with it.
2. Add its kind to `Archive()` in `archive.go`, and decide whether it comes back when it happens again.
3. In the page, add it to `shelves` in `ui/archive.js`, call `tuck()` on each row, and put `archItem()` in its right-click menu.
4. For Real problem and False alarm, add its kind to `Mark()` in `marks.go` too, and put `judgeItems()` in the same menu.

## A new platform

Write the three interfaces listed under [Architecture](architecture.md) and a set of collectors, in files of their own beside `win_*.go`. Start from the `other_*.go` files. A reading the system doesn't offer stays empty and is reported as a source that isn't available.
