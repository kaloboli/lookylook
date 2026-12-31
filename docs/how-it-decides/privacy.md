[Documentation](../README.md) › [How it decides](README.md)

# Privacy and safety

Recordings stay on this PC. By itself LookyLook sends only pings and, when one gets lost, a short test connection. It looks for new versions only if you said yes, and changes something only when you press a button for exactly that.

## What leaves the PC

| What | To whom | When |
| --- | --- | --- |
| One ping a second | Your router and 1.1.1.1, or the address you chose | Always, unless Ping is off |
| Extra pings | 9.9.9.9 and the first box past your router | While 1.1.1.1 is silent and for a minute after |
| An ordinary secure connection, closed at the first answer. It carries nothing about you or this PC | 1.1.1.1, or the address you chose, and 9.9.9.9 | When a ping gets lost and for a minute after. Off when Ping is off |
| A handful of pings | Along the way to the internet, to find that first box | Every 6 hours |
| Questions to devices | Your home network only | Only after Look for devices, only on that network |
| Your graphics card, chipset and driver versions. From 0.7.3 it also reads AMD's release notes for the newest chipset driver | NVIDIA, AMD, Windows Update | When you press Check for newer drivers |
| A question for the latest version, with nothing about you or this PC. GitHub sees your internet address, as any website does | GitHub | After each start and once a day, only after you said yes. The new version is fetched only when you press Update |

## What it never does

- It never blocks, closes or changes another program.
- It never changes the BIOS, the router, a protection, or clocks and voltages.
- It never asks for, stores or uses the router's login.
- It keeps no record of when phones, tablets, watches and laptops come and go at home.
- It installs no drivers.

The only settings it changes are the eight Windows ones behind **Do it for me** in Tuning, each with Undo.

## How the page is protected

The recording says a lot about its owner, so other programs and websites on the same PC must not be able to read it.

| Measure | Against |
| --- | --- |
| Listens on 127.0.0.1 only, and checks the Host header | Other computers, and websites that pretend to be local |
| A link that works once and for 2 minutes, then a strict cookie | Anything that did not get its window from LookyLook |
| An `X-LookyLook` header on every change | Forged requests from other pages |
| A strict content policy, and text never inserted as HTML | A program or device with code in its name |
| The window runs without administrator rights | A fault in the part that shows the page reaching further |
| Only listed Windows pages can be opened | Misuse of the open command |
| The Firefox add-on has a key of its own, which counts only after you press Allow next to the same code | Another add-on or program making up reports |

## The Firefox add-on

The add-on tells only LookyLook on this PC, and never reads contents. It passes on which extension sent something, to which domain, when, how often and how many bytes. The names of the sites you open stay in Firefox and are forgotten when it closes. LookyLook gets only how many there were.

It asks for access to every site and to the proxy settings, because that is the only place where Firefox shows other extensions' requests. It changes neither.

## How an update is protected

LookyLook runs with administrator rights, so a false update would be serious. Since 0.6.2 GitHub keeps the signing key and signs a release only after the maintainer has approved that one. The price is that whoever controls the maintainer's GitHub account can approve one, and so reach every PC that presses Update.

| Measure | Against |
| --- | --- |
| Each release has a signed list with the version, size and fingerprint of the file | A release that wasn't signed with LookyLook's key |
| GitHub hands out the key only for the main branch, and only after an approval | A pull request, a fork or another branch signing something |
| The download must match that list exactly, or it is deleted | A swapped or broken file |
| It is fetched into Program Files | Someone without administrator rights changing it after the check |
| The old version watches the new one for up to a minute, and goes back if it doesn't come up | A version that doesn't start |

## A stretch copied as text

Select a stretch, right-click it and choose **Copy the recording as text** to show it to somebody. User names, the PC's name, network addresses, mail addresses, account ids and websites are always taken out first. LookyLook only puts the text on the clipboard. Where it goes from there is up to you.
