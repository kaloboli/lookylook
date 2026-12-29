'use strict';
// What counts as a leak, and what is only noise. No browser calls in here, so
// tools/addon.js can replay hours of browsing through it.
//
// An extension that takes your pages gives itself away by its timing: it sends
// something each time you open a site, whatever the site. Update checks, lists
// and sync go by their own clock. So this counts how often sending follows a page.

const AFTER = 8000;        // sending this soon after a page opened counts as following it
const PAGE = 8 << 10;      // a page's text, compressed, is rarely smaller than this
const FEW = 4;             // sites, before anything is said about a habit
const HEAP = 5 << 20;      // sent without following pages, and still worth a look
const MAXROWS = 400, MAXSITES = 500;

const PAGESCRIPT = '?page';  // a script that an extension put in a page: Firefox doesn't say whose
const two = new Set(('co.uk org.uk ac.uk gov.uk me.uk com.au net.au org.au co.nz co.za com.br com.mx com.ar com.tr com.gr gov.gr edu.gr com.mt org.mt gov.mt com.cy com.pl co.il co.in co.jp ne.jp or.jp co.kr com.cn com.hk com.tw com.sg com.my co.id com.ua com.es com.pt github.io netlify.app vercel.app web.app pages.dev workers.dev herokuapp.com blogspot.com cloudfront.net').split(' '));

function domainOf(host) {
  const h = host.toLowerCase().replace(/^\[|\]$|\.$/g, ''), p = h.split('.');
  if (h.includes(':') || /^[\d.]+$/.test(h) || p.length < 3) return h;
  return p.slice(two.has(p.slice(-2).join('.')) ? -3 : -2).join('.');
}
const nearby = h => h === 'localhost' || h.endsWith('.localhost') || h.endsWith('.local') || /^(127|10|0)\.|^192\.168\.|^169\.254\.|^172\.(1[6-9]|2\d|3[01])\./.test(h) || /^\[(::1\]|f[cd]|fe80)/i.test(h);

class Watch {
  constructor(kept) {
    this.rows = new Map((kept?.rows || []).map(r => [r.x + ' ' + r.to, { ...r, sites: new Set(), named: new Set() }]));
    this.known = new Set(kept?.known || []);
    this.opened = new Map();   // site -> when last opened. Only ever in memory
    this.last = null;          // the page opened last
    this.t0 = this.t = 0;
    this.near = 0;             // ms that lay within reach of a page being opened
  }
  // The names of your sites are left out: they are gone when Firefox closes.
  keep() { return { known: [...this.known], rows: [...this.rows.values()].map(({ sites, named, now, ...r }) => r) }; }

  clock(t) {
    if (!this.t0) this.t0 = this.t = t;
    if (t <= this.t) return;
    if (this.last) this.near += Math.max(0, Math.min(t, this.last.t + AFTER) - Math.max(this.t, this.last.t));
    this.t = t;
  }
  page(site, t) {
    this.clock(t);
    this.last = { site, t };
    this.opened.delete(site);
    this.opened.set(site, t);
    if (this.opened.size > MAXSITES) this.opened.delete(this.opened.keys().next().value);
  }
  // x is who sent it, u the address as a URL, up the bytes in its body.
  sent(x, u, up, t) {
    if (!/^(https?|wss?):$/.test(u.protocol) || nearby(u.hostname)) return;
    this.clock(t);
    const to = domainOf(u.hostname), k = x + ' ' + to;
    let r = this.rows.get(k);
    if (!r) {
      if (this.rows.size >= MAXROWS) this.rows.delete([...this.rows].sort((a, b) => a[1].last - b[1].last)[0][0]);
      this.rows.set(k, r = { x, to, first: t, n: 0, up: 0, big: 0, live: 0, sites: new Set(), named: new Set() });
    }
    r.last = t; r.n++; r.up += up; r.big = Math.max(r.big, up);
    if (/^ws/.test(u.protocol)) r.live++;
    const w = r.now ||= { since: t, near: 0, far: 0, up: 0, per: new Map() };
    w.up += up;
    const p = this.last && t - this.last.t < AFTER ? this.last : null;
    if (p && p.site !== to) {
      let q = u.search + u.hash;
      try { q = decodeURIComponent(q); } catch { /* half an escape */ }
      if (q.toLowerCase().includes(p.site)) r.named.add(p.site);
    }
    if (!up) return;           // only asking for something: a list, a picture, an update
    if (!p) { w.far++; return; }
    w.near++;
    if (p.site === to) return; // it belongs to the site itself
    r.sites.add(p.site);
    w.per.set(p.site, Math.max(w.per.get(p.site) || 0, up));
  }

  judge(r) {
    const w = r.now, open = [...this.opened].filter(([s, t]) => s !== r.to && (!w || t >= w.since - AFTER)).length;
    let v = { sev: 1, what: 'quiet' };
    if (w && r.sites.size >= FEW && r.sites.size >= open / 2) {
      const out = Math.max(1, this.t - this.t0 - this.near);
      const steady = w.far / out * this.near;            // what a fixed clock would have sent in that time
      if (w.near > 3 * steady) {
        const size = [...w.per.values()].sort((a, b) => a - b)[w.per.size >> 1];
        v = size >= PAGE ? { sev: 3, what: 'pages', size } : { sev: 2, what: 'follows', size };
        v.sites = r.sites.size; v.open = Math.max(open, r.sites.size);
      }
    }
    if (v.sev < 3 && r.named.size >= FEW - 1) v = { sev: 2, what: 'names', sites: r.named.size, open: Math.max(open, r.named.size) };
    if (v.sev < 2 && w && w.up >= HEAP) v = { sev: 2, what: 'heap', size: w.up };
    // Once seen, a habit is remembered, also after a restart.
    if (v.sev > 1 && (!r.worst || v.sev >= r.worst.sev)) r.worst = { ...v, t: r.last };
    return v.sev > 1 ? v : r.worst || v;
  }
  list() {
    return [...this.rows.values()].map(r => {
      const v = this.judge(r), k = r.x + ' ' + r.to;
      return { k, x: r.x, to: r.to, first: r.first, last: r.last, n: r.n, up: r.up, big: r.big, live: r.live, ...v, t: r.last, known: this.known.has(k), eg: [...(v.what === 'names' ? r.named : r.sites)].slice(-4) };
    }).sort((a, b) => b.sev - a.sev || b.up - a.up);
  }
}
if (typeof module !== 'undefined') module.exports = { Watch, domainOf, nearby, PAGESCRIPT };
