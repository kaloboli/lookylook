'use strict';
// ---------- hold Ctrl for the lagging average, Alt for the percentile ----------
// Everything on the Board changes while the key is down and comes back when it's
// let go. The average looks back from every moment. The percentile is one level
// for the whole stretch shown: that share of the time it was there or better.
const CALM = { mode: null, apps: null, sites: null, src: new Map(), memo: new Map(), n: 0, at: 0 };
const calmSec = () => S.set.avg || 30, calmPct = () => S.set.pct || 95;
const howFar = s => s < 60 ? s + ' seconds' : s === 60 ? 'minute' : s / 60 + ' minutes';

// Nought means "no reading" for these. For frame rate and clock speed, low is the bad end.
const NONE0 = new Set(['ct', 'gt', 'gw', 'cw', 'gz', 'ck', 'fp', 'fm', 'fx', 'pw', 'vt', 'mt', 'cl']), LOWBAD = new Set(['fp', 'ck']), PINGS = new Set(['pn', 'pg']);
const FIELDS = ['c', 'cp', 'cm', 'ck', 'ct', 'd', 'dm', 'st', 'g', 'gt', 'gw', 'cw', 'pw', 'nt', 'ds', 'gz', 'v', 'vt', 'm', 'mt', 'cc', 'cl', 'hf', 'dr', 'dw', 'da', 'dl', 'ni', 'no', 'pg', 'pn', 'fp', 'fm', 'fx'];
// Percentiles of parts don't add up, so what is shown as a sum is summed first: power, both ways of the network, and the disk.
const fieldOf = (t, f) => { const v = f === 'pw' ? (t.gw || 0) + (t.cw || 0) : f === 'nt' ? (t.ni || 0) + (t.no || 0) : f === 'ds' ? (t.dr || 0) + (t.dw || 0) : f === 'pn' ? inet(t) : t[f]; return PINGS.has(f) ? (v == null || v === -2 ? null : v) : NONE0.has(f) && !v ? null : v || 0; };
const rank = (l, p) => l[Math.max(0, Math.min(l.length - 1, Math.ceil(p / 100 * l.length - 1e-9) - 1))]; // l is sorted

function rolling(src, from, sec) { // every tick replaced by the average of the seconds before it
  const out = [], sum = {}, cnt = {}, lost = {}, warm = new Map(); let old = 0, dd = ''; for (const f of FIELDS) sum[f] = cnt[f] = lost[f] = 0;
  const put = (t, s) => {
    for (const f of FIELDS) { const v = fieldOf(t, f); if (v == null) continue; if (v === -1 && PINGS.has(f)) lost[f] += s; else { sum[f] += s * v; cnt[f] += s; } }
    for (const d of t.kt || []) { const w = warm.get(d.n) || [0, 0]; w[0] += s * d.c; w[1] += s; warm.set(d.n, w); }
  };
  const skip = Math.max(1, Math.ceil(src.length / 1500));
  src.forEach((t, i) => {
    put(t, 1); if (t.dd && t.dm >= .5) dd = t.dd; while (src[old].t <= t.t - sec * 1000) put(src[old++], -1); if (t.t < from || (i % skip && i < src.length - 1)) return;
    const o = { t: t.t, ce: t.ce, dd, kt: [...warm].filter(w => w[1][1]).map(([n, w]) => ({ n, c: w[0] / w[1] })) }; for (const f of FIELDS) o[f] = cnt[f] ? Math.max(0, sum[f] / cnt[f]) : PINGS.has(f) ? (lost[f] ? -1 : -2) : 0; out.push(o);
  });
  return out;
}
function levelOf(src, p) { // one tick that holds the percentile of everything
  if (!src.length) return null; const o = { t: src[src.length - 1].t, ce: src.some(t => t.ce), kt: [] }, warm = new Map(); let worst = 0;
  for (const f of FIELDS) {
    const l = []; for (const t of src) { const v = fieldOf(t, f); if (v != null) l.push(v === -1 && PINGS.has(f) ? Infinity : v); } // a lost ping is worse than any slow one
    if (!l.length) { o[f] = PINGS.has(f) ? -2 : 0; continue; } l.sort((a, b) => a - b); const v = rank(l, LOWBAD.has(f) ? 100 - p : p); o[f] = v === Infinity ? -1 : v;
  }
  for (const t of src) { if (t.dm > worst && t.dd) { worst = t.dm; o.dd = t.dd; } for (const d of t.kt || []) { if (!warm.has(d.n)) warm.set(d.n, []); warm.get(d.n).push(d.c); } }
  for (const [n, l] of warm) o.kt.push({ n, c: rank(l.sort((a, b) => a - b), p) }); return o;
}

// The seconds behind a stretch. The live ones are here already, the rest is asked for once.
function calmSrc(v0, v1) {
  if (S.live && v1 - v0 <= 900e3 && S.last && v1 >= S.last.t) return S.ring; const wide = v1 - v0 > 72e5, r = wide ? 6e4 : S.live ? 5e3 : 1, key = Math.floor(v0 / r) + '-' + Math.floor(v1 / r), now = Date.now(); let e = CALM.src.get(key);
  if (!e) {
    CALM.src.set(key, e = { l: null }); const b = Math.round(v1), a = Math.round(wide ? v0 : Math.max(v0 - calmSec() * 1000, b - 72e5)); // past two hours the answer comes in minutes
    api(`/api/range?from=${a}&to=${b}&n=8000`).then(l => { e.l = l; if (CALM.mode) calmDraw(); }).catch(() => CALM.src.delete(key));
    if (CALM.src.size > 8) CALM.src.delete(CALM.src.keys().next().value);
  }
  if (e.l) CALM.had = { span: v1 - v0, l: e.l }; return e.l || (S.live && CALM.had && Math.abs(CALM.had.span - v1 + v0) < 2e3 ? CALM.had.l : null); // live, the last answer does until the next is here
}
function calmFor(v0, v1) { // { pts } or { level } for a stretch, or null while it's being read
  if (!CALM.mode) return null; const src = calmSrc(v0, v1); if (!src || !src.length) return null;
  const key = [CALM.mode, Math.round(v0), Math.round(v1), src[src.length - 1].t, src.length].join(); let r = CALM.memo.get(key); if (r) return r;
  r = CALM.mode === 'avg' ? { pts: rolling(src, v0 - 2000, calmSec()) } : { level: levelOf(src.filter(t => t.t >= v0 && t.t <= v1), calmPct()) };
  CALM.memo.set(key, r); if (CALM.memo.size > 12) CALM.memo.delete(CALM.memo.keys().next().value); return r;
}
const calmAt = (r, t) => !r ? null : r.level || (r.pts.length ? t == null ? r.pts[r.pts.length - 1] : closest(r.pts, t) : null);
// The reading the numbers show: under the pointer, at a rewound moment, or now. Over
// two hours the line is made of minutes, but these still come from the seconds.
const longView = () => S.view[1] - S.view[0] > 72e5;
function calmHere(at, hover) { return CALM.mode === 'avg' && !hover && longView() ? calmAt(calmFor(calmEnd() - 2000, calmEnd()), null) : calmAt(calmFor(...S.view), at); }
// the same two for a plain row of numbers; ok says which of them are known
function calmRow(s, step, ok) {
  if (!CALM.mode) return s; const known = i => !ok || ok[i];
  if (CALM.mode === 'pct') { const l = [...s].filter((v, i) => known(i)).sort((a, b) => a - b); return new Array(s.length).fill(l.length ? rank(l, calmPct()) : 0); }
  const n = Math.max(1, Math.round(calmSec() * 1000 / step)); let sum = 0, c = 0; return Array.from(s, (v, i) => { if (known(i)) { sum += v; c++; } if (i >= n && known(i - n)) { sum -= s[i - n]; c--; } return c ? Math.max(0, sum / c) : 0; });
}

// ---------- programs and their connections ----------
const calmEnd = () => S.open && S.inc.get(S.open) ? S.inc.get(S.open).t1 : S.sel ? S.sel[1] : S.pin ?? (S.live && S.last ? S.last.t : S.view[1]);
async function calmApps() {
  const now = Date.now(), pct = CALM.mode === 'pct', end = Math.round(calmEnd()), from = pct ? S.view[0] : end - calmSec() * 1000 + 1, to = pct ? Math.min(S.view[1], S.last ? S.last.t + 999 : now) : end + 999, n = ++CALM.n; CALM.at = now;
  try { const v = await api(`/api/calm?from=${Math.round(from)}&to=${Math.round(to)}${pct ? '&p=' + calmPct() : ''}`); if (n === CALM.n && CALM.mode) { CALM.apps = v.a; CALM.sites = v.n || {}; calmDraw(); } } catch { }
}
// One moment in full, with the calmed readings and programs in place of its own.
function calmMoment(t) { if (!CALM.mode || !t) return t; const c = calmHere(S.live && S.pin == null ? null : calmEnd()); return c && CALM.apps ? { ...t, ...c, t: t.t, a: CALM.apps } : t; }
function calmConns() { const out = []; for (const k in CALM.sites) { const a = (CALM.apps || []).find(x => x.k === k) || {}; for (const s in CALM.sites[k]) out.push({ k, s, a: '', ei: CALM.sites[k][s][0], eo: CALM.sites[k][s][1], ai: a.i || 0, ao: a.o || 0 }); } return out; }
const calmWhen = () => CALM.mode === 'avg' ? `average of the last ${howFar(calmSec())}` : `p${calmPct()} of what’s shown`;

// ---------- the keys ----------
function calmDraw() { if (S.page !== 'board') return; S.smooth.clear(); paint(); for (const p of on('programs')) programs(p); netList(); }
function calmStart(m) {
  if (CALM.mode === m || S.page !== 'board' || S.arranging || !S.last) return; CALM.mode = m; CALM.memo.clear(); CALM.src.clear(); CALM.apps = CALM.sites = null; document.body.dataset.calm = m;
  const p = $('#calm'), long = longView(), say = t => long ? when(t) : clock(t, false), a = say(S.view[0]), b = say(Math.min(S.view[1], S.last.t));
  p.replaceChildren(...(m === 'avg' ? [el('b', '', 'Lagging average'), el('span', '', long ? `Values are the average of the last ${howFar(calmSec())}, the lines go minute by minute` : `Every value is the average of the ${howFar(calmSec())} before it`)] : [el('b', '', 'p' + calmPct()), el('span', '', `From ${a} to ${b}, it was at this level or better ${long ? `in ${calmPct()}% of the minutes` : calmPct() + '% of the time'}`)])); p.hidden = false; calmApps(); calmDraw();
}
function calmStop() { clearTimeout(CALM.wait); CALM.wait = 0; if (!CALM.mode) return; CALM.mode = CALM.had = null; CALM.n++; CALM.src.clear(); CALM.memo.clear(); CALM.apps = CALM.sites = null; delete document.body.dataset.calm; $('#calm').hidden = true; calmDraw(); }
const CALMKEY = { Control: 'avg', Alt: 'pct' };
// A short wait, so that Ctrl C, Alt Tab and Ctrl with the wheel do what they always do.
addEventListener('keydown', e => {
  const m = CALMKEY[e.key]; if (!m || e.shiftKey || e.metaKey || (m === 'avg' ? e.altKey : e.ctrlKey)) return calmStop(); if (m === 'pct') e.preventDefault(); // or Edge moves to its menu
  if (e.repeat || CALM.wait || CALM.mode) return; CALM.wait = setTimeout(() => { CALM.wait = 0; calmStart(m); }, 180);
}, true);
addEventListener('keyup', e => { if (e.key === 'Alt') e.preventDefault(); calmStop(); }, true);
for (const k of ['blur', 'pointerdown', 'wheel', 'hashchange']) addEventListener(k, calmStop, { capture: true, passive: true });
document.addEventListener('visibilitychange', calmStop);
addEventListener('pointermove', e => { if (CALM.mode && !(CALM.mode === 'avg' ? e.ctrlKey : e.altKey)) calmStop(); }, { passive: true }); // the key was let go somewhere else
