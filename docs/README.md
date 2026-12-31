# LookyLook documentation

LookyLook is a flight recorder for a Windows PC. It records what every program, driver and connection does each second, notices lag, and says what caused it, so you can go back to a stutter after it happened.

These pages describe version 0.7.0. The app was called Blackbox until 0.5.6.

## What it does

- **Records** processor, graphics card, memory, disk, network and power, per program, with frames, ping, temperatures and driver delays.
- **Explains lag** with a ranked cause, the evidence, and how sure it is.
- **Remembers** what is normal for each program and for this PC.
- **Watches the home network**: which devices are there, how they are doing, and where the connection is weak.
- **Watches browser extensions** in Firefox: which of them send data out, where to, and whether they do it on the pages you open.
- **Flags suspicious changes** in plain words, and never blocks anything.
- **Tunes the PC** with settings worth changing, and measures whether a change helped.
- **Stays in view** if you want, as a mini window with a few live numbers on top of everything.

## Find your way

| Section | Pages |
| --- | --- |
| [Using LookyLook](using/README.md) | [Install and run](using/install.md), [Board](using/board.md), [Mini window](using/mini-window.md), [Programs and history](using/programs.md), [Network and devices at home](using/network.md), [Lag](using/lag.md), [Hardware](using/hardware.md), [Tuning](using/tuning.md), [Flags and Windows log](using/flags-and-windows-log.md), [Settings and looks](using/settings-and-looks.md) |
| [How it decides](how-it-decides/README.md) | [Readings and sources](how-it-decides/readings.md), [Lag verdicts](how-it-decides/lag-verdicts.md), [Before and after](how-it-decides/before-and-after.md), [Privacy and safety](how-it-decides/privacy.md) |
| [Development](development/README.md) | [Architecture](development/architecture.md), [Data on disk](development/data-on-disk.md), [Local API](development/local-api.md), [Code rules](development/code-rules.md), [Build and test](development/build-and-test.md), [How to add things](development/how-to-add.md), [Limits and pitfalls](development/limits.md), [Versions and decisions](development/versions.md) |

What changed in each version, in full, is in [changes](changes).

## Words used everywhere

| Word | Meaning |
| --- | --- |
| Tick | One second of readings |
| Lane | One reading drawn along the timeline |
| Panel | One block on the Board. It can be moved, resized, removed and linked to another |
| Lag moment | A stretch in which something lagged, with its causes. `incident` in the code |
| Verdict | The most likely cause, with how sure LookyLook is |
| Usual | The range a program normally stays in, learned on this PC |
| Flag | A suspicious change, explained |
| Source | Where a reading comes from. Settings shows whether it works |
| Trial | A change that Tuning is measuring |
| Archived | Taken off the lists, still on record and still counted |
| Style | The colours of the window, in a dark and a light version. There are six kinds, each with presets and one of your own. `data-theme` in the code |
| Chart colours | The colours of the lanes, charts and readings, chosen apart from the style |

## Whose work is inside

LookyLook itself is under the GNU General Public License, version 3 or later. These parts keep their own terms, which allow being shipped with it.

- The register of hardware address makers comes from the `oui-data` package (`assets/MAKERS-LICENSE.txt`).
- Address-owner ranges come from the [ipranges](https://github.com/lord-alfred/ipranges) lists, which are in the public domain (CC0).
- The B612 typeface is by Airbus and the B612 Project Authors, under the SIL Open Font License (`assets/B612-LICENSE.txt`).

Settings, Data sources, Show licences has all of them.
