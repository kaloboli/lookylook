[Documentation](../README.md) › [Using LookyLook](README.md)

# Tuning

Tuning lists settings worth changing on this PC and its router, part by part, and measures whether a change helped. Every suggestion is a setting with a value, in a named program or page, judged by a number LookyLook records. Advice that nobody can measure, such as cleaning the PC, isn't there.

## What each suggestion says

How it is set now, what it could be, where the setting is, why, how to change it, what could go wrong, and how to go back. Only what fits this PC is shown, and what is already right is listed at the bottom. Next to each part it says how that part is set now. Sorting by a column turns the groups off.

**What to expect** says where the number comes from:

| Label in the code | Meaning |
| --- | --- |
| `yours` | Measured on this PC, from its own recording |
| `tests` | Tests by others, with a link |
| `sure` | Follows from the numbers |
| `none` | Nobody knows, and it says so |

## Everything it can suggest

| Suggestion | Where | Risk | Judged by | Do it for me |
| --- | --- | --- | --- | --- |
| **Graphics card** |  |  |  |  |
| Automatic tuning for NVIDIA cards | NVIDIA app | Low | Frames a second | No |
| Automatic undervolt for AMD cards | AMD Adrenalin | Medium | Frames for each 100 W | No |
| Lower the power limit to 80% | NVIDIA app | Low | Frames for each 100 W | No |
| Undervolt the card: same clocks, fewer watts | MSI Afterburner | Medium | Frames for each 100 W | No |
| Cap the frames 3 below the screen's speed | NVIDIA app | Low | Slowest frame | No |
| **Motherboard and processor** |  |  |  |  |
| Run the memory at its rated speed | BIOS | Medium | Slowest frame | No |
| Resizable BAR | BIOS | Medium | Frames a second | No |
| Give the graphics card's slot all its lanes | BIOS | Medium | Frames a second | No |
| Curve Optimizer at −10, a little less voltage | BIOS | Medium | Slowest frame | No |
| **SSD** |  |  |  |  |
| Run the SSD at its full link speed | BIOS | Medium | Slowest disk request | No |
| Keep the SSD awake between requests | Windows power plan | Low | Slowest disk request | Yes |
| Turn off power saving inside the SSD | The SSD's own app | Low | Slowest disk request | No |
| TRIM | Windows | Low | Slowest disk request | Yes |
| **Router** |  |  |  |  |
| Give this PC the right of way | Router page | Low | Ping while the line is busy | No |
| Move this PC to the 5 GHz Wi-Fi | Router page | Low | Ping to the router | No |
| Move the Wi-Fi to a quieter channel | Router page | Low | Slow router answers | No |
| Make the channel narrower or wider | Router page | Low | Slow router answers, or ping to the router | No |
| OFDMA | Router page | Low | Ping to the router | No |
| Airtime Fairness | Router page | Low | Ping to the router | No |
| **Network card** |  |  |  |  |
| Let the card choose its own speed | Network driver | Low | Ping while the line is busy | No |
| Turn off Energy Efficient Ethernet | Network driver | Low | Slow or lost router answers | No |
| Turn off Wi-Fi power saving | Windows power plan | Low | Slow router answers | Yes |
| Stop the Wi-Fi card looking for other networks | Wi-Fi driver | Low | Slow router answers | No |
| Make the Wi-Fi card less eager to switch | Wi-Fi driver | Low | Slow router answers | No |
| **Windows and screen** |  |  |  |  |
| Hardware-accelerated graphics scheduling | Windows | Low | Slowest frame | Yes |
| Stop recording every minute you play | Windows | Low | Slowest frame | Yes |
| Show windowed games the quick way | Windows | Low | Slowest frame | Yes |
| Turn Game Mode back on | Windows | Low | Slowest frame | Yes |
| Leave the Power saver plan | Windows | Low | Slowest frame | Yes |

Memory integrity is explained with what it costs, and the advice is to leave it on. Memory timings and fabric speed set by hand are left out on purpose, because unstable memory can damage files without a sign.

The makers' own apps do the tuning they were made for. LookyLook gives the steps and a value to start with, and measures the result. It never changes clocks or voltages itself.

## Check the channels around you

This compares your Wi-Fi channel with the networks nearby. It is off until you press it, and Windows may then ask for Location, because nearby networks give away where you are. What it hears stays on this PC. It reads what Windows already knows and starts no search of its own, since that would interrupt the connection.

## Do it for me

Eight simple Windows settings, two of them in the power plan, can be switched by LookyLook. It writes down how each one was and puts it back when you press Undo. It never changes the BIOS, the router, or a protection such as Memory integrity.

> Before you go into the BIOS, get your BitLocker recovery key at https://aka.ms/myrecoverykey and keep it somewhere other than the PC. Windows 11 often encrypts the drive without asking, and after a BIOS change it can want that key before it starts.

## Before and since

After a change, LookyLook compares the time since with up to two weeks before it, in the same game only, and says better, worse, no real difference, or can't tell yet. Changes you make in the BIOS or in Windows are noticed by themselves. **I changed something else** measures any other change, also one from days ago. How it decides is on the [Before and after](../how-it-decides/before-and-after.md) page.

## Routers

Routers are recognised by what they say about themselves. The menus of TP-Link, ASUS, FRITZ!Box and OpenWrt are known, and others get general steps. LookyLook never asks for the router's password.
