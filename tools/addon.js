// Replays browsing through the add-on's judgement: node tools/addon.js
const { Watch, domainOf, nearby } = require('../addon/firefox/watch.js');
let bad = 0;
const is = (n, a, b) => { const ok = JSON.stringify(a) === JSON.stringify(b); if (!ok) bad++; console.log(ok ? 'ok  ' : 'BAD ', n, ok ? '' : `got ${JSON.stringify(a)}, wanted ${JSON.stringify(b)}`); };
let seed = 7; const rnd = () => (seed = seed * 16807 % 2147483647) / 2147483647;

// Two hours: a page every 5 to 95 s on some of 40 sites. Each extension is asked every second.
function day(ext, hours = 2) {
  const w = new Watch(); let next = 0, site = '', at = 0;
  const T = 1.8e12;
  for (let s = 0; s < hours * 3600; s++) {
    const t = T + s * 1000;
    if (s >= next) { site = `site${Math.floor(rnd() * 40)}.com`; at = s; next = s + 5 + rnd() * 90; w.page(site, t); }
    ext((u, up = 0) => w.sent('x', new URL(u), up, t + 500), { s, since: s - at, site });
  }
  return w.list()[0];
}
const what = r => r && r.what;
is('copies every page', what(day((send, p) => p.since === 1 && send('https://api.phia.com/log', 30000 + rnd() * 90000))), 'pages');
is('copies most pages, late', what(day((send, p) => p.since === 6 && rnd() < .7 && send('https://api.phia.com/log', 60000))), 'pages');
is('reports each address', what(day((send, p) => p.since === 1 && send('https://t.spy.com/e', 300))), 'follows');
is('address in the query', what(day((send, p) => p.since === 1 && send(`https://t.spy.com/e?u=${encodeURIComponent('https://' + p.site + '/a')}`))), 'names');
is('polls every 5 s', what(day((send, p) => p.s % 5 === 0 && send('https://sync.com/p', 200))), 'quiet');
is('polls every 60 s', what(day((send, p) => p.s % 60 === 0 && send('https://sync.com/p', 20000))), 'quiet');
is('telemetry each 5 min', what(day((send, p) => p.s % 300 === 0 && send('https://sync.com/p', 2000))), 'quiet');
is('fetches lists', what(day((send, p) => p.s % 600 === 0 && send('https://lists.org/easylist.txt'))), 'quiet');
is('icon for each site, no names', what(day((send, p) => p.since === 1 && send('https://cdn.com/icon.png'))), 'quiet');
is('works on two shops only', what(day((send, p) => p.since === 2 && +p.site.match(/\d+/)[0] < 2 && send('https://coupons.com/c', 40000))), 'quiet');
is('a backup', what(day((send, p) => p.s === 900 && send('https://backup.com/u', 9e6))), 'heap');
is('your router', day((send, p) => p.since === 1 && send('http://192.168.1.1/x', 50000)), undefined);
is('domain', ['a.b.co.uk', 'x.y.z.com', '8.8.8.8', 'com.'].map(domainOf), ['b.co.uk', 'z.com', '8.8.8.8', 'com']);
is('nearby', ['localhost', '10.0.0.1', '172.20.1.1', '172.40.1.1', '[::1]', 'x.com'].map(nearby), [true, true, true, false, true, false]);
{ // a restart keeps the verdict and none of the sites
  const w = new Watch(); for (let i = 0; i < 9; i++) { w.page(`private${i}.com`, 1e12 + i * 6e4); w.sent('x', new URL('https://phia.com/a'), 5e4, 1e12 + i * 6e4 + 900); }
  w.list(); const k = JSON.stringify(w.keep());
  is('sites are not kept', k.includes('private'), false);
  is('verdict is kept', new Watch(JSON.parse(k)).list()[0].what, 'pages');
}
process.exit(bad ? 1 : 0);
