'use strict';
// What a service is, in a few plain words, one line each: the name as SiteOf in
// internal/know/sites.go gives it, then what it is. A test there checks that every
// name in its lists has a line here. Any other name is a site's own, and says
// nothing unless it has a line too. Where only the owner of an address is known,
// the text has to leave room for the sites that rent it.
const NAMES = new Map(`
YouTube|Google's video site
Google|Search, sign-in, fonts and maps, and sites on Google's servers
Google ads and tracking|Shows ads and counts visits on many websites
Ads and tracking|Companies that show ads or follow visits across websites
Microsoft|Windows, Office and Edge, and sites on Microsoft's servers
Teams|Microsoft's chat and meetings
Steam|Valve's game store and downloads
Battle.net|Blizzard's games and launcher
Wowhead|World of Warcraft database and guides
CurseForge|Game add-ons and mods, by Overwolf
Discord|Voice and text chat
Twitch|Live video, owned by Amazon
Netflix|Films and series
Spotify|Music and podcasts
Reddit|Discussion site
Meta|Facebook, Instagram and Threads, also their buttons on other sites
WhatsApp|Messages and calls, owned by Meta
X|The social network that was Twitter
TikTok|Short videos
LinkedIn|Network for work and jobs, owned by Microsoft
GitHub|Where programs' code and downloads are kept
Claude|Anthropic's AI assistant
ChatGPT|OpenAI's AI assistant
Slack|Chat for work
Notion|Notes and documents
Atlassian|Jira, Confluence and Trello, tools for teams
Figma|Design tool in the browser
Zoom|Video meetings
Telegram|Messages and calls
NVIDIA|Graphics drivers and the NVIDIA app
Logitech|Software for Logitech mice and keyboards
Apple|iCloud, iTunes and Apple's other services
Mozilla|The makers of Firefox: updates, add-ons, sync
Epic Games|Game store and Fortnite
EA|Electronic Arts' games and launcher
Riot Games|League of Legends, Valorant and their launcher
Ubisoft|Ubisoft's games and launcher
Adobe|Adobe's programs, and fonts and visit counts on other sites
Dropbox|File storage and sync
Amazon|The shop and Prime Video
Amazon cloud|Servers that many websites and apps rent from Amazon
Akamai|Delivers files and video for many websites
Cloudflare|Delivers and protects many websites
Fastly|Delivers files for many websites
DigitalOcean|Servers that websites and apps rent
Vultr|Servers that websites and apps rent
Oracle cloud|Servers that websites and apps rent from Oracle
Quad9|Looks up website addresses and blocks known bad ones
LM Studio|Runs AI models on your own PC
Hugging Face|Library of AI models
Certificate checks|Checks that a secure site or a signed program is genuine
Your own network|Your router and devices at home, not the internet
Addresses without a name|The PC never saw a name, and the owner isn't in LookyLook's list
mozgcp.net|Mozilla's own services for Firefox, on Google's servers
firefox-portal-detection.com|Firefox checking that the internet works
fastly-edge.com|Fastly. Firefox uses it to keep your address from the service it asks
clearurls.xyz|Rules for the ClearURLs browser extension
duckduckgo.com|Search engine
nordvpn.com|The VPN provider
restedxp.com|Leveling guides for World of Warcraft
`.trim().split('\n').map(l => l.split('|')));
// A service's name with what it is, for the lists that show one service a line
const siteName = s => { const w = NAMES.get(s); return add(el('span', 'sn'), el('span', '', s), w ? el('small', '', w) : null); };
