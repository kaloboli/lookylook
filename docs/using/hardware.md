[Documentation](../README.md) › [Using LookyLook](README.md)

# Hardware

The Hardware page lists what is inside this PC with the state of each driver, and ties it to the recording: how long that driver held the PC up this week, and what it wrote to the Windows log.

## What it covers

Graphics card, chipset, mainboard and BIOS, memory, network cards, drives, sound, screens, Bluetooth, USB, and anything else Windows reports.

| State | Meaning |
| --- | --- |
| Needs fixing | Windows reports a fault, or it is causing trouble |
| Could be better | Worth a look, such as an old driver or slow memory |
| Working | Nothing stands out |
| Switched off | Switched off |

## What it points out

- a driver older than 3 years
- a BIOS older than 2 years
- memory running below the speed it is rated for
- errors the device logged, and long hold-ups by its driver

## Check for newer drivers

This asks NVIDIA for your exact card, AMD's chipset page, and Windows Update for the rest. It runs only when you press it, shows links, and installs nothing.

The page was called Devices in version 1.2. It became Hardware in 1.3, when Devices at home arrived. Its address inside the app is still `#devices`.
