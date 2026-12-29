'use strict';
const $ = i => document.getElementById(i);
function el(tag, cls, ...kids) { const e = document.createElement(tag); if (cls) e.className = cls; e.append(...kids.filter(k => k != null)); return e; }
const size = b => b >= 1 << 20 ? (b / (1 << 20)).toFixed(b >= 10 << 20 ? 0 : 1) + ' MB' : b >= 1024 ? Math.round(b / 1024) + ' KB' : b + ' B';
const button = (text, m) => { const b = el('button', '', text); b.onclick = async () => draw(await browser.runtime.sendMessage(m)); return b; };

const TELL = {
  pages: r => [`Sends a page’s worth of data when you open a site`, `It did so on ${r.sites} of the ${r.open} sites you opened, about ${size(r.size)} each time, to ${r.to}. That is how an extension that copies your pages behaves.`],
  follows: r => [`Reports to its maker when you open a site`, `It did so on ${r.sites} of the ${r.open} sites you opened, about ${size(r.size)} each time, to ${r.to}. That is enough for the address of the page, not for the page itself.`],
  names: r => [`Tells ${r.to} which sites you visit`, `The name of the site was in the address it called, on ${r.sites} sites.`],
  heap: r => [`Sent ${size(r.size)} to ${r.to}`, `Not tied to the pages you open. Sync and backup look like this.`],
};
function card(r) {
  const [title, why] = TELL[r.what](r);
  return el('article', 's' + r.sev,
    el('div', 'rank', r.sev === 3 ? 'Important' : 'Take a look'),
    el('h2', '', r.name), el('p', '', title), el('p', 'dim', why),
    r.eg.length ? el('p', 'dim', 'For example on ' + r.eg.join(', ')) : null,
    r.x[0] === '?' ? el('p', 'dim', 'Firefox doesn’t say which one. Turn extensions off one at a time to find it.') : null,
    button('I know this', { what: 'known', k: r.k, on: true }));
}
function table(rows, back) {
  return el('table', '', ...rows.map(r => el('tr', '',
    el('td', '', r.name, el('div', 'dim', r.to)),
    el('td', '', r.up ? size(r.up) + ' sent' : 'Only fetches', el('div', 'dim', r.n === 1 ? 'once' : r.n + ' times'), back ? button('Watch again', { what: 'known', k: r.k, on: false }) : null))));
}
const fold = (title, ...k) => el('details', '', el('summary', '', title), ...k);

function draw(s) {
  const hot = s.rows.filter(r => r.sev > 1 && !r.known), known = s.rows.filter(r => r.known), calm = s.rows.filter(r => r.sev < 2 && !r.known);
  const who = new Set(hot.map(r => r.x)).size;
  $('head').textContent = who ? `${who} ${who === 1 ? 'extension stands' : 'extensions stand'} out` : 'Nothing stands out';
  const min = s.watching ? Math.round((Date.now() - s.watching) / 60000) : 0;
  $('sub').textContent = s.sites < 4 ? `Watching ${s.exts} extensions. Open at least 4 different sites, so there is a habit to see.`
    : `Watched ${s.exts} extensions on ${s.sites} sites, ${min < 1 ? 'less than a minute' : min < 60 ? min + ' min' : Math.round(min / 60) + ' h'} so far.`;
  $('list').replaceChildren(...hot.map(card),
    ...(calm.length ? [fold(`Looks normal: ${calm.length} ${calm.length === 1 ? 'destination' : 'destinations'}`, table(calm))] : []),
    ...(known.length ? [fold(`You know these: ${known.length}`, table(known, true))] : []));
  const f = {
    none: ['Works on its own. Connect it to LookyLook to get a flag there too.', ['Connect to LookyLook', 'connect']],
    off: ['LookyLook isn’t running on this PC.', ['Try again', 'connect']],
    old: ['Works on its own. Your LookyLook can’t connect to it yet: that comes with an update.', ['Try again', 'connect']],
    waiting: [`Open Browser in LookyLook and press Allow. The code there should be ${s.code}.`, ['Cancel', 'cut']],
    on: ['Connected to LookyLook.', ['Disconnect', 'cut']],
  }[s.link];
  $('foot').replaceChildren(f[0], el('div', '', button(f[1][0], { what: f[1][1] })));
}
browser.runtime.sendMessage({ what: 'state' }).then(draw, () => { $('head').textContent = 'Couldn’t read the list'; $('sub').textContent = 'Close this and open it again.'; });
