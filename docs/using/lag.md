[Documentation](../README.md) › [Using LookyLook](README.md)

# Lag

LookyLook notices lag by itself, writes down the moment, and names the most likely cause with how sure it is. Orange means lag everywhere in the app and nothing else.

## What counts as lag

| Kind | In plain words |
| --- | --- |
| Stutter | The game in front skipped frames |
| Freeze | The whole PC stood still for at least 0.2 seconds |
| Hang | A window stopped responding |
| Processor, memory, graphics memory or disk full | One of them ran out of room or could not keep up |
| Heat | The graphics card or processor slowed down because it was too hot |
| Internet | The connection dropped, lost data or answered slowly |
| Hard restart | The PC went off without shutting down |

The exact limits are on the [Lag verdicts](../how-it-decides/lag-verdicts.md) page, under How it decides.

## A lag moment

Opening one turns the side panel into a case file:

1. **What to do** about it, first.
2. **The frames** of the game around that second, if there was a game.
3. **The causes**, up to four, ranked, each marked strong, likely or a best guess, with the evidence behind it.
4. **Does this match what you noticed?** Your yes or no is kept with the moment.
5. **Same cause**, the other times it happened.

Meanwhile the rest of the Board shows that second too, so you see what every program was doing.

## The Lag page

Repeat offenders of this week come first, then every moment, grouped by day. A cause that struck several times in one day is one line, and a click opens each one. You can search for a cause or program, and sorting by any column other than time turns the grouping off. What to do about a cause is in its moments.

## Archiving

Archiving takes a moment off the list without taking it off the record.

- **One row:** rest the pointer on it and press the box at its end, press Delete, or right-click it.
- **Many:** Archive this day, or Archive all, which takes everything the list shows. A search narrows it first.
- **Back again:** press Undo right away, or open **Archived** at the top of the page and put it back.

An archived moment stays archived, and the next one like it is a new moment. Archived ones still count for repeat offenders and for Tuning. A repeat offender leaves the list only when all of its moments are archived.

## Internet trouble

A connection that comes and goes is one event until it has been quiet for a minute, with how long it lasted and the share of pings lost. The verdict separates your link to the router, your provider's line, and someone at home or a program filling the connection.

A lost ping alone is not an outage. Routers, providers and VPNs sometimes drop pings while everything else works. So LookyLook also tries an ordinary secure connection, and looks at whether your programs still receive data. If your internet works, nothing is reported.

Versions before 0.6.4 did call some of these outages. The ones still on record are now named **Pings went unanswered** and are under **Archived**. They no longer count as lag, and nothing was deleted.

## How far to trust it

A verdict is the best match for what was happening at that second, not proof. When nothing fits, LookyLook says that it found no cause.
