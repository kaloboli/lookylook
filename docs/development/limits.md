[Documentation](../README.md) › [Development](README.md)

# Limits and pitfalls

The largest limit is testing: most readings were built and tested with stand-ins, not on many real PCs. Treat the first run of each version as part of its testing.

## What it cannot do

| Limit | Why |
| --- | --- |
| Records on Windows only | Every reading is written against Windows. Linux and Mac run the demo |
| Graphics temperature, power and clock need an NVIDIA card | They come from NVIDIA's own library. Load and memory work for every card |
| Processor temperature needs Core Temp or AIDA64 running | Windows gives none without a driver in its core. Reading it alone would mean installing a signed one |
| Watts per program are estimates | No PC measures them |
| Some websites show only an owner, such as Cloudflare | Browsers hide the name |
| No download figures per device at home | Only the router knows |
| Browser extensions in Firefox only | Chrome doesn't show one extension's requests to another |
| The Firefox add-on has to be loaded again after every restart of Firefox | Firefox keeps only add-ons that Mozilla has signed, and this one isn't yet |
| Can be seen on the same PC only | By design, see [Privacy and safety](../how-it-decides/privacy.md) |
| The mini window can't show over a game in exclusive fullscreen | Windows lets nothing on top of it. Borderless works |
| Hot graphics memory on a cool chip isn't reported | NVIDIA raises the same flag for it, but LookyLook can't read that temperature |
| Windows doesn't know the publisher | There is no Windows certificate, so SmartScreen warns on the first start. Updates are signed with a key of their own |

## Not yet tried for real

- What 0.6.7 and 0.7.2 set aside as normal use. Check first: whether anything you did feel ends up there
- Processor watts from the Windows energy counters
- Router recognition across many models
- The readings and switches of the rebuilt Tuning. Check first: the SSD's link speed, the power limit, the network card's settings, and Undo of the two power plan switches
- Processor temperature from Core Temp and AIDA64. Check first: whether it shows up in brackets after Processor
- The Firefox add-on through days of ordinary browsing. Check first: whether anything harmless gets raised
- Arranging the Board with a real mouse, at the window's usual size
- Bare on a PC with a graphics card. Check first: how much memory it saves there
- Telling lost pings from an outage on a real connection. Check first: that pings dropped on the way raise nothing, and that pulling the network cable is still reported

## Traps for whoever works on it

| Trap | What to know |
| --- | --- |
| A test copy left running | Copies share port 47811, so the next one looks broken. Close it first |
| `TestNoFalseAlarms` under Wine | Fails in its clean-up only. That is Wine, not LookyLook |
| No network adapters under Wine | The normal build finds none there. That is Wine too |
| Memory measured once | Go holds on to memory after a large question. Measure several times |
| Previews of styles and icons | They inherit the chosen style unless their styles are scoped |
| Lost pings | They take 950 ms to show, so pings must stay aligned to the second |
| A connection that opens | It doesn't prove that the internet works. A VPN or virus scanner on the PC can open it. Wait for the first answer from the far end |
| BIOS steps | They first came without a word about BitLocker. A test now guards this |
| A setting that can't be read | It is unknown, not right |
| Bright yellow or green on white | Turns muddy once it is dark enough to read as text. So a style has one accent for filled areas and another for text |
| Going back to 1.5 | Keeps the data, but forgets what was archived |
| Wine stops with “double free” | Some environment variables upset it. win.sh starts it with a clean set |
| fit.js says “column cut: Program” | A false alarm, in every style |
| Old theme names | They still arrive from older versions. Keep the list in ui/early.js that turns each into a preset |
| Version numbers | 0.5.6 is newer than 1.5.5. `win_moved.go` gives the old numbers their place in the count |
| A function name used twice in the page | All files in ui/ share one scope, so the second one replaces the first without a word. Search before naming one |
| Other extensions' requests in Firefox | webRequest hides them. proxy.onRequest shows them, with the sender and the headers |
| management.getAll in Firefox | Fails while another extension is starting. Ask again a moment later |
| Start options for the window | The window ignores WebView2's environment variable for them, so `win_options.go` passes them. They only count once the old Edge process has gone |
