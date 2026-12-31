[Documentation](../README.md) › [Using LookyLook](README.md)

# Board

The Board is the page for a second screen: one timeline of everything, with the programs, lag, network and warnings of that same moment around it. Click any second and the whole page goes back to it. You decide which panels it has and where they are.

## What is on it

This is the standard board, which a new installation starts with.

| Part | Shows |
| --- | --- |
| Headline | One sentence on how the PC is doing, or on the moment you went back to. The taskbar shows it too. When it names lag, dismiss it with its cross, and it stays away until something new happens |
| Timeline | Up to 17 readings, called lanes, on one clock |
| Programs | Each program's use of the six resources, grouped as Your programs, Helpers in the background and Windows itself |
| Lag | The latest moments, or the repeat offenders |
| Network | Which program is talking to which service |
| Flags and Windows log | What needs a look, and what Windows wrote down |
| Last 24 hours | A strip of the whole day. Click it to jump there |

The menu with all pages floats at the bottom of the window, in the middle.

Quiet Windows programs are folded into one row, The small parts.

The Lag panel and the Flags and Windows log panel each have **Archive all**, which clears the list without losing anything. An archived lag moment loses its marker on the timeline, but stays in the Last 24 hours strip and on the Dial.

The version is under the name at the top. The number called LookyLook uses counts the recorder and the window together and says how much of it is the recorder. Closing the window gives its part back.

## Arrange it

Press A, or the Arrange button beside the clock. The window has to be wider than 1400 pixels. In a narrower one the panels sit under each other.

| Do this | To |
| --- | --- |
| Drag a panel onto the middle of another | Swap the two |
| Drag it near a side of another | Take that half |
| Drag it into a gap, or below the last row | Fill the gap, or get a row of its own |
| Drag a border | Resize. Everything on that border moves along, so rows stay level. Hold Shift to move only this one |
| Drag the dot on a panel's side to another panel | Link them |
| Arrow keys, Shift and arrows, Delete | Move, resize or remove the panel you're on |
| Ctrl Z | Undo |
| Press **Back to standard** | Put the five standard panels back where they started |
| Press **Done**, A or Esc | Stop arranging |

Before you let go, the Board shows where the panel will land. A removed panel can be put back from **Add a panel**, with the settings it had.

A Board with up to half a screen of extra rows is drawn a little lower, so that it still fits the window. It scrolls when that would make a panel too low to read, or when it has more rows than that.

### Panels to choose from

| Panel | Shows | Can pass on | Can follow |
| --- | --- | --- | --- |
| Timeline | Every reading on one clock. Once on a board | A stretch of time | Nothing |
| Programs | Who is using what | A program | A program or a service |
| Lag | The latest lag, and what keeps causing it | A program or a stretch of time | A program |
| Network | Who is using the internet, and for what | A program or a service | A program, a service or a device |
| Flags and Windows log | What is suspicious or broken | A program | A program |
| One reading | Any single lane, large | Nothing | A stretch of time, and a program where the reading has one |
| One program | Everything one program uses | Nothing | A program or a stretch of time |
| Temperatures | Processor, graphics card and every drive, with the highest in view | Nothing | A stretch of time |
| Devices at home | What is on the home network, and whether it is fine | A device | Nothing |
| Running comparison | The setting that Tuning is measuring now | Nothing | Nothing |

All but the timeline can be there more than once, each with its own settings.

### Links

A panel that follows another shows only what you pick there. Pick a browser in Network, and the panel that follows it shows what that browser uses. Links only filter, and nothing changes on the PC. Click the name in the panel's heading, or press Esc, to see everything again.

### Several boards

**New board** starts from a copy or from a ready-made one: Standard, Gaming or Network. B goes to the next board. There can be 12. They are kept with the recordings, so they survive restarts and updates.

## Four ways to see the same recording

| Key | View | Good for |
| --- | --- | --- |
| 1 | Timeline | Every reading on one clock |
| 2 | By program | Each program's six resources over time |
| 3 | Who uses what | Programs flowing into the resources they draw on |
| 4 | Dial | The whole PC at a glance, with its usual range and the last hour around it |

### The time shown

The button at the top right of the timeline says which time you're looking at, with a green dot while it's live. The arrows beside it go back and forward by the same length, and whole days stay whole days. Click it, or press R, for the rest:

- **A slider**, from a minute to 30 days. It ends where your recording does.
- **Moments:** today, yesterday, since the PC came on, the last game and the last lag. Each shows only when there is one in the recording. The game and the start of the PC are looked for in the last 24 hours.
- **Typing it:** `45 min`, `yesterday`, `mon 20:00 to 23:00`, `12 dec`, `since 14:00`. A single time, such as `20:14`, shows the ten minutes around it. What you typed stays on the list, up to three, and a right-click takes it off.

The wheel over the button makes the time longer or shorter. LookyLook remembers the length you chose. Who uses what and Dial show one second, so they have no button.

On the Dial, each of the six readings sits inside its own slice. Point at a slice, and the middle shows its usual range. In a very low panel the readings stand beside the Dial, with their usual range under them.

## Lanes

| Group | Lanes |
| --- | --- |
| Games | Frames, Graphics card, Graphics memory |
| Processor | Processor, Processor speed |
| Memory and disk | Memory, Memory reloads, Disk, Disk speed, Disk wait |
| Internet | Network, Ping |
| Power and heat | Power, Processor power, Graphics power, Temperature |
| Freezes | Driver delays |

The temperature of the processor and the graphics card stands in brackets after the lane's name. Without a reading there are no brackets.

The Network lane also shows the internet ping, as a line over the download with a scale of its own. A lost ping is a thin orange mark along the lane's top edge, so even a long run of them never hides the lines. Connection trouble tints only this lane, or the Ping lane if you show it. Other lag is marked across all lanes.

Frames, Temperature, Driver delays and Ping are recorded but not shown at first. Switch them on under **Choose lanes**. The Temperature lane has three lines, in the colours of their parts: the graphics card, the processor and the hottest drive. The Ping lane also shows the ping to your router.

Click a coloured lane to split it by program. Right-click a lane to move it, hide it or choose others. Five presets set them all at once:

| Preset | Lanes, in order |
| --- | --- |
| Everyday (default) | Processor, Graphics card, Processor power, Graphics power, Disk, Network, Memory |
| Gaming | Frames, Graphics card, Graphics memory, Processor, Temperature, Power, Ping, Driver delays |
| Power and heat | Processor power, Graphics power, Temperature, Processor, Processor speed, Graphics card, Frames |
| Network | Network, Ping, Disk, Processor |
| Finding a freeze | Driver delays, Frames, Disk wait, Disk, Memory reloads, Memory, Processor, Graphics card |

## Averages and percentiles

A single second jumps about. Hold a key and the whole Board shows something steadier: all four views, the programs, the network and your own panels. Let go and it is back to normal.

| Hold | Every value becomes | On the timeline |
| --- | --- | --- |
| Ctrl | The average of the 30 seconds before it, also when you've gone back in time | Smoother lines |
| Alt | The level it was at or better for 95% of the stretch shown (p95) | One line across, with the readings faint behind it |

While a key is held, the changed numbers take the colour of their reading, and the large ones get a tint behind them. A label at the bottom says which view it is.

- Bad seconds don't hide in a percentile the way they do in an average.
- For frame rate and clock speed the low end is the bad one, so p95 is the level they stayed above.
- A lost ping counts as worse than any slow one.
- Past two hours, the lines and the percentile go by minutes. A minute counts with its average for load, and with its worst second for ping and temperature.

Both numbers can be changed in Settings, under Mouse and keyboard. Ctrl C and Alt Tab work as always, Ctrl with the wheel zooms the timeline, and the keys do nothing while you arrange the Board.

## The Board in Bare

With Bare on, the Board is one page of plain text, and most of what this page describes doesn't apply to it. There are no charts to zoom, no panels to move, and no averages or percentiles with Ctrl and Alt. It shows each reading with its last five minutes, the latest lag, flags and Windows log entries, the 30 heaviest programs, and who is using the network. Recording goes on as before. The switch is on the [Settings and looks](settings-and-looks.md) page.

## Mouse

| Do this | To |
| --- | --- |
| Click the timeline | Go back to that second |
| Drag across it | Select a stretch, then zoom to it, see why there is orange in it, or right-click it to copy it as text |
| Main wheel | Zoom where the pointer is. When the Board is taller than the window, it scrolls instead |
| Ctrl and the wheel | Always zoom the timeline |
| Thumb wheel, or Shift and the wheel | Move back and forward in time |
| Side buttons | Back and forward through where you've been, zooms and rewinds included |
| Hold the wheel and drag | Pull the timeline along |
| Click the wheel | Back to live |
| Right-click anything | Everything you can do with it |
| Click anything orange on a chart, or its marker | See what caused that lag |

## Keys

| Key | Does |
| --- | --- |
| Hold Ctrl | Everything as an average of the last seconds |
| Hold Alt | Everything as a percentile of the stretch shown |
| Space | Pause, or back to live |
| ← and → | One second back or forward |
| + and − | Zoom |
| Z | Zoom to the selection |
| R | Choose the time shown |
| L and Shift L | Step through lag moments |
| 1 to 4 | Change the view |
| / | Find a program |
| T and Shift T | Next style preset, and the one before |
| C and Shift C | Next and previous chart colours |
| Esc | Close or clear |
| ? | The full list |
| D | Dark or light |
| A | Arrange the Board |
| B | Next board, once there are more |
| Delete | Archive the row you're on |
