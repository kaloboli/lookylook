[Documentation](../README.md) › [Using LookyLook](README.md)

# Settings and looks

Settings has five tabs: what gets recorded, how it looks, Claude, mouse and keyboard, and where the data comes from.

| Tab | Holds |
| --- | --- |
| Recording | When it runs, what it keeps, and what it measures |
| Looks | Dark or light, what is on now, the way into the panel that changes it, and Bare |
| Claude | The API key, the model, and what Claude gets |
| Mouse and keyboard | Everything the mouse and the keys can do, and what holding Ctrl or Alt shows |
| Data sources | Every source, whether it works, Copy report, and the licences |

## Recording

| Setting | Choices | Default |
| --- | --- | --- |
| Start with Windows | On or off | Off |
| Open this board at sign-in | On or off, needs Start with Windows | On |
| Updates | On or off, and Look now | Off until you say yes |
| Callout at the top | Always, only when something goes wrong, or never | Always |
| Driver delays | On or off | On |
| Ping | On or off | On |
| Address to ping | Any IPv4 address | 1.1.1.1 |
| Devices at home | On or off for each network | Off |
| Electricity price and currency | Your price per kWh | None, € |
| Keep every second for | 3, 7, 14 or 30 days | 7 days |
| Never use more than | 500 MB, 1, 2 or 5 GB | 1 GB |
| Claude | API key and model | No key, Sonnet 5.6 |

Data sources lists where every reading comes from, whether that source is working, and why not. A yellow dot next to Settings means that one of them has trouble. **Copy report** puts the details on the clipboard, which is how to report a problem.

## Looks

Settings, Looks shows what is on now. Click any line there, or choose **Change the looks** from the right-click menu, and a panel opens beside the Board. Whatever you pick shows on the Board straight away, and Undo takes it back.

| Part of the panel | Holds |
| --- | --- |
| Window | The style: six kinds with five presets each, one of your own in every kind, and High contrast |
| Charts | The chart colours: six kinds with five presets each, and one of your own in every kind |
| Icons | Four styles of icons |
| Readings | How a number shows its size |
| Font | The font, sized so that nothing gets cut off |

- Presets are dots, one row for each kind. **Adjust** opens the sliders.
- While the panel is open, clicking a chart, an icon or a number on the Board opens its part.
- Dark or light is a choice of its own: always dark, always light, or the same as Windows. A new installation follows Windows.
- From anywhere, D switches between dark and light, T goes to the next style preset and C to the next chart colours. Shift with T or C goes back.

![The Board in six styles: monochrome, two-tone and pastel above, gradient, metal and glass below](../styles.jpg)

### Bare

Bare is the switch at the bottom of Settings, Looks, for the lowest cost. It's off until you turn it on. The Board becomes one page of plain text, and the window is drawn without the graphics card.

- **It shows** the readings with their last five minutes, the latest lag and its cause, flags, the Windows log, programs and the network. It redraws every two seconds.
- **It saves** about 20 MB on a Windows test machine without a graphics card, where the window went from about 92 MB to 73 MB. A PC with a graphics card should save more, which hasn't been measured yet.
- **It leaves out** charts to zoom, panels to move, and the averages and percentiles on Ctrl and Alt. Full Board brings them back, and costs more memory until you return.
- **Everything else stays.** Recording is the same, and the other pages keep your style, only without the bending of glass.

Turning Bare on or off closes the window and opens it again. Leave Bare, at the top of the text Board, turns it off.

### Style

| Kind | What it is | Presets |
| --- | --- | --- |
| Monochrome | One colour in many shades | Ink, Cobalt (the default), Emerald, Violet, Rose |
| Two-tone | Two colours that share the work | Violet and lime, Navy and aqua, Blue and pink, Emerald and gold, Plum and mint |
| Pastel | Soft and light | Lilac, Sky, Pistachio, Blush, Butter |
| Gradient | Bold colour that runs from one into the other | Aurora, Ultraviolet, Lagoon, Cherry, Midnight |
| Metal | A brushed sheen | Steel, Gold, Rose gold, Space grey, Lavender |
| Glass | Bends what's behind it | Clear, Dusk, Meadow, Deep sea, Smoke |

High contrast stands apart, for reading.

**One you make yourself.** Press Adjust and drag the colour and strength sliders, and the whole window follows. Two-tone, gradient and glass have two colours, the others one. The text stays readable whatever you pick, because its shades are worked out from your colours.

A style changes the background, panels and buttons. A theme chosen before 0.5.7 opens as the preset nearest to it.

### Chart colours

The lanes, charts and readings have colours of their own, so a grey window can have bright lanes. They stay when the style changes.

| Kind | What it is | Presets |
| --- | --- | --- |
| Vivid | A clear colour for each reading | Spectrum, Neon, Tropic, Candy, Deep sea |
| Pastel | A light colour for each reading | Spectrum, Sherbet, Meadow, Dawn, Mist |
| Muted | A calm colour for each reading | Slate, Garden, Harbour, Heather, Clay |
| Two-tone | Two colours that take turns | Violet and lime, Blue and aqua, Blue and pink, Emerald and gold, Pink and mint |
| Gradient | Colours that run from one into the other | Aurora, Ultraviolet, Lagoon, Orchid, Lime and teal |
| Monochrome | One colour in many shades | Ink, Cobalt, Emerald, Violet, Rose |

**Follow the window** is the default. It gives vivid colours, and pastel ones in a pastel window.

**One you make yourself.** In vivid, pastel and muted each of the seven readings has a colour of its own. Pick the reading, then drag: processor, graphics, power, disk, network, memory, and frames and ping. Two-tone and gradient have two colours, monochrome one. Every kind has a strength slider too.

The colours are adjusted to the window behind them, so that they stay readable and apart from each other, also for colour-blind eyes. A resource has the same colour on every page. Orange always means lag, so the sliders leave it out.

### Font, icons and numbers

| Also adjustable | Choices |
| --- | --- |
| Font | The style's own, B612, Segoe UI, Bahnschrift, Verdana, Calibri, Cascadia Mono, Cambria, or any font on this PC |
| Icons | Pictures, tiles, two tones or lines |
| How a number shows its size | Bars, squares, gauges, heat map, rings, or just numbers |

## Mouse and keyboard

| Setting | Choices | Default |
| --- | --- | --- |
| Hold Ctrl for the average of the last | 10 or 30 seconds, 1, 2, 5 or 10 minutes | 30 seconds |
| Hold Alt for the percentile | p50, p95, p99, or your own from 1 to 99.9 | p95 |

What the two views show is on the [Board](board.md) page, under Averages and percentiles.

## Sorting

Click a column name in any table to sort by it, and click again to turn it round. The arrow on the left goes back to the usual order. LookyLook remembers the choice for each table.
