# LookyLook

LookyLook records what your Windows PC is doing, second by second. When a game stutters, the PC freezes or the connection drops, it looks at what was happening right then and names the most likely cause.

![The board in demo mode: a timeline of the whole PC with a connection problem marked on it](docs/board.png)

*The picture shows made-up demo data.*

Task Manager shows what is busy now. By the time you have opened it, the stutter is over. LookyLook keeps up to seven days on disk, so you can go back to 21:14:08 and see that Defender was scanning, that a graphics driver held up the processor, or that it was your provider and not your PC.

## What it does

- Records processor, graphics, memory, disk, network, power and frame times, for the whole PC and for each program.
- Marks lag by itself and lists the causes that fit, with the evidence and how sure it is. Sometimes all it can say is that nothing else was in the way.
- Pings your router and the internet once a second, to tell your own network apart from your provider's.
- Suggests settings for this particular PC (BIOS, graphics card, SSD, router, Windows), then compares before and after, so you can see if a change did anything.
- Can watch the devices on your home network. This is off until you turn it on.

## What it doesn't do

- It doesn't prove anything. A cause is a judgement based on what happened at the same moment, and it can be wrong.
- It doesn't speed up your PC by itself, clean anything or close programs.
- It has no account and no telemetry. Your recordings stay on your PC, unless you ask for an explanation from Claude and send it a stretch yourself. [Privacy and safety](docs/how-it-decides/privacy.md) lists every connection it makes.

## Installing

You need 64-bit Windows 10 or 11.

1. Download `LookyLook.exe` from the [latest release](https://github.com/kaloboli/lookylook/releases/latest).
2. Open it and choose Yes when Windows asks for administrator rights. Windows only shows which program or driver is responsible to programs that have them.
3. It copies itself to Program Files and adds itself to the Start menu. Uninstall it from Installed apps in Windows Settings.

Windows will probably warn you about an unknown publisher, because the file has no code-signing certificate. If you'd rather not run a stranger's program as administrator, that is reasonable: read the code and [build it yourself](CONTRIBUTING.md). It takes Go and one command.

Updates are only installed when you press Update, and only if they are signed with LookyLook's key. GitHub keeps that key and signs a release after the maintainer has approved it.

## State of the project

This is a young project by one person, kaloboli. The detection is tested by replaying scripted lag, and the Windows parts mostly on simulated PCs, so expect mistakes on hardware nobody has tried yet. If a cause looks wrong, [open an issue](https://github.com/kaloboli/lookylook/issues) and say what you think it was.

Some Tuning advice involves the BIOS. Read the risk that is shown with it, and have your BitLocker recovery key at hand before you start.

**Written with AI.** Claude, Anthropic's AI model, wrote nearly all of the code and most of this text. kaloboli decided what LookyLook should do and how it should look. Judge it as you would any code from someone you don't know.

## More

- [Documentation](docs/README.md): every page of the app, how it decides, where each reading comes from, and how it is built
- [Contributing](CONTRIBUTING.md): how to build it, run the demo on Linux or a Mac, and find your way in the code
- [Reporting a security problem](.github/SECURITY.md)

## Licence

Copyright (C) 2026 kaloboli.

LookyLook is free software under the [GNU General Public License](LICENSE), version 3 or, at your option, any later version. You may use, share and change it. If you distribute a changed version, you have to share its source under the same licence. There is no warranty.
