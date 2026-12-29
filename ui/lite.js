'use strict';
// ROUGH TRIAL: the Board as plain text, in place, every other second
const $ = s => document.querySelector(s), f = v => v >= 10 ? Math.round(v) : Math.round((v || 0) * 10) / 10, pct = v => f(v) + '%', w = v => f(v) + ' W', gb = v => v >= 1000 ? (v / 1024).toFixed(1) + ' GB' : Math.round(v || 0) + ' MB', rate = v => v >= 1e6 ? (v / 1e6).toFixed(1) + ' MB/s' : v >= 1e3 ? Math.round(v / 1e3) + ' KB/s' : Math.round(v || 0) + ' B/s', two = n => String(n).padStart(2, '0'), clock = t => { const d = new Date(t); return two(d.getHours()) + ':' + two(d.getMinutes()); };
const LANES = [['Processor', t => t.c, pct, 100], ['Graphics card', t => t.g, pct, 100], ['Processor power', t => t.cw, w, 0], ['Graphics power', t => t.gw, w, 0], ['Disk', t => t.da, pct, 100], ['Network', t => t.ni, rate, 0], ['Ping', t => t.pn, v => v < 0 ? 'lost' : f(v) + ' ms', 0], ['Memory', t => t.m / t.mt * 100, pct, 100]];
let apps = {}, lag = [], flags = [], hist = LANES.map(() => []);
function rows(id, data) { // changes cells in place and keeps the rows
  const t = $(id); while (t.rows.length > data.length) t.deleteRow(-1);
  data.forEach((r, i) => { const tr = t.rows[i] || t.insertRow(); r.forEach((v, j) => { let c = tr.cells[j]; if (!c) { c = tr.insertCell(); c.append(''); if (v[1]) c.className = v[1]; } if (c.firstChild.data !== v[0]) c.firstChild.data = v[0]; }); });
}
const bars = ' ▁▂▃▄▅▆▇█', line = (h, max) => { const m = max || Math.max(1, ...h); return h.map(v => bars[Math.max(0, Math.min(8, Math.round(v / m * 8)))]).join(''); };
const push = t => LANES.forEach((l, i) => { const h = hist[i]; h.push(Math.max(0, l[1](t) || 0)); if (h.length > 60) h.shift(); });
let n = 0;
function tick(t) {
  if (n++ % 5 === 0) push(t); if (document.hidden || n % 2) return;
  rows('#now', LANES.map((l, i) => [[l[0]], [l[2](l[1](t)), 'n'], [line(hist[i], l[3]), 's']]));
  const heavy = a => (a.c || 0) * 1.6 + (a.g || 0) * .8 + (a.m || 0) / 700;
  rows('#apps', [[['Program'], ['Processor', 'n'], ['Graphics', 'n'], ['Disk', 'n'], ['Network', 'n'], ['Memory', 'n']], ...(t.a || []).sort((a, b) => heavy(b) - heavy(a)).slice(0, 30).map(a => [[(apps[a.k] || {}).name || '?'], [pct(a.c), 'n'], [pct(a.g), 'n'], [rate((a.r || 0) + (a.w || 0)), 'n'], [rate((a.i || 0) + (a.o || 0)), 'n'], [gb(a.m), 'n']])]);
  rows('#net', (t.n || []).slice(0, 12).map(c => [[(apps[c.k] || {}).name || '?'], [c.s || c.h || c.a], [rate((c.i || 0) + (c.o || 0)), 'n']]));
}
function lists() { const l = lag.slice(-10).reverse(); rows('#lag', l.map(i => [[clock(i.t0)], [((i.causes[0] || {}).text || i.title).slice(0, 60)]])); rows('#flags', flags.slice(0, 10).map(x => [[clock(x.t)], [x.title]])); $('#head').textContent = l[0] ? `Last lag at ${clock(l[0].t0)}: ${(l[0].causes[0] || {}).text || l[0].title}` : 'No lag recorded'; document.title = $('#head').textContent + ' · LookyLook'; }
(async () => {
  const b = await (await fetch('/api/boot')).json(); for (const [k, a] of Object.entries(b.apps)) apps[k] = { name: a.name }; lag = (b.incidents || []).slice(-10); flags = b.flags || [];
  const to = b.last ? b.last.t : Date.now(); for (const t of await (await fetch(`/api/range?from=${to - 3e5}&to=${to}&n=60`)).json()) push(t); lists();
  const s = new EventSource('/api/stream'); s.onmessage = e => { const m = JSON.parse(e.data); if (m.k === 'tick') tick(m.d); else if (m.k === 'app') apps[m.d.id] = { name: m.d.name }; else if (m.k === 'incident') { lag = [...lag.filter(i => i.id !== m.d.id), m.d].slice(-10); lists(); } else if (m.k === 'flag') { flags = [m.d, ...flags.filter(x => x.id !== m.d.id)]; lists(); } };
})();
