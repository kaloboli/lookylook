[Documentation](../README.md) › [Using LookyLook](README.md)

# Lag

LookyLook notices lag by itself, writes down the moment, and names the most likely cause with how sure it is. Orange means lag everywhere in the app and nothing else.

## What counts as lag

| Kind | In plain words |
| --- | --- |
| Stutter | The game in front skipped frames |
| Freeze | The whole PC stood still for at least 0.2 seconds |
| Hang | A window stopped responding |
| Processor, memory, graphics memory or disk full | One of them ran out of room or could not keep up. A full processor, disk or graphics memory counts only if something stuttered or froze with it |
| Heat | The graphics card or processor slowed down because it was too hot |
| Internet | The connection dropped or lost data, or it answered slowly while a game was in front |
| Hard restart | The PC went off without shutting down |

The exact limits are on the [Lag verdicts](../how-it-decides/lag-verdicts.md) page, under How it decides.

## A lag moment

Click anything orange on a chart, a marker or a line on the Lag page. The side panel then gives one answer, with a small picture of why:

1. **How sure it is:** The recording agrees, Not certain, Looks like a false alarm, or Normal use.
2. **The answer** in one line.
3. **Bars** on one clock: when it went wrong, when the blamed program was really busy, what else stayed online, and when the same thing happened before.
4. **False alarm, dismiss it**, or **It was real**. A dismissed moment is no longer orange and no longer counts. There is an Undo, and a way to dismiss the others like it.
5. **What to do** about it, one click away.
6. **Details:** the numbers from before, during and now, the frames of a game, the causes with their evidence, and the other times.

Meanwhile the rest of the Board fades a little and shows that second too, so you see what every program was doing.

## The Lag page

Repeat offenders of this week come first, then every moment, grouped by day. A cause that struck several times in one day is one line, and a click opens each one. You can search for a cause or program, and sorting by any column other than time turns the grouping off.

A repeat offender is a cause that came back within the week, is at least likely, and has something you can do about it. A hardware or driver fault that Windows logged counts the first time. A game is never one, since playing it is what the PC is there for.

## Trouble on a steady beat

Trouble that returns on a steady interval usually has a timer behind it. When a stutter, a slow or lost ping, or a driver delay keeps coming back like that while you play, the Lag page says so at the top: every how many seconds, how often, and which programs were busy at the same moments. A click shows the last dozen on the timeline. If no program kept that interval, it says that too.

It takes at least six times over two minutes, so once in a while is never called a beat. Archiving works as it does for moments, and the same beat on another day is new. They stay on record for a week.

## Normal use

A PC that works hard is a PC being used. A moment that nobody could feel, or that nobody can do anything about, is under **Normal use** at the top of the Lag page, with the reason, such as a busy processor while nothing stuttered, a game that hitched because you switched windows, or a short hitch that nothing on the PC explains. It isn't orange, isn't counted, and isn't held against any program. If you did notice something, open it and press **It was real**, and it is lag again. What is set aside, and when, is on the [Lag verdicts](../how-it-decides/lag-verdicts.md) page.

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
