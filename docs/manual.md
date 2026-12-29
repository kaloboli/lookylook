# LookyLook: the manual

What every part does, where the readings come from, and what is kept. The [front page](../README.md) is the short version.

## Installing and updating

Open `LookyLook.exe` and choose Yes when Windows asks for administrator rights. Without them there is no per-program disk or network detail, no game frames and no driver names, and LookyLook can't install itself.

The first time, it copies itself to `C:\Program Files\LookyLook`, adds itself to the Start menu and shows up in Windows under Installed apps. You can delete the file you downloaded. `LookyLook.exe -portable` runs it without installing.

`LookyLook.exe -demo` shows scripted data instead of this PC.

**Coming from Blackbox.** LookyLook used to have that name. Open it once and choose Yes: it closes Blackbox, takes over its recordings, settings and start with Windows, and removes the old program.

**Updates.** LookyLook asks once whether it may look for new versions. If you say yes, it asks GitHub shortly after each start and once a day. A new version is only fetched and installed when you press Update. Recording pauses for a few seconds while it switches.

Before it switches, LookyLook checks that the file was signed with the maker's key and is exactly the file that was signed. If the new version doesn't come up within a minute, the old one is put back and says so. Opening a newer `LookyLook.exe` by hand works too. Recordings are kept either way.

## Using the board

| Do this | To |
|---|---|
| Click the timeline | Rewind everything to that second |
| Drag across it | Select a stretch, then explain it with Claude or zoom to it |
| Main wheel | Zoom where the pointer is |
| Thumb wheel, or Shift and the wheel | Move back and forward in time |
| Side buttons | Back and forward through where you've been, zooms and rewinds included |
| Hold the wheel and drag | Pull the timeline along |
| Click the wheel, or Space | Back to live |
| Right-click anything | Everything you can do with it |
| Click a column name | Sort by it. Click again to turn it round. The arrow on the left goes back to the usual order |
| Click anything orange on a chart, or its marker | See what caused that lag |
| Click a program | What it is, why it runs, whether you need it, and what stands out |
| Hold Ctrl | See everything as a lagging average |
| Hold Alt | See everything as a percentile |
| Press ? | The full list of mouse and keyboard actions |

The same recording can be seen four ways: **Timeline** (every reading on one clock), **By program** (each program's six resources over time), **Who uses what** (programs flowing into the resources they draw on) and **Dial** (the whole PC at a glance, with its usual range and the last hour around it).

## Averages and percentiles

A single second jumps about. Hold a key and the whole Board shows something steadier: the timeline, the programs, the network and your own panels. Let go and it's back to normal. A label at the bottom says which view you're in.

- **Ctrl, the lagging average.** Every value becomes the average of the 30 seconds before it. If you've rewound, it's the 30 seconds before that moment.
- **Alt, the percentile.** Every value becomes the level it was at or better for 95% of the stretch shown, drawn as one line across. Bad seconds don't hide in it the way they do in an average. For frame rate and clock speed the low end is the bad one, so there it's the level they stayed above. A lost ping counts as worse than any slow one.

Both numbers can be changed under Settings, Mouse and keyboard: 10 seconds to 10 minutes, and p50, p95, p99 or your own. Over stretches longer than two hours the lines and the percentile go by minutes instead of seconds. A minute counts with its average for load, and with its worst second for ping and temperature.

The keys do nothing extra when you use them together with something else, like Ctrl C or Alt Tab.

## Arranging the board

Press A, or the Arrange button beside the clock. The window has to be more than 1400 pixels wide. In a narrower one the panels sit under each other.

| Do this | To |
|---|---|
| Drag a panel onto the middle of another | Swap the two |
| Drag it near a side of another | Take that half |
| Drag it into a gap, or below the last row | Fill the gap, or get a row of its own |
| Drag a border | Resize. Everything on that border moves along, so rows stay level. Hold Shift to move only this one |
| Drag the dot on a panel's side to another panel | Link them |
| Arrow keys, Shift and arrows, Delete | Move, resize or remove the panel you're on |
| Ctrl Z | Undo |
| Back to standard | Put the five standard panels back where they started |

**Panels.** Besides the five standard ones you can add a chart of any single reading, everything one program uses, every temperature, the devices at home, and the comparison that's running in Tuning. All but the timeline can be there more than once, each with its own settings. What you remove can be put back with the settings it had.

**Links.** A panel that follows another shows only what you pick there. Pick Chrome in Network, and the panel that follows it shows what Chrome uses. Links pass on a program, a service, a device at home or a stretch of time, and they only filter: nothing is changed on the PC. Click the name in the panel's heading, or press Esc, to see everything again.

**Several boards.** New board starts from a copy or from a ready-made one: Standard, Gaming or Network. B switches to the next. The arrangement is kept with the recordings, so it survives restarts and updates.

## The window

LookyLook has a window without a title bar: drag it by the top row, pull the top edge to resize it, and use the three buttons in the corner. The menu floats at the bottom. The line beside the clock says what matters right now. Dismiss it with its cross, and it stays away until something new happens. Settings, Recording has a choice for when it shows: always, only when something goes wrong, or never. It's also in the taskbar, so you can read it without opening the window. Closing the window doesn't stop the recording. The page is shown by WebView2, which comes with Windows. If that's missing, an Edge window opens instead.

## Looks

Settings, Looks shows what is on now. Click any line there, or pick Change the looks from the right-click menu, and a panel opens beside the Board with five parts: window, charts, icons, readings and font. Whatever you pick shows on the Board straight away, and Undo takes it back. While the panel is open, clicking a chart, an icon or a number on the Board opens its part.

The window has six kinds of style: monochrome, two-tone, pastel, gradient, metal and glass. Each kind has five presets and one you make yourself: press Adjust, drag the colour and strength sliders and the whole window follows. The text stays readable whatever you pick, because its shades are worked out from your colours. High contrast stands apart, for reading.

![The board in six styles: monochrome, two-tone and pastel above, gradient, metal and glass below](styles.jpg)

Every style is made for both dark and light, and that's a choice of its own: always dark, always light, or whatever Windows is set to. Press D to switch between dark and light, T for the next preset and Shift and T for the one before. The colours of the charts and readings are a choice of their own, so a grey window can have bright lanes. They come in six kinds too: vivid, pastel, muted, two-tone, gradient and monochrome. Each has five presets and one you make yourself. In the first three, every reading has a colour of its own: pick the reading, then drag. C tries the next one and Shift and C the one before. They stay when you change the style, unless you turn on Follow the window. A resource has the same colour on every page. Orange always means lag, so the sliders leave it out.

The same panel has the font (any on this PC, each sized so that nothing gets cut off), four styles of icons, and six ways for a number to show how much it is: bars, coloured squares, gauges, a heat map, rings or nothing at all. Liquid glass bends what is behind the header and menus, and turns still when Windows asks for less motion or transparency.

### Bare

Bare, the switch at the bottom of Settings, Looks, is for the lowest cost. The Board becomes one page of plain text: the readings with their last five minutes, the latest lag and its cause, the flags, the Windows log, the programs and the network. It redraws every two seconds and leaves the graphics card alone. Nothing is recorded any less, and every other page is a click away in your own style, only without the bending of Liquid glass. On our Windows test machine the window went from about 91 MB to about 73 MB. Turning Bare on or off closes the window and opens it again. An opened page costs what it always did until you go back to the Board.

## Browser extensions

Network, Browser extensions shows what the extensions in Firefox send out, so that one that copies the pages you open stands out. It works in two ways.

**Without the add-on.** Firefox is one program from outside, so LookyLook works it out: it reads from Firefox's own files which extensions may read every site, looks up which addresses only one extension's code names, and compares them with where Firefox sent data in the last 24 hours. That gives a "probably". It can't tell when Firefox looks up site names privately (DNS over HTTPS), and the page says so.

**With the add-on.** Firefox itself says which extension is behind each request. To add it:

1. Get `lookylook-firefox.xpi`, or zip the files in [addon/firefox](../addon/firefox).
2. Type `about:debugging#/runtime/this-firefox` in Firefox's address bar, press **Load Temporary Add-on** and pick the file. It stays until Firefox closes. Firefox only keeps add-ons that Mozilla has signed, and this one isn't yet.
3. Click its icon and press **Connect to LookyLook**, then press **Allow** on the Browser extensions page. The codes should match.

What it raises:

| It says | When |
|---|---|
| Important: sends a page's worth of data when you open a site | An extension sent 8 KB or more after at least half of the sites you opened, and at least four |
| Take a look: reports to its maker when you open a site | The same, but smaller: enough for an address |
| Take a look: tells someone which sites you visit | The site's name was in the address it called, on three sites or more |
| Take a look: sent a lot | More than 5 MB to one place since Firefox started |

Everything else, such as update checks, lists of ads and sync, is listed as normal and never raised. **I know this** silences one extension for one destination. If it starts sending somewhere else, that's raised again.

**What it can't do.** What was in the data stays unknown: the add-on reads sizes and addresses, never contents. A live connection (WebSocket) can't be measured. A script that an extension puts in a page can look like the page itself. Private windows are only seen if you allow it for the add-on in Firefox. The add-on asks for access to every site and to proxy settings, because that's the only place where Firefox shows other extensions' requests; it changes neither. The names of the sites you open never leave Firefox, and are forgotten when it closes.

## Archiving

Lag moments, flags, Windows log entries and the findings on top of Programs can be archived, so that they stop filling the lists. Nothing is lost: everything archived is under Archived on its own page, can be put back, and still counts when LookyLook works out repeat offenders and tuning.

- Rest the pointer on a row and press the box at its end, press Delete on the row you're on, or right-click it. **Archive all** takes everything in the list. Each time there's an Undo.
- An archived **lag moment** loses its marker on the timeline. It still shows in the Last 24 h strip and on the Dial. It stays archived: the next one like it is a new moment.
- An archived **flag or log entry** comes back by itself if it happens again. **I know this** on a flag is the stronger one: it is never raised again.
- An archived **finding** on Programs comes back when there's something new: another lag moment, a changed file, or, for a reading such as memory or disk use, when it's still so a day later. **Archived** under the findings shows what was put away.

### Does a lag moment hold up?

Opening one shows a single answer with bars under it: when it went wrong, when the blamed program was really busy, what else was online, and when the same thing happened before. LookyLook compares its verdict with the rest of the recording and says how sure it is: **The recording agrees**, **Not certain** or **Looks like a false alarm**. If a program was blamed but was hardly busy, it is no longer named.

**False alarm, dismiss it** takes the orange off the charts, and the moment no longer counts. There's an Undo, and a way to dismiss the others like it. What to do and Details hold the advice, the evidence and the numbers from before, during and now.

### Real problem or false alarm

Findings, flags and log entries can be marked as either, on the row, when opened, or with a right-click. The marks stay on this PC.

- **Real problem** keeps it on the list and says so on the row. On Programs it also moves to the top.
- **False alarm** archives it and keeps it quiet. A finding returns if it gets twice as bad, or if the file it is about changes. So does a flag about a file. A log entry stays quiet until you put it back.
- Pressing the same mark again takes it off.

## Which part of the internet failed

A connection that comes and goes is one event until it has been quiet for a minute, with how long it lasted and the share of pings lost.

- **The link between this PC and your router** is blamed only if at least 4% of the pings to the router got lost over the whole event, or its middle answer took over 25 ms, and that explains at least half of what was lost further on.
- **Beyond your router** is a strong match only if a second address (9.9.9.9) was silent too. If only the first one is silent, that isn't an outage, and nothing is reported.
- **Pings that nobody answers** aren't an outage either. Routers, providers and VPNs sometimes drop pings while everything else works. So beside a lost ping LookyLook also tries an ordinary secure connection, and it looks at whether your programs still receive data. If they do, nothing is reported, the time of that connection stands in for the ping, and pings go out every five seconds instead of every second for the next half hour. A real outage puts it back to every second at once.
- **A program that filled the connection** is blamed only if the connection was busy for at least half of the bad seconds. One burst isn't enough.
- **Your provider's line, or further on**, is told apart by the first box past the router, if it answers pings at all.

## Explain with Claude

Select a stretch and choose Explain with Claude. It writes that part of the recording out as text, which you can read first.

- **Without setup** it opens the Claude app with your question filled in and the recording attached. You press send there.
- **With an API key** (Settings, Claude) the answer appears in LookyLook, times in it jump to that second, and you can ask follow-ups. The key is encrypted for your Windows account and goes only to `api.anthropic.com`.

User names, the PC's name and network addresses are always taken out. Websites are left out unless you tick them.

## Programs in plain words

`ui/names.js` holds what the services in Network are, such as Fastly or Akamai. A name without a line there is a website's own address. For a company that serves many websites, LookyLook can't always tell which one it was.

`assets/programs.txt` holds what common programs and Windows services are. Anything else is described from its own file, and worded as a guess. You can add lines and rebuild.

## Devices at home

Network, Devices at home shows everything on your network and how it's doing. Press Look for devices once to start. It needs no router login and never asks for one.

**How it knows a device is there.** Each device is pinged. If it stays silent, Windows is told to forget its hardware address and ask for it again, which every connected device has to answer, even one that ignores pings. A device counts as gone after two failed rounds, so within about a minute and a half. Phones and laptops sleep, so they get ten minutes.

**How healthy it is.** Answer time against its own usual, missed checks, and how often it dropped off in a day. If the way to the router is losing checks too, the device isn't blamed. The line at the top shows which part is weak: PC to router, or router to internet.

**What it asks.** Every address on your network about every five minutes, and what it found once a minute, or every four seconds while the page is open. Names come from what devices announce (Bonjour, UPnP, Windows names) and from the router's own name list. If the router shares its status through UPnP, LookyLook reads that too: whether the internet is up, how much everyone at home is using, and which ports devices opened to the internet. It only reads.

**What it warns about.** A new device, a port newly opened to the internet, a different device answering as your router, and an always-on device that stops answering.

**What it leaves alone.** It works only on the network where you switched it on, recognised by the router's hardware address. For phones, tablets, watches and laptops it keeps no record of when they come and go.

**What it can't see.** How much each device downloads, since only the router sees that. Guest networks, and anything behind a second router. A phone in deep sleep can be missed until it wakes.

## Hardware

Lists the hardware in this PC with the state of each driver, and ties it to the recording: how long the driver held the PC up, and what it logged. Check for newer drivers asks NVIDIA for your exact card, AMD for your chipset, and Windows Update for the rest. It installs nothing.

## Tuning

Tuning lists settings you can change, part by part: the graphics card, the motherboard and processor, the SSD, the router, the network card, and Windows. Next to each part it says how it's set now. Each suggestion says what it is now, what it could be, which program or page it's in, how to do it, what could go wrong and how to go back. Only what fits this PC is shown, and what is already right is listed at the bottom. Each one is judged by a number LookyLook records, so advice that nobody can measure isn't there.

**The makers' own apps** do the tuning they were made for: the NVIDIA app, AMD Adrenalin, MSI Afterburner, Samsung Magician and WD Dashboard. LookyLook gives the steps and the value to start with, and measures what it did. It never changes clocks or voltages itself.

**Check the channels around you** compares your Wi-Fi channel with the networks nearby. It's off until you press it. Windows then may ask for Location, because nearby networks give away where you are. What it hears stays on this PC, and LookyLook doesn't start a search of its own, because that would interrupt your connection.

**What to expect** says where the number comes from: measured on this PC, from tests by others (with a link), following from the numbers, or unknown. Nothing is promised that nobody has measured.

**Do it for me** is there for simple Windows settings, power plan included. LookyLook writes down how it was and puts it back when you press Undo. It never changes the BIOS, the router or a protection such as Memory integrity.

**Before you go into the BIOS**, get your BitLocker recovery key at https://aka.ms/myrecoverykey and keep it somewhere other than the PC. Windows 11 often encrypts the drive without asking, and after a BIOS change it can want that key before it starts.

**Before and since.** After a change, LookyLook holds the time since against up to two weeks before it: the same game only, and only until your previous change to the same part. It says better or worse when the difference is bigger than the usual ups and downs, so a random good hour doesn't count. If it can't tell, it says that. A change made in the BIOS or in Windows is noticed by itself. *I changed something else* compares any other change, also one from days ago.

**Routers** are recognised by what they say about themselves. The menus of TP-Link, ASUS, FRITZ!Box and OpenWrt are known, others get general steps. LookyLook never asks for the router's password.

## Program history

Every program gets a line a minute (kept 8 days) and a line an hour (kept 120 days). From those, LookyLook learns its usual range, its busy hours, and which resources reliably jump together. A relationship is only shown when the match is very unlikely to be luck, and it is still a hint, not proof.

## Where the readings come from

| Reading | Source | Needs admin |
|---|---|---|
| Processor, memory, page reloads per program | `NtQuerySystemInformation`, four times a second | No |
| Disk and network per program, new programs, driver delays | Windows kernel trace (ETW) | Yes |
| Every game frame | DirectX and graphics kernel trace | Yes |
| Website names | Lookups Windows already makes (DNS trace) | Yes |
| Graphics use and video memory per program | Windows GPU counters | No |
| Graphics temperature, power, clock | NVIDIA driver (`nvml.dll`) | No |
| Processor power | Windows' energy counters, or AIDA64. Without either, estimated from load and marked with ≈ | No |
| Processor temperature | Core Temp while it runs, or AIDA64 with its Shared Memory option on. Windows itself doesn't give it out | No |
| Drive temperatures | The drive's own sensor, through Windows' storage driver, four times a minute. A sleeping drive is left asleep | No |
| Power per program | Estimated: measured watts above idle, shared out by use | No |
| Hardware and drivers | Windows' device list, registry and the board's own tables | No |
| Devices at home | Pings, fresh address checks (ARP), Bonjour, UPnP and Windows names, asked of each device | No |
| Makers of devices | Built-in copy of the public hardware address register | No |
| Service names | Built-in lists of common sites and address owners | No |
| Internet and router | One ping a second to each. While something gets lost, two more addresses and an ordinary connection | No |
| Whole-PC freezes | A top-priority timer that should wake every 10 ms | No |

Settings lists each source, whether it is working, and why not.

## Memory

The recorder keeps the last quarter of an hour packed in memory and reads anything older from disk, a second at a time. Looking far back uses more for a moment, and it is given back within about half a minute. The window is Microsoft Edge and has its own memory: closing it frees that, and recording goes on. The number at the top of the Board counts both and says how much of it is the recorder.

## Privacy

- By itself it sends one ping a second to the router and to 1.1.1.1. While 1.1.1.1 doesn't answer, and for a minute after, it also pings a second address (9.9.9.9) and the first box past your router, and opens an ordinary secure connection to both addresses that it closes at the first answer. That tells whether it's the address, the line, the provider or only the pings. Every six hours a handful of pings check which box that is. All of it is under Ping in Settings, and one switch turns it off.
- Two things send more to the internet, and only when you press them: Explain with Claude, and Check for newer drivers.
- Looking for updates is off until you say yes. It asks GitHub for the latest release and sends nothing about you or this PC, but GitHub sees your internet address, as any website does.
- Devices at home stays inside your network. It is off until you press Look for devices, and off on every other network. When you ask Claude about it, devices are described by kind and maker, never by name, and phones and laptops are only counted.
- The page is served to this PC only, and only to windows that LookyLook opened.
- It never closes, blocks or changes other programs. It changes a Windows setting only when you press Do it for me in Tuning, and it can put it back.
- Recordings are in `%LOCALAPPDATA%\LookyLook`.

## How much space it takes

The folder never grows past the limit in Settings, 1 GB unless you change it. When it gets there, the oldest seconds go first.

| What | How long |
|---|---|
| Every second, in full | 7 days, or what you choose |
| A line a minute for each program | 8 days |
| A line a minute for the whole PC | 30 days |
| The numbers Tuning compares, a line a minute | 45 days |
| A line an hour for each program | 120 days |
| Lag moments with their cause and frames | the last 2,500 to 3,000 ready to use, older ones packed small, without their frame-by-frame chart. A thousand take about 100 KB, and they are never deleted |
| Recordings handed to Claude | the last 20 |

## Remove it

In Windows, open Settings, Apps, Installed apps, and choose Uninstall next to LookyLook. It asks whether to delete the recordings too.

Windows settings you changed in Tuning stay as they are. Press Undo there first if you want them back.

## Whose work is inside

LookyLook itself is under the GNU General Public License, version 3 or later. These parts keep their own terms, which allow being shipped with it.

The register of hardware address makers comes from the `oui-data` package (`assets/MAKERS-LICENSE.txt`). Address-owner ranges come from the [ipranges](https://github.com/lord-alfred/ipranges) lists, which are in the public domain (CC0). The B612 typeface is by Airbus and the B612 Project Authors, under the SIL Open Font License (`assets/B612-LICENSE.txt`). Settings, Data sources, Show licences has all of them.
