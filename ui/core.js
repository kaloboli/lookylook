'use strict';
// Shared state and small tools. The page redraws once a second at most: a
// monitor must never be the reason for lag.

const $ = s => document.querySelector(s), $$ = s => [...document.querySelectorAll(s)];
const S = {
  apps: {}, inc: new Map(), flags: new Map(), events: new Map(), src: new Map(), set: {}, pc: {}, auto: false,
  ring: [], pts: [], last: null, span: 300, since0: null, live: true, view: [0, 0], pin: null, pinTick: null, sel: null, hover: null,
  open: null, page: 'board', filter: '', lagTab: 'recent', conns: new Map(), day: [], order: [], orderAt: 0, demo: false,
  look: 'lanes', lens: null, who: null, score: null, off: new Set(), winOpen: false, netOpen: new Set(), smooth: new Map(),
};
function store(k, v) { try { if (v === undefined) return JSON.parse(localStorage.getItem('bb.' + k)); localStorage.setItem('bb.' + k, JSON.stringify(v)); } catch { return null; } }

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) e.textContent = text;
  return e;
}
function add(p, ...c) { for (const x of c.flat()) if (x != null) p.append(x); return p; }
function btn(cls, text, fn) { const b = el('button', cls, text); b.onclick = fn; return b; }
const inet = t => t.pn === -1 && t.p2 > 0 ? t.p2 : t.pn; // the second address is asked while the first is silent
// While pings go unanswered only every fifth second is asked, so the seconds between keep the last answer.
let askedAt = null; const lately = t => { if (inet(t) !== -2) askedAt = t; else if (askedAt && t.t >= askedAt.t && t.t - askedAt.t < 8000) return inet(askedAt); return inet(t); };
const css = n => getComputedStyle(document.documentElement).getPropertyValue(n).trim();
// A colour that fades downwards, for the area under a line.
const fade = (g, c, y0, y1, a, b = 0) => { const f = g.createLinearGradient(0, y0, 0, y1); f.addColorStop(0, `color-mix(in srgb,${c} ${a * 100}%,transparent)`); f.addColorStop(1, `color-mix(in srgb,${c} ${b * 100}%,transparent)`); return f; };
// A reading's own colour, close enough to the text colour to be read at any size.
const tone = c => `color-mix(in oklab,${c} ${css('--tone')},${css('--ink')})`;
// A bar with a round top, once it's wide enough to see.
const bar = (g, x, y, w, h) => { if (w < 4 || h < 2) return g.fillRect(x, y, w, h); g.beginPath(); g.roundRect(x, y, w, h, [Math.min(4, w / 2.4, h), Math.min(4, w / 2.4, h), 0, 0]); g.fill(); };
const face = (px, w) => `${w || 400} ${(px * (+css('--fs') || 1)).toFixed(1)}px ${css('--font')}`; // for canvases, which don't inherit
const two = n => String(n).padStart(2, '0');
function clock(t, sec = true) { const d = new Date(t); return two(d.getHours()) + ':' + two(d.getMinutes()) + (sec ? ':' + two(d.getSeconds()) : ''); }
const sameDay = (a, b) => new Date(a).toDateString() === new Date(b).toDateString();
function when(t) {
  if (sameDay(t, Date.now())) return clock(t, false);
  return new Date(t).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }) + ' ' + clock(t, false);
}
function ago(v) {
  const s = Math.max(0, Math.round(v / 1000));
  if (s < 60) return s + ' s';
  if (s < 3600) return Math.round(s / 60) + ' min';
  if (s < 86400) { const h = Math.floor(s / 3600), m = Math.round(s % 3600 / 60); return h + ' h' + (m ? ' ' + m + ' min' : ''); }
  return Math.round(s / 86400) + (s < 129600 ? ' day' : ' days');
}
const dur = v => { const s = Math.round(v / 1000), m = Math.floor(s / 60); return s < 60 ? s + ' s' : s < 3600 ? m + ' min' + (s % 60 ? ' ' + s % 60 + ' s' : '') : ago(v); };
function bytes(v) {
  if (v >= 1e12) return (v / 1e12).toFixed(1) + ' TB';
  if (v >= 1e9) return (v / 1e9).toFixed(1) + ' GB';
  if (v >= 1e7) return Math.round(v / 1e6) + ' MB';
  if (v >= 1e6) return (v / 1e6).toFixed(1) + ' MB';
  if (v >= 1e3) return Math.round(v / 1e3) + ' KB';
  return Math.round(v || 0) + ' B';
}
const rate = v => bytes(v) + '/s';
const mb = v => v >= 1000 ? (v / 1024).toFixed(1) + ' GB' : Math.round(v || 0) + ' MB';
const ms = v => v >= 10000 ? Math.round(v / 1000) + ' s' : v >= 1000 ? (v / 1000).toFixed(1) + ' s' : v >= 10 ? Math.round(v) + ' ms' : (+v || 0).toFixed(1) + ' ms';
const pct = v => (v >= 10 ? Math.round(v) : (Math.round((v || 0) * 10) / 10)) + '%';
const watt = v => (v >= 10 ? Math.round(v) : (Math.round((v || 0) * 10) / 10)) + ' W';
const temp = v => Math.round(v) + ' °C';
const kwh = j => { const w = j / 3600; if (w > 0 && w < 1) return 'under 1 Wh'; return w >= 1000 ? (w / 1000).toFixed(w >= 1e4 ? 1 : 2) + ' kWh' : Math.round(w) + ' Wh'; };
const money = j => S.set.price > 0 ? S.set.money + (j / 3.6e6 * S.set.price).toFixed(2) : '';
const app = id => S.apps[id] || { id, name: 'Unknown program', exe: '' };
const isWin = id => { const a = app(id); return a.kind === 'windows' || a.kind === 'service'; };
const FELT = new Set(['stutter', 'freeze', 'hang', 'net', 'restart']);
const cap = s => s.charAt(0).toUpperCase() + s.slice(1), low = s => s.charAt(0).toLowerCase() + s.slice(1);

// One colour per resource, everywhere. The order is the one that stays apart for colour-blind eyes.
const RES = {
  c: { name: 'Processor', col: '--r-c', fmt: pct, of: a => a.c || 0, icon: 'cpu', full: () => 100 },
  g: { name: 'Graphics card', short: 'Graphics', col: '--r-g', fmt: pct, of: a => a.g || 0, icon: 'gpu', full: () => 100 },
  p: { name: 'Power', col: '--r-p', fmt: watt, of: a => a.e || 0, icon: 'power', full: t => Math.max(120, (t.cw || 0) + (t.gw || 0)) },
  d: { name: 'Disk', col: '--r-d', fmt: rate, of: a => (a.r || 0) + (a.w || 0), icon: 'disk', full: () => 5e7 },
  n: { name: 'Network', col: '--r-n', fmt: rate, of: a => (a.i || 0) + (a.o || 0), icon: 'net', full: () => 5e6 },
  m: { name: 'Memory', col: '--r-m', fmt: mb, of: a => a.m || 0, icon: 'mem', full: t => t.mt || 1 },
};
const RK = Object.keys(RES);

async function api(path, body) {
  const r = await fetch(path, body ? { method: 'POST', headers: { 'X-LookyLook': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) } : undefined);
  if (r.status === 401) { location.reload(); throw new Error('signed out'); }
  if (!r.ok) throw new Error((await r.text()).trim() || 'Something went wrong');
  return r.status === 204 ? null : r.json();
}
let toastT;
function toast(t, undo) {
  const e = $('#toast'); e.replaceChildren(document.createTextNode(t));
  if (undo) { const b = btn('', 'Undo', () => { e.hidden = true; undo(); }); e.append(b); }
  e.hidden = false; clearTimeout(toastT); toastT = setTimeout(() => e.hidden = true, Math.max(undo ? 8000 : 4200, t.length * 65));
}

// ---------- pictures ----------
const GLYPH = {
  chev: 'M6 3l5 5-5 5', box: 'M2.500 3h11v3h-11zM3.500 6v7h9V6M6.500 8.800h3', unbox: 'M3.500 7.500V13h9V7.500M8 10V2.500M5 5.500l3-3 3 3', up: 'M8 13V3M4 7l4-4 4 4', back: 'M3 6h6.500a3.500 3.500 0 0 1 0 7H6M6 3L3 6l3 3',
};
function svg(d, w = 1.6, cls) {
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  s.setAttribute('viewBox', '0 0 16 16'); s.setAttribute('aria-hidden', 'true'); if (cls) s.setAttribute('class', cls);
  const p = document.createElementNS(s.namespaceURI, 'path');
  for (const [k, v] of Object.entries({ d, fill: 'none', stroke: 'currentColor', 'stroke-width': w, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })) p.setAttribute(k, v);
  s.append(p); return s;
}
const chev = open => { const s = svg(GLYPH.chev, 1.8, 'chev' + (open ? ' dn' : '')); return s; };
const noIcon = new Set();
const letterOf = a => (a.name || '?').replace(/^(Microsoft|Windows|Google|NVIDIA) (?=\w)/, '').charAt(0).toUpperCase();
function icon(id, lane) {
  const e = el('span', 'ic');
  if (id === '#win') { e.append(art('win')); return e; }
  if (!id) { e.classList.add('lane-ic'); e.append(art(ART[lane] ? lane : 'intr')); return e; }
  const a = app(id);
  e.dataset.app = id;
  const letter = () => { e.classList.remove('pic'); e.textContent = letterOf(a); };
  if (a.icon && !noIcon.has(id)) {
    const i = new Image(); i.alt = ''; i.src = '/icon/' + id + '.png';
    i.onerror = () => { noIcon.add(id); letter(); };
    e.classList.add('pic'); e.append(i);
  } else letter();
  return e;
}
function sevIcon(n) {
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  s.setAttribute('viewBox', '0 0 18 18'); s.setAttribute('class', 'sev'); s.setAttribute('role', 'img');
  s.setAttribute('aria-label', ['Routine', 'Worth knowing', 'Take a look', 'Important'][n]);
  const c = [css('--line2'), css('--ink3'), css('--warnf'), css('--bad')][n];
  const mk = (t, a) => { const x = document.createElementNS(s.namespaceURI, t); for (const k in a) x.setAttribute(k, a[k]); s.append(x); };
  if (n >= 3) mk('path', { d: 'M6 1h6l5 5v6l-5 5H6l-5-5V6z', fill: c }); else if (n === 2) mk('path', { d: 'M9 1.5l8 14.5H1z', fill: c, 'stroke-linejoin': 'round' }); else mk('circle', { cx: 9, cy: 9, r: n ? 7 : 3, fill: n ? 'none' : c, stroke: c, 'stroke-width': 1.6 });
  if (n) { const k = n === 1 ? c : css(n === 2 ? '--onwarn' : '--onbad'); mk('path', { d: n === 1 ? 'M9 8.3v4M9 5.6v.1' : n === 2 ? 'M9 6.8v4M9 13.2v.1' : 'M9 4.8v5M9 12.6v.1', stroke: k, 'stroke-width': 1.9, 'stroke-linecap': 'round' }); }
  return s;
}
function conf(c) {
  const n = { strong: 3, likely: 2, guess: 1 }[c] || 1, e = el('span', 'conf');
  e.title = 'How well the evidence fits';
  for (let i = 0; i < 3; i++) e.append(el('i', i < n ? 'f' : ''));
  e.append(document.createTextNode({ strong: 'Strong match', likely: 'Likely', guess: 'Best guess' }[c]));
  return e;
}
function swatch(k) { const i = el('i', 'swatch'); i.style.background = `var(${RES[k].col})`; return i; }

// ---------- amounts ----------
// A number and how much that is of the most there could be. How it shows is a
// matter of taste (Settings, Readings), so this only says how full the cell is.
function level(e, f) { f = f < .02 ? 0 : Math.min(1, f); const v = f.toFixed(2); if (e.lv === v) return; e.lv = v; e.style.setProperty('--v', v); e.style.setProperty('--q', Math.sqrt(f).toFixed(2)); e.classList.toggle('on', f > 0); }
function amount(text, f, res, cls) { const e = el('span', 'amt' + (cls ? ' ' + cls : '')); e.append(document.createTextNode(text)); e.style.setProperty('--c', `var(${RES[res].col})`); level(e, f); return e; }

// hover card: the real icon, enlarged
let cardT;
document.addEventListener('pointerover', e => {
  const t = e.target.closest && e.target.closest('[data-app]');
  clearTimeout(cardT);
  if (!t) { $('#card').hidden = true; return; }
  cardT = setTimeout(() => {
    if (!t.isConnected) return;
    const a = app(t.dataset.app), c = $('#card');
    c.replaceChildren(icon(a.id));
    delete c.firstChild.dataset.app;
    const d = el('div');
    add(d, el('b', '', a.name), el('small', '', signText(a)), a.exe && a.exe !== a.name ? el('small', '', a.exe) : null);
    if (a.svc) d.append(el('small', '', 'Services: ' + a.svc));
    const x = S.last && (S.last.a || []).find(p => p.k === a.id);
    if (x) d.append(el('small', '', (x.n > 1 ? x.n + ' processes, ' : '') + mb(x.m || 0) + ' memory'));
    c.append(d); c.hidden = false;
    const r = t.getBoundingClientRect(), h = c.offsetHeight;
    c.style.left = Math.min(innerWidth - 312, Math.max(8, r.right + 12)) + 'px';
    c.style.top = Math.min(innerHeight - h - 8, Math.max(8, r.top + r.height / 2 - h / 2)) + 'px';
  }, 130);
});
document.addEventListener('scroll', () => { $('#card').hidden = true; }, true);
function signText(a) {
  if (a.signed === 1) return 'Signed by ' + (a.signer || 'a known publisher');
  if (a.signed === 2) return 'No publisher signature';
  if (a.signed === 3) return 'Signature broken: the file was altered';
  return a.kind === 'windows' || a.kind === 'service' ? 'Part of Windows' : 'Publisher not checked';
}

// ---------- drawing ----------
function niceMax(v) { if (!(v > 0)) return 1; const p = Math.pow(10, Math.floor(Math.log10(v))); for (const m of [1, 1.5, 2, 3, 4, 5, 6, 8, 10]) if (v <= m * p) return m * p; return v; }
function median(a) { a = a.slice().sort((x, y) => x - y); return a[a.length >> 1] || 1000; }
function fit(c) { // size a canvas to its box, sharp on any screen
  const r = c.getBoundingClientRect(), d = window.devicePixelRatio || 1; if (!r.width || !r.height) return null;
  const w = Math.round(r.width * d), h = Math.round(r.height * d);
  if (c.width !== w || c.height !== h) { c.width = w; c.height = h; }
  const g = c.getContext('2d'); g.setTransform(d, 0, 0, d, 0, 0); g.clearRect(0, 0, r.width, r.height); g.font = face(11);
  return { g, w: r.width, h: r.height, left: r.left, top: r.top };
}
function timeAxis(g, v0, v1, w, y) {
  const span = v1 - v0, steps = [10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400, 172800, 432000];
  const st = (steps.find(s => span / 1000 / s <= Math.max(3, w / 100)) || 864000) * 1000, off = new Date(v0).getTimezoneOffset() * 60000;
  g.fillStyle = css('--ink3'); g.textBaseline = 'middle'; g.textAlign = 'center';
  for (let t = Math.ceil((v0 - off) / st) * st + off; t <= v1; t += st) {
    const x = (t - v0) / span * w; if (x < 24 || x > w - 24) continue;
    g.fillText(st >= 86400000 ? new Date(t).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric' }) : clock(t, st < 60000), x, y);
  }
}
const unanswered = i => !!i.causes[0] && i.causes[0].kind === 'unanswered'; // on record, but it wasn’t lag
function lagBands(g, v0, v1, w, y0, y1, strong) {
  for (const i of S.inc.values()) {
    if (!isLag(i) || i.t1 < v0 || i.t0 > v1) continue;
    const x = Math.max(0, (i.t0 - v0) / (v1 - v0) * w), b = Math.max(2, (i.t1 - v0) / (v1 - v0) * w - x);
    g.fillStyle = css('--lag'); g.globalAlpha = strong ? strong(i) : .2; if (g.globalAlpha > 0) g.fillRect(x, y0, b, y1 - y0);
  }
  g.globalAlpha = 1;
}
// fold everything that belongs to Windows itself into one row, unless a part of it stands out
function foldWindows(list, weigh, limit) {
  const win = list.filter(a => isWin(a.k)), tot = list.reduce((s, a) => s + weigh(a), 0) || 1;
  const big = new Set(win.filter(a => weigh(a) / tot >= limit).map(a => a.k)), rest = win.filter(a => !big.has(a.k));
  if (rest.length < 3) return { list, rest: [] };
  return { list: list.filter(a => !isWin(a.k) || big.has(a.k)), rest };
}
