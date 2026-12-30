[Documentation](../README.md) › [How it decides](README.md)

# Before and after

Tuning calls a change better or worse only when the difference is larger than the usual ups and downs of this PC. A good evening by chance does not count, and when it can't tell, it says so. The code is in `minutes.go` and `compare.go`.

## What is compared

- **Since:** everything after the change.
- **Before:** up to 14 days before it, but not past your previous change to the same part of the PC. Otherwise two changes would be measured as one.
- **Same game only**, for anything about frames.

## What is measured

| Key | Measures | Minutes needed on each side |
| --- | --- | --- |
| `fps` | Frames a second | 30 |
| `slow` | Slowest frame each second | 30 |
| `hitch` | Hitches in an hour of play | 60 |
| `busy` | Ping while the line is busy | 4 |
| `quiet` | Ping while the line is quiet | 60 |
| `loss` | Minutes with a lost internet ping, per hour | 120 |
| `router` | Ping to the router | 60 |
| `rloss` | Minutes with a lost router ping, per hour | 120 |
| `rspike` | Minutes in which the router took over 20 ms, per hour | 120 |
| `disk` | Slowest disk request each second | 60 |
| `driver` | Longest driver hold-up each minute | 60 |
| `stall` | Seconds the whole PC stood still, per hour | 240 |
| `watts` | Power of processor and graphics card | 30 |
| `fpw` | Frames a second for each 100 W | 30 |

A change begun before 1.5.5 for a recurring lag cause is still measured by how often that same cause comes back.

## The method

1. Minutes are joined into blocks of 5, or 2 for the busy line, because one minute resembles the next and would otherwise count as more evidence than it is.
2. Averages are compared on a logarithmic scale with a 95% range (Student's t), widened for whatever resemblance remains between blocks.
3. Things that are counted, such as hitches and lost pings, are compared as rates, with the counts halved to stay careful.

| Result | When |
| --- | --- |
| None or early | Not enough minutes yet |
| Better or worse | The whole range lies on one side of no change |
| Same | The range sits inside ±3% for averages, or ±20% for rates |
| Unclear | Enough minutes, but the range is too wide to say |

## Life of a change

1. **Begin:** you press Do it for me, say you did it yourself, or LookyLook sees that a setting changed.
2. **Waiting:** some changes count only after a restart, or after you have done them.
3. **Measuring:** the result updates as minutes come in.
4. **Keep or undo:** either one closes it. Kept results stay under Measured before.

Settings are read 20 seconds after start and then every hour. That is how a change made in the BIOS or in Windows is noticed.

The numbers from before a change are kept for as long as it's being measured. Once you keep, undo or forget it, those older than 45 days are deleted. The result of a change you keep or undo stays.
