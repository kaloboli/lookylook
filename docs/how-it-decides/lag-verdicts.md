[Documentation](../README.md) › [How it decides](README.md)

# Lag verdicts

The detector rests on one idea: lag is always something waiting in a queue. It notices the wait, looks at every queue in that same moment, and ranks which one was backed up and by whom. Then it asks whether anyone could feel it. The code is in `detect.go`, for the internet in `dropout.go`, and for that last question in `judge.go`.

## When a moment begins and ends

| Kind | Condition | Seconds in a row to start | Quiet seconds to end |
| --- | --- | --- | --- |
| `stutter` | At least one hitch in the game in front | 1 | 3 |
| `freeze` | Nothing could run for 200 ms or more | 1 | 3 |
| `hang` | The window in front stopped responding | 1 | 2 |
| `heat` | Graphics card slowed by heat at 80 °C or more, or processor at 95 °C or more | 5 | 10 |
| `vram` | Graphics memory 97% full or more | 6 | 10 |
| `mem` | Memory, in use or promised, 94% full or more | 4 | 10 |
| `cpu` | Processor at 92% or more | 4 | 4 |
| `disk` | A request of 400 ms or more, or 95% busy with requests of 80 ms or more | 3 | 4 |

Internet trouble and hard restarts have rules of their own. A hard restart is recognised from the Windows log (Kernel-Power 41, EventLog 6008) and explained from the last recorded seconds.

What you can feel (stutter, freeze, hang) outranks a resource that is merely full. The same thing again within 30 seconds joins the earlier moment.

## Finding the cause

For each moment the detector compares the seconds around it with how things were before. It considers:

- Windows log entries within 8 seconds
- driver delays, by driver name
- a program that jumped in processor, disk or graphics use
- one core at its limit
- the processor slowing itself down
- a slow or failing drive, or a game that is loading
- memory, graphics memory and heat

Up to four causes are kept, each with its evidence.

| Shown as | Score |
| --- | --- |
| Strong match | 0.78 or more |
| Likely | 0.55 or more |
| Best guess | Below that |

If nothing fits, the verdict says that no cause was found.

A program that jumped in processor use stays a best guess, with 0.33 at most, unless the processor reached 90% in its busiest quarter of a second. Below that, nobody had to wait for it. When only Windows itself wrote to the disk, the cause is a slow drive, not Windows.

To be blamed at all, a program has to take 15 points more of the processor than its usual share, or 20 points more of a graphics card that is at least 90% busy. Windows' own drawing is never blamed for the graphics card.

Heat in the graphics card is named only when three things agree: NVIDIA's flag for it for 3 seconds in a row, a card at 80 °C or more, and a clock at least 5% below its usual one, where that is known.

## Which part of the internet failed

Losses less than 60 seconds apart are one event. While something gets lost, LookyLook also pings a second address (9.9.9.9) and the first box past the router, and tries an ordinary secure connection to both internet addresses.

| Verdict | What it takes |
| --- | --- |
| The link to your router | At least 4% of router pings lost over the whole event, or a middle answer over 25 ms, and that explains at least half of what was lost further on |
| Beyond your router, strong match | The second address was silent too |
| Your line or further on | Told apart by the first box past the router, if it answers |
| The line was full | A program on this PC, or someone at home, was filling it. A program is blamed only if the connection was busy for at least half of the bad seconds |
| Nothing to report | Only pings to the first address got lost, or programs went on receiving data. See below |

### Lost pings or a real outage

A lost ping shows that nobody answered a ping, not that the internet is gone. Two other signs decide.

| Sign | How it is read |
| --- | --- |
| An ordinary secure connection | Tried in the same second, to 1.1.1.1 (or the address you chose) and 9.9.9.9. The far end has to answer. A connection that only opens doesn't count, because a VPN or virus scanner on the PC can open one while the line is dead |
| Data your programs receive | It has to come from outside the home network, in at least a quarter of the bad seconds. In an event of fewer than 8 bad seconds, it takes 60%. This sign is used when at least 80% of the pings got lost |

**When pings keep going unanswered:** if at least 10 of the last 30 were lost and the connection worked for at least half of those, LookyLook asks every 5 seconds instead of every second, for half an hour. The time of the ordinary connection stands in for the ping. If that connection fails too, it asks every second again at once.

**What it is called:** “Internet dropped out” takes at least 95% of the pings lost, and “Nothing came back” is said only when nothing did. Less than that is an unstable connection.

A moment on record that turns out to be no outage is renamed and archived, never deleted.

## What is set aside as normal use

These moments stay on record with their reason, but aren't orange, counted or held against anyone.

| Moment | Set aside when |
| --- | --- |
| Full processor, disk or graphics memory | Nothing stuttered, froze or hung with it |
| Stutter of a game | The game itself was loading |
| Stutter of a game around a switch of windows | Every hitch came between 2 seconds before and 10 seconds after you switched to or from the game, and none lasted 3 seconds |
| A game that stops responding around a switch | It lasted 15 seconds at most |
| Hitches that nothing on the PC explains | No cause was found, or only one full core. They still count if one lasts a second or more, or if they add up to 2 seconds and at least 5% of the moment |
| Heat | The three signs of heat didn't agree |
| Stutter of another program | It is known as something other than a game, the pause was 3 seconds or longer, or it hadn't drawn at 20 frames a second or more without a gap for the 10 seconds before, using 30% of the graphics card on average. Browsers and editors draw only when something changes |
| Slow pings | No game was in front for at least a quarter of the bad seconds, and fewer than 2 pings got lost |
| A program using the connection | No game was in front for that long, and less than half of the pings got lost |

A hardware, drive or graphics driver fault that Windows logged is never set aside.

When the rules improve, moments on record are judged again after the update, from their seconds if those are still there. One you rated keeps its verdict. None are deleted.

## What counts as a steady beat

Only seconds with a game in front are looked at, over the last two hours at most.

| Step | Rule |
| --- | --- |
| What can be on a beat | A hitch, or a freeze of 200 ms or more. A driver delay of 4 ms or more. A lost ping, or one of more than twice the usual and 30 ms above it |
| Interval | Between 4 seconds and 10 minutes, with a second to spare each time, and more for intervals above a minute |
| How often | At least 6 times, over at least 2 minutes, and at least 80% of the times it was due |
| Strays | At most a quarter of all such trouble in that stretch may fall outside the beat |
| Chance | Trouble at random moments must have less than 1 in a billion to fit as well |
| Constant trouble | If it goes on for more than 40% of the time, what comes back is only the pause in it, and it's no beat |
| A program shares it | It was busy at 75% or more of the moments, and at 25% or fewer of the moments halfway between them |

A program that shares a beat isn't proven to cause it, which is why the advice is to close it and see. LookyLook has timers of its own and can be named like any other program. It looks up the network settings every 20 seconds, so for pings on that interval it says that it may be the cause itself.

## Does it hold up?

Opening a moment compares the verdict with the rest of the recording. This happens in the page, and the stored verdict stays as it was.

| What it finds | What it says |
| --- | --- |
| At least 80% of the pings lost over 20 seconds or more, while a program kept receiving from outside the home network for at least 60% of that time | Looks like a false alarm: your internet kept working |
| The blamed program was busy for less than a fifth of a moment longer than a minute | It is no longer named, and the next cause takes its place |
| The reading behind the cause rose by more than half, or a percentage went up by more than 10 points to at least 95%. For the internet: at least 80% of the pings lost and no program kept receiving, or the blamed program was busy for at least half of the moment | The recording agrees |
| None of these, or a cause that was only a best guess | Not certain |

## Your yes or no

The answer, **It was real** or **False alarm, dismiss it**, is stored with the moment. A false alarm is no longer drawn in orange or counted. It does not change the rules by itself. It is there to show which rule needs work.

Your answer goes first. **It was real** on a moment under Normal use turns it back into lag.

## How it is tested

Scripted lag is replayed through the detector and every verdict is checked, together with long quiet stretches that must raise no alarm. None of it replaces real hardware.
