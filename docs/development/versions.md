[Documentation](../README.md) › [Development](README.md)

# Versions and decisions

The current version is 0.7.2. The count went from 1.5.5 to 0.5.6 with the first public release, when Blackbox became LookyLook. Small changes raise the last number, and the middle number goes up only for a net new feature.

## So far

From 0.6.2 on, [changes](../changes) has the full text for each version.

| Version | What it brought |
| --- | --- |
| 1.0 | The recorder, the Board, lag verdicts, flags, the Windows log |
| 1.1 | Program history, power, network grouped by program, four views, lane presets, yes or no on verdicts |
| 1.2 | Explain with Claude (removed in 0.6.7), programs in plain words, right-click menus and mouse control, processor power lane, Hardware (then called Devices) |
| 1.3 | Devices at home |
| 1.4 to 1.4.2 | Twelve looks, fonts, icon styles, sorting in every table, much less memory, fairer internet verdicts |
| 1.5 | Tuning with before and after, and a size limit for the folder |
| 1.5.1 | Dark, light and system mode, 20 themes, archiving, lag grouped by day, tidier tabs and Settings |
| 1.5.2 and 1.5.3 | Installs and removes itself like any other program, and updates from inside the app |
| 1.5.4 | A new look and feel, with charts coloured by the theme |
| 1.5.5 | Tuning rebuilt around real settings, part by part |
| 0.5.6 | The name LookyLook, a window of its own, and the first public release, on 28 December 2026 |
| 0.5.7 | Six kinds of style with five presets each, and one to make yourself in every kind |
| 0.5.8 | Chart colours chosen apart from the style, in six kinds with five presets each and one to make yourself. The source sorted into folders |
| 0.6.0 | A Board you arrange yourself, with linked panels and several boards. Temperatures of the drives, and of the processor through Core Temp. The Go code split by subject |
| 0.6.1 | Browser extensions, with an optional Firefox add-on. Temperatures in brackets, Ping in the Network lane, fewer lanes at first, and a memory figure that counts the window |
| 0.6.2 | Hold Ctrl for an average and Alt for a percentile. Real problem and False alarm on findings, flags and log entries, and archiving for findings. The version under the name. Releases signed and published by GitHub after an approval |
| 0.6.3 | Bare, a switch that turns the Board into plain text and draws the window without the graphics card, for the least memory |
| 0.6.4 | Lost pings told apart from real outages, and shown as a thin mark. Past false outages renamed and archived. What each service in Network is |
| 0.6.5 | Changing the looks in one small panel beside the Board, with Undo |
| 0.6.6 | Click anything orange for a one-line answer with a picture of why, a check whether it holds up, and a way to dismiss a false alarm. The menu at the bottom |
| 0.6.7 | Only what got in your way counts as lag, and ordinary use is set aside with the reason. The Claude features removed. The copy kept during an update is no longer flagged |
| 0.6.8 | A smaller Dial with each reading inside its slice, and nothing cut off |
| 0.6.9 | Tuning keeps the numbers from before a change for as long as it's being measured |
| 0.7.0 | A mini window with live numbers on top of everything, and a welcome screen to choose between it and the whole window |
| 0.7.1 | One button for the time shown, with any length up to 30 days, moments such as the last game, and a field to type in |
| 0.7.2 | Fewer moments count as lag: switching windows, hitches with nothing to act on, and heat on a card that isn't hot are set aside. Trouble at a steady interval is spotted. The addresses behind “Addresses without a name”. The whole Board fits the window again |

## Decisions that stand

| Decision | Reason |
| --- | --- |
| Flag and explain, never block or close | You decide. A wrong verdict must not break anything |
| No router login, ever | Nobody should have to hand it over |
| Linked panels filter, and don't act | Looking at something must not change the PC |
| Low and medium risk only in Tuning | The PC has to keep starting |
| No dependencies | Easier to build, check and keep small |
| Archiving never deletes | Clear lists, without losing the record or the counts |
| Style, chart colours and dark or light are three choices | Any combination works, and dark or light can follow Windows |
| Free, under the GPL, version 3 or later | It stays free, and changed copies that are passed on must stay open too |
| Tuning suggests only settings that can be measured | Cleaning, cables and the like can't be judged by a number |
| An update installs only when pressed | You decide, and recording pauses while it switches |
| GitHub signs and publishes, after one approval for each release | No signing by hand, and still nothing goes out by itself |
