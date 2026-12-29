[Documentation](../README.md) › [Using LookyLook](README.md)

# Flags and Windows log

Flags are suspicious changes, explained. The Windows log is Windows' own diary, translated and with the noise taken out. LookyLook never blocks, closes or deletes anything because of either.

## Flags

Each flag says what happened, why it stands out, what the innocent reason might be, and what to do next. **I know this** takes it off the list and never raises it again, until you choose Warn me again. For the first 24 hours LookyLook is still learning what is normal here, so expect a few harmless ones.

| Group | What raises a flag |
| --- | --- |
| Disguise | A program using the name of a core part of Windows from the wrong folder |
| Scripts | A document that runs commands, a scrambled command, a script that downloads code and runs it |
| Files | An unsigned program in an unusual place, a file whose signature no longer matches |
| Internet | A program online for the first time, a program that starts listening, an unusually large upload |
| Staying put | A new startup entry, a new background service, a new Windows account |
| Settings | A changed proxy, hosts file or name server |
| Protection | Malware found by Defender, protection switched off, a cleared Windows log |
| Sign-ins | 6 failed sign-ins within 10 minutes |
| Home network | A new device, a port newly opened to the internet, a different device answering as your router |
| Browser extensions | An extension in Firefox that sends data when you open a site, tells someone which sites you visit, or sends a lot |

An upload counts as large when it passes 150 MB in 10 minutes and is at least 6 times that program's previous best.

Microsoft Store apps are not called unsigned, because Windows checks the signature of their whole package. LookyLook doesn't flag itself either. It knows itself by the file's contents, so a changed file with its name is still flagged. The copy that it keeps running for a moment during an update isn't flagged either.

### Order, archiving and marks

Both pages rank things with the same words: **Important**, **Take a look** and **Worth knowing**. The Windows log adds **Routine**, which is hidden at first. Flags can also be shown newest first.

Archiving clears a list without losing anything. Rest the pointer on a row and press the box at its end, press Delete, or use **Archive all**. Everything archived is under **Archived** on the same page and can be put back.

Each flag and log entry can also be marked **Real problem** or **False alarm**, when it is open or with a right-click. The mark shows on the row, and pressing it again takes it off. Marks stay on this PC. Findings on the [Programs](programs.md) page have the same choices.

| Choice | What happens if it occurs again |
| --- | --- |
| Archive a flag or a log entry | It comes back to the list by itself |
| I know this, for a flag | It is never raised again |
| Real problem | It stays on the list, with the mark |
| False alarm, for a flag | It stays archived. A flag about a file comes back if that file changes |
| False alarm, for a log entry | It stays archived until you put it back |

### Rule names in the code

`impostor`, `docscript`, `encoded`, `fetchrun`, `loose`, `tampered`, `online`, `listen`, `upload`, `autostart`, `service`, `newuser`, `netconfig`, `malware`, `avoff`, `logclear`, `logon`, `home-new`, `home-port`, `home-router`, `browser-ext`. Severity runs from 1 to 3.

## Windows log

The page covers the past 7 days. Repeats are grouped into one entry with a count, and about 100 known entries have a plain title and an explanation. **What matters** hides the routine noise, and **Everything** shows it all.

Entries are sorted into power, hardware, programs, services, security, updates and network. From an entry you can go to the last time it happened on the Board, or search the web for it.

The log also feeds the lag detector: an entry written within 8 seconds of a lag moment can become its cause.
