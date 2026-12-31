[Documentation](../README.md) › [Using LookyLook](README.md)

# Install and run

LookyLook is one file, `LookyLook.exe`, for 64-bit Windows 10 and 11. Open it once: it installs itself, starts recording, and from then on updates from inside the app.

## First start

1. Download `LookyLook.exe` from [the latest release](https://github.com/kaloboli/lookylook/releases/latest) and open it. Windows doesn't know the publisher, so SmartScreen warns the first time: choose **More info**, then **Run anyway**.
2. Choose **Yes** when Windows asks for administrator rights. If you choose No, it still runs, with fewer readings, and it can't install itself.
3. It copies itself to `C:\Program Files\LookyLook`, adds itself to the Start menu and appears in Windows under Installed apps. You can delete the file you downloaded.
4. Turn on **Start with Windows** in the banner or in Settings, so that it is already recording when something goes wrong.
5. For processor temperature, leave Core Temp running, or AIDA64 with Shared Memory turned on (Preferences, External Applications). Nothing else needs them.

| Without administrator rights you lose | Still there |
| --- | --- |
| Disk and network per program | Processor, memory and graphics use per program |
| Game frames | Freezes of the whole PC, ping |
| Driver names behind delays | Hardware list, devices at home |
| Website names | Graphics card temperature and power (NVIDIA) |

## The window

LookyLook has a window of its own, without a title bar. Drag it by the menu row, pull the top edge to resize it, and use the buttons in the corner: mini window, minimise, maximise and close. It remembers its place. The page in it is shown by WebView2, which comes with Windows, and runs without administrator rights. If WebView2 is missing, an Edge window opens instead.

Closing the window frees its memory and does not stop the recording. The icon next to the clock opens it again. Its right-click menu switches the mini window on and off, and has **Stop recording and quit**.

The first time the window opens, a welcome screen asks whether you want LookyLook as this window (Normal) or as a few numbers on top of everything (Mini). Settings, Recording, **When it opens** has the same choice, and can ask you at every start. When Windows or an update starts LookyLook, it doesn't ask again and comes back as it was.

## Start with Windows

This creates a scheduled task called LookyLook that starts the installed copy when you sign in. **Open this board at sign-in** in Settings decides whether the window opens too. The mini window comes back by itself if you had it on.

## Update

LookyLook asks once whether it may look for new versions. If you say yes, it asks GitHub shortly after each start and once a day. Settings has the switch, and **Look now**.

1. A line above the page says which version is ready and what is new.
2. Press **Update**. Only then is the new version fetched and checked. It must be signed with LookyLook's key, and be exactly the file that was signed.
3. Recording pauses for a few seconds while the versions switch.
4. If the new version doesn't come up within a minute, the old one is put back and says so.

Opening a newer `LookyLook.exe` by hand works too. Recordings are kept either way, and opening the same version again only brings the window forward.

## Coming from Blackbox

Blackbox was the app's name until 0.5.6. Open LookyLook once and choose Yes: it closes Blackbox, takes over its recordings, settings, looks and start with Windows, and removes the old program.

## How much space and memory it takes

The folder with the recordings never grows past the limit in Settings, 1 GB unless you change it. When it gets there, the oldest seconds go first. What is kept for how long is under [Data on disk](../development/data-on-disk.md).

The recorder and the window each have their own memory. Closing the window frees its part, and recording goes on. The number at the top of the Board counts both.

## Options

| Option | What it does |
| --- | --- |
| `-demo` | Shows scripted data, and records nothing from this PC. The fastest way to look at a change while developing |
| `-portable` | Runs from where it is, without installing |
| `-dir <folder>` | Keeps the data somewhere else |
| `-background` | Starts without opening the window, used by the scheduled task |
| `-uninstall` | Removes it. With `-quiet` it asks nothing and keeps the recordings |

## Remove it

In Windows, open Settings, Apps, Installed apps, and choose Uninstall next to LookyLook. It asks whether to delete the recordings too.

Windows settings that were changed in Tuning stay as they are. Press Undo there first if you want them back.
