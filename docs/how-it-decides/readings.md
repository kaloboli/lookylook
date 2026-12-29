[Documentation](../README.md) › [How it decides](README.md)

# Readings and sources

Everything LookyLook says rests on one record a second, called a tick, put together from the sources below. A source that fails is retried and shown in Settings, and the others carry on.

| Reading | Source | Needs admin |
| --- | --- | --- |
| Processor, memory and page reloads per program | `NtQuerySystemInformation`, 4 times a second | No |
| Disk and network per program, new programs, driver delays | Windows kernel trace (ETW) | Yes |
| Every game frame | DirectX and graphics kernel trace (ETW) | Yes |
| Website names | Lookups Windows already makes (DNS trace) | Yes |
| Graphics use and video memory per program | Windows GPU counters | No |
| Graphics temperature, power, clock, throttling | NVIDIA driver (`nvml.dll`) | No |
| Processor power | Windows energy counters, or AIDA64, or Core Temp, or an estimate | No |
| Processor temperature | Core Temp while it runs, or AIDA64 with its Shared Memory option on. Windows doesn't give it out | No |
| Drive temperatures | Each drive's own sensor, through Windows' storage driver, every 15 seconds. A sleeping drive is left asleep | No |
| Power per program | Estimate: watts above idle, shared out by use | No |
| Freezes of the whole PC | A top-priority timer that should wake every 10 ms | No |
| Internet and router | One ping a second to each. While something gets lost, also two more addresses and an ordinary secure connection | No |
| Hardware and drivers | Windows device list, registry and the board's own tables | No |
| Devices at home | Pings, address checks (ARP), Bonjour, UPnP, Windows names | No |
| Makers and service names | Lists built into the program | No |
| Wi-Fi networks nearby, for Tuning | What Windows already heard, only after you press for it | No, but Windows may want Location allowed |
| Browser extensions | Firefox's own files and the extensions' code, or LookyLook's add-on, which reports every 15 seconds | No, but without the add-on it needs the network per program |
| LookyLook's own memory | The recorder plus the WebView2 processes that draw its window | No |

## Measured or estimated

Estimated numbers are marked with ≈. Processor watts are estimated from its load when Windows, AIDA64 and Core Temp don't share them. Watts per program are always estimates.

## Timing

- A second is closed about 0.85 seconds after it ends, so late readings still land in the right one.
- Pings start just after the second turns and give up after 950 ms, for the same reason.
- While pings go unanswered but the internet works, it is asked every 5 seconds. The page shows the last answer in between.
- Windows services are matched to programs every 20 seconds. Windows' background task host carries the name of the app it works for, if Windows knows it.
- When seconds are folded into one point, every temperature keeps its highest.

## A hitch, a stall and a delay

| Word | Meaning |
| --- | --- |
| Hitch | One frame that took at least 40 ms and at least 4 times the game's typical frame |
| Stall | The 10 ms timer woke more than 60 ms late, so nothing on the PC could run |
| Driver delay | The longest time a single driver held a processor core |

## When a source breaks

Each collector runs under a guard. A crash in one is caught, noted, and tried again after 5 seconds, then after longer pauses up to 2 minutes. A collector that took the whole program down is skipped once at the next start.
