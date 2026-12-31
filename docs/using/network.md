[Documentation](../README.md) › [Using LookyLook](README.md)

# Network and devices at home

The Network page has three views: what each program on this PC is talking to, every device on your home network with how it is doing, and what your browser extensions send out.

## Programs on the network

There is one row per program, such as Chrome with the sites it is using, and a click opens each service. Names come from the lookups Windows already makes and from built-in lists of sites and address owners. Browsers often hide the site they visit, so some traffic is labelled by who owns the address, such as Cloudflare.

Beside a service's name it says what that service is, such as “Fastly: Delivers files for many websites”. The same words are in the Network panel on the Board and under Talking to on a program's own page. A name without them is usually a website's own address. For a company that serves many websites, LookyLook can't always tell which one it was.

**Addresses without a name** lists the busiest ones under it. Press the row, here or on a program's own page, for each address with what it received and sent. Right-click one to look it up or copy it. LookyLook keeps up to 20 for each program and minute. Minutes and hours from before 0.7.2 don't have them, and the row says so.

LookyLook's own row says why it connects: Cloudflare and Quad9 to check the internet when a ping gets lost, GitHub to look for a new version, and NVIDIA to look for newer graphics drivers.

## Devices at home

It is off until you press **Look for devices**, and it works only on the network where you switched it on, recognised by the router's hardware address. It needs no router login and never asks for one.

| Group | What is in it |
| --- | --- |
| Needs a look | Weak, dropping, or with a port open to the internet |
| New here | Not seen before on this network |
| Connected | Answering now |
| Not connected | Known, but silent |

It recognises routers, network boxes, computers, laptops, phones, tablets, watches, TVs, consoles, speakers, printers, cameras, network drives and smart home devices.

For each device you can give it a name, mark it as known, ask to be told when it drops off, open its own page, or forget it.

### How it works

| Question | Answer |
| --- | --- |
| How often does it look? | Every address about every 5 minutes, found devices once a minute, or every 4 seconds while the page is open |
| When is a device gone? | After two failed rounds, about a minute and a half. Phones and laptops sleep, so they get 10 minutes |
| Can a device hide by ignoring pings? | No. Windows is told to ask for its hardware address again, which every connected device has to answer |
| How is health judged? | Answer time against its own usual, missed checks, and drops in a day |
| What if the router is weak? | Then the devices are not blamed. The line at the top shows whether PC to router or router to internet is the weak part |
| Where do names come from? | What devices announce (Bonjour, UPnP, Windows names), the router's name list, and a built-in register of makers |
| How big a network? | About 1,000 addresses |

If the router shares its status through UPnP, LookyLook reads whether the internet is up, how much everyone at home uses, and which ports devices opened to the internet. It only reads.

### What it warns about

- a new device
- a port newly opened to the internet
- a different device answering as your router
- an always-on device that stops answering, if you asked to be told

### What it does not do

- It keeps no record of when phones, tablets, watches and laptops come and go.
- It cannot see how much each device downloads, since only the router sees that.
- It cannot see guest networks or anything behind a second router.
- A phone in deep sleep can be missed until it wakes.

## Browser extensions

This view shows which extensions in Firefox send data out, so that one that copies the pages you open stands out. It works without anything extra, and knows more with LookyLook's add-on for Firefox. Other browsers are not read.

|  | Without the add-on | With the add-on |
| --- | --- | --- |
| How it knows | Compares the addresses in each extension's code with where Firefox sent data in the last 24 hours | Firefox names the extension behind each request |
| What it says | Probably | For certain, with the number of requests and the bytes sent |
| Where it stops | It can't tell when Firefox looks up site names privately (DNS over HTTPS), when two extensions name the same address, or when the code names too many | A live connection (WebSocket) can't be measured, and a script that an extension puts in a page can look like the page itself |

### Connect the add-on

1. Get `lookylook-firefox.xpi`, or zip the files in [addon/firefox](../../addon/firefox).
2. Type `about:debugging#/runtime/this-firefox` in Firefox's address bar, press **Load Temporary Add-on** and pick the file.
3. Click its icon and press **Connect to LookyLook**. Then press **Allow** in this view, if both show the same code.

Mozilla hasn't signed the add-on yet, so Firefox drops it when it closes.

### What it raises

| Level | It says | When |
| --- | --- | --- |
| Important | Sends a page's worth of data when you open a site | It sent something after at least half of the sites you opened, and at least four, typically 8 KB or more |
| Take a look | Reports to its maker when you open a site | The same, but smaller |
| Take a look | Tells someone which sites you visit | The site's name was in the address it called, on three sites or more |
| Take a look | Sent a lot | 5 MB or more to one place since Firefox started |
| Take a look, without the add-on | Has probably sent a lot | It can read every site, and at least 2 MB went to an address that only its code names, more than came back |

Update checks, block lists and sync count as normal and are never raised. **I know this** silences one extension for one destination. If it starts sending somewhere else, that is raised again. Everything raised is on the [Flags](flags-and-windows-log.md) page too.

What was in the data stays unknown. The add-on sees who sent it, where to, when and how much. Private windows are only seen if you allow that for the add-on in Firefox.
