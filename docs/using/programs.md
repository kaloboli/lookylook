[Documentation](../README.md) › [Using LookyLook](README.md)

# Programs and history

The Programs page answers who used what over days, and every program has its own history page. The history is what lets LookyLook say that something is unusual, not only high.

## The six resources

Every program is measured on the same six, and within a style each has the same colour on every page: processor, graphics card, memory, disk, network and power. Power per program is an estimate, shared out from the watts of the whole PC.

## Programs page

Pick a resource, then the time: the same button as on [the Board](board.md#the-time-shown), so yesterday evening works as well as the last 30 days. A stretch under a day is shown by the hour once it's more than 8 days old. The page shows a stacked chart, each program against its usual, and for power the energy used and what it cost, if you filled in an electricity price in Settings.

## Program card

Clicking a program on the Board opens a card with:

- what it is, in plain words, and why it is running
- whether you need it: Windows needs it, it belongs to another program, it is safe to close, or it is yours to decide
- who made it, its file, version and Windows services
- its usual use, its week, and when it was first seen
- anything that stands out, from the list below

The descriptions of common programs come from `assets/programs.txt`. Anything else is described from its own file and worded as a guess.

## History page

Each program has its six resources on one timeline with the usual range behind them, a heat map of its busy hours in the week, its services, and the lag it was involved in. **What moves with it** lists resources and programs that reliably jump together, such as Defender starting to work after each Steam download. A match is shown only when luck is very unlikely, and it stays a hint, not proof.

## What stands out

| Finding | When it is shown |
| --- | --- |
| Busier than usual | At least twice its usual, after an hour of learning |
| Memory keeps growing | A steady climb that looks like a leak |
| Behind recent lag | It was named as the cause of lag moments |
| Stops responding | Its window hung |
| Keeps restarting | 5 or more starts in 10 minutes |
| Not signed | Nobody vouches for the file. Microsoft Store apps don't count, because Windows checks their whole package, and neither does LookyLook itself |
| New here | First seen a short while ago |
| Idle but large | 700 MB or more, unused for 45 minutes |
| Busy in the background | 2.5% of the processor or more while out of sight |
| Heavy on the network | 3 GB or more in 24 hours |
| Writes a lot | 25 GB or more written in 24 hours |
| Uses power | 0.5 kWh or more in a week |

## Archive a finding, or say what it was

Findings are listed at the top of the Programs page. Rest the pointer on one, or right-click it, to use these three. They are on the program card too.

| Choice | What it does | When the finding returns |
| --- | --- | --- |
| Real problem | Moves it to the top and says so on the row | It stays listed for as long as it is so |
| False alarm | Archives it and keeps it quiet | When it gets twice as bad. Not signed returns if the file changes, New here doesn't return |
| Archive | Takes it off the list | With the next lag moment or hang, when the file changes, or a day later if a reading is still so. New here doesn't return |

Pressing the same mark again takes it off, and each step has an Undo. **Archived** under the list shows what was put away, and **Archive all** clears it.
