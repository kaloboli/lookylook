'use strict';
// Four ways to look at the same recording: lanes, a score, a flow and a dial.

// ---------- lanes ----------
// Coloured lanes are resources being used. Plain lanes are how it feels.
const cpuW = t => (t.ce ? '≈ ' : '') + watt(t.cw);
const warmest = t => Math.max(0, ...(t.kt || []).map(d => d.c)); // the hottest drive
const warmth = (l, t) => l.warm && t && l.warm(t) ? `(${Math.round(l.warm(t))}°)` : ''; // goes beside the name
const NOCPU = 'Windows doesn’t give out the processor’s temperature. Leave Core Temp running, or AIDA64 with Shared Memory on, and it shows up here.';
const LANES = {
  frames: { name: 'Frames', max: 40, fmt: ms, a: t => t.fp ? t.fx : null, b: t => t.fp ? t.fm : null, an: 'slowest frame', bn: 'typical frame', v: t => t.fp ? Math.round(t.fp) + ' fps' : 'No game', s: t => t.fp ? 'worst ' + ms(t.fx) : 'waits for a game in front' },
  cpu: { name: 'Processor', res: 'c', warm: t => t.ct, fix: 100, fmt: pct, a: t => t.c, b: t => t.cm, an: 'all cores', bn: 'busiest core', v: t => pct(t.c), s: t => 'busiest core ' + pct(t.cm) },
  gpu: { name: 'Graphics card', res: 'g', warm: t => t.gt, fix: 100, fmt: pct, a: t => t.g, b: t => t.vt ? t.v / t.vt * 100 : null, an: 'load', bn: 'its memory', v: t => pct(t.g), s: t => t.vt ? 'its memory ' + (t.v / 1024).toFixed(1) + ' of ' + Math.round(t.vt / 1024) + ' GB' : '' },
  power: { name: 'Power', res: 'p', max: 100, fmt: watt, a: t => t.pw || (t.gw || 0) + (t.cw || 0) || null, b: t => t.cw && t.gw ? t.cw : null, an: 'processor and graphics card', bn: 'processor alone', v: t => (t.gw || t.cw) ? watt(t.pw || (t.gw || 0) + (t.cw || 0)) : 'No reading', s: t => t.cw && t.gw ? 'processor ' + cpuW(t) : t.gw ? 'graphics card only' : t.cw ? 'processor only' : '' },
  cpuw: { name: 'Processor power', res: 'p', max: 60, fmt: watt, a: t => t.cw || null, an: 'watts it draws', v: t => t.cw ? cpuW(t) : '–', s: t => t.ce ? 'estimated from load' : t.cw ? 'measured' : 'no reading' },
  gpuw: { name: 'Graphics power', res: 'p', max: 100, fmt: watt, a: t => t.gw || null, an: 'watts it draws', v: t => t.gw ? watt(t.gw) : '–', s: t => t.gw ? 'measured' : 'no reading' },
  mem: { name: 'Memory', res: 'm', fix: 100, fmt: pct, a: t => t.mt ? t.m / t.mt * 100 : 0, b: t => t.cl ? t.cc / t.cl * 100 : null, an: 'in use', bn: 'promised', v: t => mb(t.m), s: t => 'of ' + Math.round((t.mt || 0) / 1024) + ' GB, promised ' + mb(t.cc) },
  disk: { name: 'Disk', res: 'd', fix: 100, fmt: pct, a: t => t.da, an: 'time busy', v: t => pct(t.da), s: t => rate(t.ds ?? t.dr + t.dw) },
  net: { name: 'Network', res: 'n', max: 1e5, fmt: rate, a: t => t.ni, an: 'download, with your ping over it', v: t => rate(t.ni), s: t => { const p = lately(t); return (p === -1 ? 'ping lost' : p > 0 ? 'ping ' + ms(p) : 'no ping') + ', up ' + rate(t.no); },
    over: { max: 100, fmt: ms, a: t => inet(t) > 0 ? inet(t) : null, lost: t => inet(t) === -1 } }, // a second reading on a scale of its own
  ping: { name: 'Ping', max: 60, fmt: ms, a: t => inet(t) > 0 ? inet(t) : null, b: t => t.pg > 0 ? t.pg : null, an: 'internet', bn: 'your router', lost: t => inet(t) === -1, v: t => { const p = lately(t); return p === -1 ? 'Lost' : p > 0 ? ms(p) : 'Off'; }, every5: true, s: t => t.pg === -1 ? 'router lost' : t.pg > 0 ? 'your router ' + ms(t.pg) : '' },
  intr: { name: 'Driver delays', max: 4, fmt: ms, a: t => Math.max(t.dm, t.st || 0), an: 'longest hold-up', v: t => t.st >= 60 ? 'Froze ' + ms(t.st) : ms(t.dm), s: t => t.dm >= .5 && t.dd ? t.dd : 'drivers behaving' },
  temp: { name: 'Temperature', fix: 100, fmt: temp, each: { g: t => t.gt || null, c: t => t.ct || null, d: t => warmest(t) || null }, an: 'graphics card, processor and hottest drive', v: t => { const h = Math.max(t.gt || 0, t.ct || 0, warmest(t)); return h ? temp(h) : 'No reading'; }, s: t => [['graphics card', t.gt], ['processor', t.ct], ['drive', warmest(t)]].filter(x => x[1]).map(x => x[0] + ' ' + temp(x[1])).join(', ') },
  vram: { name: 'Graphics memory', res: 'g', fix: 100, fmt: pct, a: t => t.vt ? t.v / t.vt * 100 : null, an: 'in use', v: t => mb(t.v || 0), s: t => t.vt ? 'of ' + Math.round(t.vt / 1024) + ' GB' : '' },
  io: { name: 'Disk speed', res: 'd', max: 1e7, fmt: rate, a: t => t.dr, b: t => t.dw, an: 'reading', bn: 'writing', v: t => rate(t.dr), s: t => 'writing ' + rate(t.dw) },
  wait: { name: 'Disk wait', max: 20, fmt: ms, a: t => t.dl, an: 'slowest request', v: t => ms(t.dl), s: () => 'slowest request' },
  clock: { name: 'Processor speed', max: 120, fmt: pct, a: t => t.ck || null, an: 'of rated speed', v: t => t.ck ? pct(t.ck) : 'No reading', s: () => 'of its rated speed' },
  fault: { name: 'Memory reloads', max: 200, fmt: v => Math.round(v) + '/s', a: t => t.hf, an: 'pages fetched back from disk', v: t => Math.round(t.hf) + '/s', s: () => 'fetched back from disk' },
};
const PRESET = {
  'Everyday': ['cpu', 'gpu', 'cpuw', 'gpuw', 'disk', 'net', 'mem'],
  'Gaming': ['frames', 'gpu', 'vram', 'cpu', 'temp', 'power', 'ping', 'intr'],
  'Power and heat': ['cpuw', 'gpuw', 'temp', 'cpu', 'clock', 'gpu', 'frames'],
  'Network': ['net', 'ping', 'disk', 'cpu'],
  'Finding a freeze': ['intr', 'frames', 'wait', 'disk', 'fault', 'mem', 'cpu', 'gpu'],
};
let shown = (store('lanes') || PRESET.Everyday).filter(k => LANES[k]);
// Once, whoever still has an older default gets the new one. A choice of their own stays.
if (!store('lanes061')) { if (['frames,cpu,gpu,power,disk,net,mem,ping,intr', 'frames,cpu,gpu,cpuw,gpuw,disk,net,mem,ping,intr', 'frames,cpu,gpu,temp,cpuw,gpuw,disk,net,mem,ping,intr', 'cpu,gpu,cpuw,gpuw,disk,net,mem,ping'].includes(shown.join())) { shown = PRESET.Everyday.slice(); store('lanes', shown); } store('lanes061', 1); }
const HOT = { frames: 'frames', cpu: 'cpu', gpu: 'gpu', mem: 'mem', disk: 'disk', net: 'net', ping: 'ping', intr: 'intr' };
// A ping problem shows in the Network lane, unless ping has a lane of its own.
const hotLane = (lane, k) => HOT[lane] === k || lane === 'ping' && k === 'net' && !shown.includes('ping');

function buildLanes() {
  const box = $('#labels'); box.replaceChildren();
  for (const k of shown) {
    const l = LANES[k], e = el(l.res ? 'button' : 'div', 'lane'); e.dataset.lane = k; e.style.setProperty('--c', `var(${l.res ? RES[l.res].col : '--r-x'})`);
    l.e = { box: e, v: el('b', 'v'), s: el('span', 's'), list: el('div', 'parts') };
    const n = el('span', 'n', l.name); if (l.res) n.prepend(swatch(l.res)); if (l.warm) n.append(l.e.t = el('span', 'warm'));
    add(e, n, l.e.v, add(el('span', 'k'), l.b || l.over ? el('i', 'pale' + (l.over ? ' ink' : '')) : null, l.e.s), l.e.list);
    if (k === 'temp') { l.e.how = btn('lnk', 'No processor?', () => toast(NOCPU)); l.e.how.title = NOCPU; l.e.how.hidden = true; l.e.s.after(l.e.how); }
    if (l.res) { e.title = 'Show which programs used it'; e.append(chev(false)); e.onclick = () => setLens(S.lens === k ? null : k); }
    ctx(e, () => laneMenu(k)); box.append(e);
  }
}
function laneMenu(k) {
  const l = LANES[k], i = shown.indexOf(k), move = d => () => { const j = i + d; [shown[i], shown[j]] = [shown[j], shown[i]]; saveLanes(); }, t = S.last ? S.last.t : Date.now();
  return { title: { text: l.name }, items: [...(l.res ? [{ t: S.lens === k ? 'Back to one line' : 'Split by program', fn: () => setLens(S.lens === k ? null : k) }, { t: 'Who used it, over days', fn: () => go('programs', l.res) }] : []), ...(k === 'cpu' && S.last && !S.last.ct ? [{ t: 'Why is there no temperature?', fn: () => toast(NOCPU) }] : []), SEP,
    { t: 'Move up', off: i ? '' : 'Already at the top', fn: move(-1) }, { t: 'Move down', off: i < shown.length - 1 ? '' : 'Already at the bottom', fn: move(1) }, { t: 'Hide this lane', off: shown.length > 1 ? '' : 'Keep at least one lane', fn: () => { const old = shown.slice(); shown = shown.filter(x => x !== k); saveLanes(); toast(l.name + ' is hidden', () => { shown = old; saveLanes(); }); } }, { t: 'Choose lanes', fn: () => picker() }] };
}
function setLens(k) {
  S.lens = k; S.who = null; whoT = 0;
  if (k) { const p = on('programs')[0]; if (p) { sortTo(p.sort, LANES[k].res, 1); p.orderAt = 0; } loadWho(); side(); }
  $$('#labels .lane').forEach(e => { const on = e.dataset.lane === k; e.classList.toggle('wide', on); if (e.tagName === 'BUTTON') { e.setAttribute('aria-expanded', String(on)); e.querySelector('.chev').classList.toggle('dn', on); e.title = on ? 'Back to one line' : 'Show which programs used it'; } });
  paint();
}
let whoT = 0, whoN = 0;
async function loadWho() {
  if (!S.lens || S.look !== 'lanes') return;
  const now = Date.now(), gap = !S.live ? 1e12 : S.span <= 900 ? 2500 : S.span <= 7200 ? 10000 : 60000;
  if (now - whoT < gap) return; whoT = now; const n = ++whoN, [a, b] = S.view, k = S.lens;
  try { const v = await api(`/api/who?res=${LANES[k].res}&from=${Math.round(a)}&to=${Math.round(b)}&n=300`); if (n === whoN && S.lens === k) { S.who = v; draw(); labels(); } } catch { }
}

const cv = $('#cv'), plot = $('#plot'), AX = 22;
let W = 0, H = 0, spots = [];
const X = t => (t - S.view[0]) / (S.view[1] - S.view[0]) * W;
const T = x => S.view[0] + x / W * (S.view[1] - S.view[0]);

function draw() {
  const f = fit(cv); if (!f) return; const g = f.g; W = f.w; H = f.h;
  const C = { line: css('--line'), own: css('--r-x'), ink2: css('--ink2'), ink3: css('--ink3'), lag: css('--lag'), panel: css('--halo') };
  const [v0, v1] = S.view, step = S.pts.length > 1 ? median(S.pts.slice(-200).map((p, i, a) => i ? p.t - a[i - 1].t : 1000)) : 1000, calm = calmFor(v0, v1);
  const pts = (calm && calm.pts || S.pts).filter(p => p.t >= v0 - step * 2 && p.t <= v1 + step), hot = S.open && S.inc.get(S.open);
  const wide = 4.6, unit = (H - AX) / shown.reduce((s, k) => s + (k === S.lens ? wide : 1), 0);
  let y = 0; spots = [];
  for (const k of shown) { const h = unit * (k === S.lens ? wide : 1); spots.push({ k, y, h }); y += h; }
  lagBands(g, v0, v1, W, 0, H - AX, i => i.kind === 'net' ? 0 : hot && hot.id !== i.id ? .05 : .13); // trouble with the connection stays in its own lane
  for (const { k, y, h } of spots) {
    const l = LANES[k], top = y + 9, bot = y + h - 3, col = l.res ? css(RES[l.res].col) : C.own;
    lagBands(g, v0, v1, W, y, y + h, i => i.causes[0] && hotLane(i.causes[0].lane, k) ? (i.kind === 'net' ? .16 : .42) * (hot && hot.id !== i.id ? .3 : 1) : 0);
    g.fillStyle = C.line; g.fillRect(0, Math.round(y), W, 1);
    if (k === S.lens) { stack(g, l, y, h, C); continue; }
    scaleText(g, laneLines(g, l, pts, X, step, top, bot, col, W * step / (v1 - v0), calm && calm.level, W), W, y);
  }
  g.fillStyle = C.line; g.fillRect(0, H - AX, W, 1);
  timeAxis(g, v0, v1, W, H - AX / 2 + 1);
  marks();
}
// The line, the pale line and the lost checks of one reading. It gives back the top of its scale.
function laneLines(g, l, pts, x, step, top, bot, col, wide, level, w) { // level draws one height across, with the line itself faint behind it
  const dim = level ? .28 : 1;
  let mx = l.fix; if (!mx) { mx = l.max; for (const p of pts) { const a = l.a(p), b = l.b ? l.b(p) : 0; if (a > mx) mx = a; if (b > mx) mx = b; } mx = niceMax(mx); }
  const Y = v => bot - Math.min(1, v / mx) * (bot - top);
  const not = [...S.inc.values()].filter(i => !isLag(i)), lostAt = f => { for (const p of pts) if (f(p)) { g.fillStyle = css(not.some(i => p.t >= i.t0 - 1e3 && p.t <= i.t1 + 1e3) ? '--line2' : '--lag'); g.fillRect(x(p.t), top - 5, Math.max(2, wide + .5), 4); } }; let mo; // a thin mark along the top, so a run of them never hides the lines
  const line = (fn, c, area, thick = 1.3, ping = false) => {
    let runs = [], cur = null, prev = 0;
    for (const p of pts) { if (ping && inet(p) === -2) continue; const v = fn(p); if (v == null || (cur && p.t - prev > Math.max(step * 2.6, ping ? 8000 : 0))) cur = null; prev = p.t; if (v == null) continue; if (!cur) runs.push(cur = []); cur.push(x(p.t + step / 2), Y(v)); }
    for (const r of runs) {
      g.beginPath(); for (let i = 0; i < r.length; i += 2) i ? g.lineTo(r[i], r[i + 1]) : g.moveTo(r[0], r[1]);
      if (r.length === 2) g.lineTo(r[0] + 1.5, r[1]);
      g.strokeStyle = c; g.lineWidth = area ? 2.2 : thick; g.lineJoin = g.lineCap = 'round'; g.globalAlpha = (area || thick > 1.3 ? 1 : .75) * dim; g.stroke();
      if (area) { g.lineTo(r[r.length - 2], bot); g.lineTo(r[0], bot); g.closePath(); g.globalAlpha = dim; g.fillStyle = fade(g, c, top, bot, .46, .04); g.fill(); } g.globalAlpha = 1;
    }
  };
  if (l.each) for (const k in l.each) line(l.each[k], css(RES[k].col), false, 2);
  if (l.b) line(l.b, css('--ink3'), false);
  if (l.a) line(l.a, col, true, 1.3, l.every5);
  if (l.over) { const o = l.over; mo = niceMax(Math.max(o.max, ...pts.map(p => o.a(p) || 0))); if (o.lost) lostAt(o.lost); line(p => { const v = o.a(p); return v == null ? null : v / mo * mx; }, css('--ink'), false, 1.6, true); }
  if (l.lost) lostAt(l.lost);
  const across = (v, c, m, t) => { if (v == null) return; const h = bot - Math.min(1, v / m) * (bot - top); g.fillStyle = c; g.globalAlpha = 1; g.fillRect(0, h - t / 2, w, t); };
  if (level) { if (l.each) for (const k in l.each) across(l.each[k](level), css(RES[k].col), mx, 2.4); else across(l.a(level), col, mx, 2.6); if (l.over) across(l.over.a(level), css('--ink'), mo, 1.8); }
  return l.fmt(mx) + (l.over ? ', ' + l.over.fmt(mo) : '');
}
function scaleText(g, s, w, y) { const n = g.measureText(s).width; g.globalAlpha = .78; g.fillStyle = css('--halo'); g.fillRect(w - n - 6, y + 2, n + 6, 14); g.globalAlpha = 1; g.fillStyle = css('--ink3'); g.textAlign = 'right'; g.textBaseline = 'top'; g.fillText(s, w - 2, y + 4); }
// one lane opened up: the same reading, split by program
function stackParts() {
  if (!S.who) return null; const w = S.who, r = RES[LANES[S.lens].res], gr = w.grid;
  let list = w.apps.map(a => ({ k: a.k, s: calmRow(a.s, gr.step), tot: a.tot }));
  const parts = list.slice(0, 5), rest = new Array(gr.n).fill(0);
  for (const a of list.slice(5)) for (let i = 0; i < gr.n; i++) rest[i] += a.s[i];
  if (list.length > 5) parts.push({ k: null, s: rest, name: (list.length - 5) + ' others' });
  const top = new Array(gr.n).fill(0); for (const p of parts) for (let i = 0; i < gr.n; i++) top[i] += p.s[i];
  return { parts, top, gr, r };
}
const TINT = [1, .62, .84, .46, .7, .24];
function stack(g, l, y, h, C) {
  const q = stackParts(); g.fillStyle = C.ink3; g.textBaseline = 'top'; g.textAlign = 'right';
  if (!q) { g.fillText('Sorting by program', W - 2, y + 4); return; }
  const { parts, top, gr, r } = q, mx = niceMax(Math.max(l.res === 'c' || l.res === 'g' ? 20 : 0, ...top) || 1), bot = y + h - 3, hh = h - 14, col = css(r.col);
  const base = new Array(gr.n).fill(0), xs = Array.from({ length: gr.n + 1 }, (_, i) => Math.round(X(gr.from + i * gr.step)));
  parts.forEach((p, n) => {
    let best = -1, bi = 0;
    g.fillStyle = p.k ? col : C.ink3; g.globalAlpha = TINT[n];
    for (let i = 0; i < gr.n; i++) {
      const v = p.s[i]; if (!gr.ok[i] || !v) continue; const y0 = bot - base[i] / mx * hh, a = v / mx * hh; base[i] += v;
      g.fillRect(xs[i], y0 - a, Math.max(1, xs[i + 1] - xs[i]), Math.max(.5, a - (a > 3 ? 1 : 0)));
      if (a > best) { best = a; bi = i; }
    }
    g.globalAlpha = 1; p.at = [bi, best];
  });
  scaleText(g, r.fmt(mx), W, y);
}
// What's under a lane's name. A lane of several things names each by its colour.
function sayLane(l, e, t) {
  const s = t ? l.s(t) : ''; if (!l.each) { e.textContent = s; return; }
  e.classList.add('each'); e.title = s; e.setAttribute('aria-label', s); e.replaceChildren(...(t ? Object.keys(l.each) : []).filter(k => l.each[k](t)).map(k => add(el('span'), swatch(k), l.fmt(l.each[k](t)))));
}
function labels() {
  const i = S.open && S.inc.get(S.open);
  let t = S.hover != null ? nearest(S.hover) : i ? nearest((i.t0 + i.t1) / 2) : S.pin != null ? (S.pinTick || nearest(S.pin)) : S.last;
  if (CALM.mode) { const c = calmHere(S.hover ?? (i ? (i.t0 + i.t1) / 2 : S.pin), S.hover != null); if (c) t = c; }
  const lane = i && i.causes[0] && i.causes[0].lane;
  for (const k of shown) {
    const l = LANES[k]; if (!l.e) continue;
    if (l.e.t) l.e.t.textContent = warmth(l, t); if (l.e.how) l.e.how.hidden = !S.last || !!S.last.ct || !!(t && t.ct);
    l.e.v.textContent = t ? l.v(t) : ''; const s = t ? l.s(t) : ''; sayLane(l, l.e.s, t); l.e.box.classList.toggle('bare', !s);
    l.e.box.classList.toggle('hot', hotLane(lane, k));
    if (k === S.lens) {
      const q = stackParts(); l.e.list.replaceChildren();
      if (q) { const at = S.hover ?? S.pin ?? (S.view[1] - q.gr.step), s = Math.max(0, Math.min(q.gr.n - 1, Math.floor((at - q.gr.from) / q.gr.step)));
        q.parts.forEach((p, n) => { const d = el('span'); const sw = el('i', 'swatch'); sw.style.background = p.k ? `var(${q.r.col})` : 'var(--ink3)'; sw.style.opacity = TINT[n]; add(d, sw, el('em', '', p.name || app(p.k).name), el('b', '', q.r.fmt(p.s[s] || 0))); l.e.list.append(d); }); }
    }
  }
}
function marks() {
  const c = $('#cross'), p = $('#pin'), s = $('#selbox'), place = (e, x, t) => { e.style.left = x + 'px'; e.firstChild.textContent = t; e.firstChild.style.transform = 'translateX(' + (x < 60 ? '0' : x > W - 60 ? '-100%' : '-50%') + ')'; };
  c.hidden = S.hover == null || S.drag != null;
  if (!c.hidden) place(c, X(S.hover), clock(S.hover) + (hints > 0 && S.live && !lagAt(S.hover).length ? '  click to rewind, drag to select, right-click for more' : ''));
  p.hidden = S.pin == null || S.pin < S.view[0] || S.pin > S.view[1]; if (!p.hidden) place(p, X(S.pin + 500), clock(S.pin));
  s.hidden = !S.sel;
  if (S.sel) { const a = Math.max(0, X(S.sel[0])), b = Math.min(W, X(S.sel[1])); s.style.left = a + 'px'; s.style.width = Math.max(1, b - a) + 'px'; } pill();
}
let hints = store('hints') ?? 4;
function used() { if (hints > 0) store('hints', --hints); }

function rail() {
  const box = $('#rail'), out = [], w = box.clientWidth, [v0, v1] = S.view;
  const list = [...S.inc.values()].filter(i => i.t1 >= v0 && i.t0 <= v1 && ((!i.arch && believed(i) && !normal(i)) || i.id === S.open)).sort((a, b) => a.t0 - b.t0);
  for (const i of list) {
    const x = Math.max(12, Math.min(w - 12, ((i.t0 + i.t1) / 2 - v0) / (v1 - v0) * w)), l = out[out.length - 1];
    if (l && x - l.x < 31) { l.n++; if (i.sev > l.i.sev || i.id === S.open) l.i = i; continue; }
    out.push({ x, i, n: 1 });
  }
  box.replaceChildren(...out.map(o => {
    const b = el('button', o.i.id === S.open ? 'on' : ''), c = o.i.causes[0] || {};
    b.style.left = o.x + 'px'; b.setAttribute('aria-label', o.i.title + ', ' + (c.text || '') + ', ' + clock(o.i.t0)); b.title = (c.text || o.i.title) + (o.n > 1 ? ', and ' + (o.n - 1) + ' more' : '');
    b.append(icon(c.app, c.lane)); if (o.n > 1) b.append(el('em', '', o.n));
    b.onclick = () => openIncident(o.i.id); return ctx(b, () => lagMenu(o.i));
  }));
}

// ---------- choosing lanes ----------
function picker() {
  const p = $('#pop'), b = $('#pick').getBoundingClientRect(); p.replaceChildren(); p.className = ''; p.setAttribute('aria-label', 'Choose lanes'); popBy = $('#pick');
  const pre = el('div', 'presets');
  for (const n in PRESET) { const x = btn('', n, () => { shown = PRESET[n].slice(); saveLanes(); picker(); }); x.setAttribute('aria-pressed', String(PRESET[n].join() === shown.join())); pre.append(x); }
  p.append(pre);
  const box = el('div', 'lanelist');
  for (const k of [...shown, ...Object.keys(LANES).filter(k => !shown.includes(k))]) {
    const l = LANES[k], on = shown.includes(k), r = el('div', 'pickrow' + (on ? ' on' : '')), c = el('input'), id = 'lp-' + k; r.dataset.k = k;
    c.type = 'checkbox'; c.checked = on; c.id = id; c.onchange = () => { if (c.checked) shown.push(k); else if (shown.length > 1) shown = shown.filter(x => x !== k); else { c.checked = true; return toast('Keep at least one lane'); } saveLanes(); picker(); $('#' + id).focus(); };
    const n = el('label', '', l.name); n.htmlFor = id; n.append(el('small', '', cap(l.an) + (l.bn ? ' and ' + l.bn : '')));
    add(r, c, n);
    if (on) {
      const mv = (d, t, name) => { const x = btn('mv', t, () => { const i = shown.indexOf(k), j = i + d; if (j < 0 || j >= shown.length) return; [shown[i], shown[j]] = [shown[j], shown[i]]; saveLanes(); picker(); const z = $(`.pickrow[data-k=${k}] .mv[aria-label^="${name}"]`); z && z.focus(); }); x.setAttribute('aria-label', name + ' ' + l.name); return x; };
      add(r, mv(-1, '↑', 'Move up'), mv(1, '↓', 'Move down'));
      r.draggable = true; r.ondragstart = e => { e.dataTransfer.setData('text/plain', k); r.classList.add('drag'); }; r.ondragend = () => r.classList.remove('drag');
      r.ondragover = e => e.preventDefault(); r.ondrop = e => { e.preventDefault(); const o = e.dataTransfer.getData('text/plain'); if (!shown.includes(o) || o === k) return; shown = shown.filter(x => x !== o); shown.splice(shown.indexOf(k), 0, o); saveLanes(); picker(); };
    }
    box.append(r);
  }
  p.append(box); p.hidden = false; $('#pick').setAttribute('aria-expanded', 'true');
  p.style.left = Math.min(innerWidth - 340, b.left) + 'px'; p.style.top = b.bottom + 6 + 'px'; p.style.maxHeight = innerHeight - b.bottom - 20 + 'px';
}
function saveLanes() { store('lanes', shown); if (S.lens && !shown.includes(S.lens)) S.lens = null; buildLanes(); setLens(S.lens); }
let popBy = null; // the button that what's open belongs to
function closePick() { if (!$('#pop').hidden) { $('#pop').hidden = true; if (popBy) popBy.setAttribute('aria-expanded', 'false'); popBy = null; return true; } }
$('#pick').onclick = e => { e.stopPropagation(); if (!closePick()) picker(); };
document.addEventListener('pointerdown', e => { if (!e.target.closest('#pop,#pick,#menu') && !(popBy && popBy.contains(e.target))) closePick(); });

// ---------- switching ----------
function setLook(v) {
  S.look = v; store('look', v); closePick();
  $$('#views button').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.view === v)));
  $('#lanes').hidden = v !== 'lanes'; $('#alt').hidden = v === 'lanes'; $('#pick').hidden = v !== 'lanes'; $('#keys').hidden = v !== 'score';
  $('#rail').style.visibility = v === 'lanes' || v === 'score' ? '' : 'hidden'; ranges.hidden = v === 'flow' || v === 'dial'; // these show one second
  $('#pill').hidden = true; $('#strip').dataset.look = v; $('#alt').replaceChildren(); mark(); S.score = null; scoreT = 0; S.smooth.clear();
  if (v === 'score') buildScore(); if (v === 'flow') buildFlow(); if (v === 'dial') buildDial();
  load(true);
}
$$('#views button').forEach(b => b.onclick = () => setLook(b.dataset.view));
function drawLook() { if (S.look === 'lanes') { draw(); loadWho(); } else if (S.look === 'score') loadScore(); else if (S.look === 'flow') drawFlow(); else drawDial(); }

// ---------- score: every program is a staff, every resource a voice ----------
let scoreT = 0, scoreN = 0, sc = {};
function buildScore() {
  const k = $('#keys'); k.replaceChildren();
  for (const r of RK) { const b = btn('key', '', () => { S.off.has(r) ? S.off.delete(r) : S.off.size < RK.length - 1 && S.off.add(r); b.setAttribute('aria-pressed', String(!S.off.has(r))); drawScore(); }); add(b, swatch(r), RES[r].short || RES[r].name); b.setAttribute('aria-pressed', String(!S.off.has(r))); b.title = 'Show or hide'; k.append(b); }
  const a = $('#alt'); sc = { names: el('div', 'snames'), c: el('canvas'), box: el('div', 'splot'), tip: el('div', 'stip'), line: el('div', 'sline') }; sc.tip.hidden = sc.line.hidden = true;
  add(sc.box, sc.c, sc.line, sc.tip); add(a, sc.names, sc.box);
  sc.box.onpointermove = e => {
    const r = sc.box.getBoundingClientRect(), x = e.clientX - r.left, y = e.clientY - r.top; if (!S.score) return;
    const t = S.view[0] + x / r.width * (S.view[1] - S.view[0]), g = S.score.grid, s = Math.floor((t - g.from) / g.step), n = Math.floor(y / sc.rh), p = S.score.apps[n];
    sc.line.hidden = false; sc.line.style.left = x + 'px'; if (!p || s < 0 || s >= g.n) { sc.tip.hidden = true; return; }
    sc.tip.replaceChildren(el('b', '', app(p.k).name), el('small', '', clock(g.from + s * g.step, g.step < 60000)));
    for (const r of RK) { const v = p.s[r] ? p.s[r][s] : 0; if (S.off.has(r) || !v) continue; add(sc.tip, add(el('span'), swatch(r), el('em', '', RES[r].short || RES[r].name), el('b', '', RES[r].fmt(v)))); }
    sc.tip.hidden = false; const w = sc.tip.offsetWidth, h = sc.tip.offsetHeight; sc.tip.style.left = (x + w + 20 > r.width ? x - w - 14 : x + 14) + 'px'; sc.tip.style.top = Math.max(0, Math.min(r.height - h, y - h / 2)) + 'px';
  };
  sc.box.onpointerleave = () => { sc.tip.hidden = sc.line.hidden = true; };
  ctx(sc.box, e => { const r = sc.box.getBoundingClientRect(), t = Math.floor((S.view[0] + (e.clientX - r.left) / r.width * (S.view[1] - S.view[0])) / 1000) * 1000; return timeMenu(t); });
  sc.box.onclick = e => { const r = sc.box.getBoundingClientRect(); used(); const n = S.view[1] - S.view[0], t = S.view[0] + (e.clientX - r.left) / r.width * n; if (!openAt(t, 4 / r.width * n)) pin(t); };
}
async function loadScore() {
  const now = Date.now(), gap = !S.live ? (S.score ? 1e12 : 0) : S.span <= 900 ? 2000 : S.span <= 7200 ? 10000 : 60000;
  const most = Math.max(4, Math.floor(($('#alt').clientHeight - AX) / 62));
  if (now - scoreT < gap && S.score) return drawScore(); scoreT = now; const n = ++scoreN, [a, b] = S.view;
  try { const v = await api(`/api/score?from=${Math.round(a)}&to=${Math.round(b)}&n=300&most=${most}`); if (n === scoreN && S.look === 'score') { S.score = v; drawScore(); } } catch { }
}
function drawScore() {
  if (!S.score || S.look !== 'score') return; const f = fit(sc.c); if (!f) return;
  const { g, w, h } = f, { grid, apps } = S.score, [v0, v1] = S.view, on = RK.filter(r => !S.off.has(r)), rh = sc.rh = (h - AX) / Math.max(1, apps.length), th = Math.min(16, (rh - 10) / on.length);
  const x = t => (t - v0) / (v1 - v0) * w, cw = Math.max(1, x(grid.from + grid.step) - x(grid.from)) + .35, top = {};
  for (const r of on) top[r] = Math.max(1e-9, ...apps.map(a => a.peak[r] || 0));
  lagBands(g, v0, v1, w, 0, h - AX, () => .16);
  apps.forEach((a, n) => {
    const y = n * rh; g.fillStyle = css('--line'); g.fillRect(0, Math.round(y), w, 1);
    on.forEach((r, i) => {
      const yy = y + 5 + i * th, s = a.s[r] && calmRow(a.s[r], grid.step), col = css(RES[r].col); g.fillStyle = col; g.globalAlpha = .22; g.fillRect(0, yy + th - 1.5, w, .7);
      if (!s) { g.globalAlpha = 1; return; }
      for (let j = 0; j < grid.n; j++) { const q = s[j] / top[r]; if (q < .004) continue; const m = Math.pow(q, .45), hh = Math.max(1.2, m * (th - 1.5)); g.globalAlpha = .55 + .45 * m; g.fillRect(x(grid.from + j * grid.step), yy + th - 1 - hh, cw, hh); }
      g.globalAlpha = 1;
    });
  });
  if (S.pin != null) { g.fillStyle = css('--ink'); g.fillRect(x(S.pin + 500) - 1, 0, 2, h - AX); }
  g.fillStyle = css('--line'); g.fillRect(0, h - AX, w, 1); timeAxis(g, v0, v1, w, h - AX / 2 + 1);
  const key = apps.map(a => a.k).join(); if (sc.key !== key || sc.names.children.length !== apps.length) {
    sc.key = key; sc.names.replaceChildren(...apps.map(a => { const b = btn('sname', '', () => go('program', a.k, S.lens ? LANES[S.lens].res : 'c')); add(b, icon(a.k), el('span', '', app(a.k).name)); b.title = 'Open its history'; return ctx(b, () => appMenu(a.k)); }));
  }
  $$('.sname').forEach(b => b.style.height = rh + 'px');
}

// ---------- flow: programs on the left, what they draw on to the right ----------
const NS = 'http://www.w3.org/2000/svg';
function buildFlow() { const s = document.createElementNS(NS, 'svg'); s.id = 'flow'; $('#alt').append(s); }
const moment = () => calmMoment(second());
function second() { return (S.pin != null || S.sel) ? S.pinTick : S.open && S.pinTick ? S.pinTick : S.last; }
function drawFlow() {
  const s = $('#flow'), t = moment(); if (!s) return; const W = s.clientWidth, H = s.clientHeight; if (!W) return;
  const mk = (n, a, txt) => { const e = document.createElementNS(NS, n); for (const k in a) e.setAttribute(k, a[k]); if (txt != null) e.textContent = txt; return e; };
  if (!t || !t.a) { s.replaceChildren(mk('text', { x: 24, y: 40, fill: css('--ink2') }, 'Waiting for the first readings.')); return; }
  // live values are eased so ribbons drift instead of jumping
  const now = new Map(); for (const a of t.a) for (const r of RK) { const v = RES[r].of(a); if (v) now.set(a.k + r, v); }
  let use = now;
  if (S.live) { for (const [k, v] of now) S.smooth.set(k, (S.smooth.get(k) ?? v) * .6 + v * .4); for (const [k, v] of S.smooth) if (!now.has(k)) { if (v < .01) S.smooth.delete(k); else S.smooth.set(k, v * .5); } use = S.smooth; }
  const R = {}; for (const r of RK) { const m = new Map(); let sum = 0; for (const [k, v] of use) if (k.endsWith(r)) { m.set(k.slice(0, -1), v); sum += v; } R[r] = { m, sum, full: Math.max(sum, RES[r].full(t)) }; }
  if (t.cw || t.gw) R.p.full = Math.max(R.p.full, t.pw || (t.cw || 0) + (t.gw || 0));
  const score = new Map(); for (const r of RK) for (const [k, v] of R[r].m) score.set(k, (score.get(k) || 0) + (r === 'm' ? .4 : 1) * v / R[r].full);
  let top = [...score].filter(([k, v]) => !isWin(k) || v >= .12).sort((a, b) => b[1] - a[1]).slice(0, 8).map(x => x[0]); const setTop = new Set(top);
  const groupOf = k => setTop.has(k) ? k : isWin(k) ? '#win' : '#rest';
  const L = new Map(); for (const k of [...top, '#rest', '#win']) L.set(k, { k, v: {}, h: 0 });
  const gap = 12, rh = (H - 30 - gap * 5) / 6;
  for (const r of RK) for (const [k, v] of R[r].m) { const o = L.get(groupOf(k)); o.v[r] = (o.v[r] || 0) + v; }
  let tot = 0; for (const o of L.values()) { for (const r of RK) if (o.v[r]) o.h += o.v[r] / R[r].full * rh; tot += o.h; }
  const list = [...L.values()].filter(o => o.h > .6).sort((a, b) => b.h - a.h), minH = 22, x0 = 250, x1 = W - 262, bw = 12;
  const free = H - 24 - list.length * 8, need = list.reduce((s, o) => s + Math.max(minH, o.h), 0), pad = Math.max(8, (free - need) / Math.max(1, list.length) + 8);
  const used = list.reduce((s, o) => s + Math.max(minH, o.h) + Math.min(pad, 34), 0) - Math.min(pad, 34); let y = Math.max(14, (H - 16 - used) / 2); for (const o of list) { const h = Math.max(minH, o.h); o.y = y; o.bh = h; o.at = y + (h - o.h) / 2; y += h + Math.min(pad, 34); }
  const out = [], rib = mk('g', {}); let ry = 14; const RY = {};
  for (const r of RK) { RY[r] = { y: ry, at: ry }; ry += rh + gap; }
  for (const o of list) for (const r of RK) {
    if (!o.v[r]) continue; const h = o.v[r] / R[r].full * rh; if (h < .15) { o.at += h; RY[r].at += h; continue; }
    const a = o.at, b = RY[r].at, m = (x0 + x1) / 2 + 6, hh = Math.max(.8, h); o.at += h; RY[r].at += h;
    const p = mk('path', { d: `M${x0 + bw} ${a}C${m} ${a} ${m} ${b} ${x1} ${b}V${b + hh}C${m} ${b + hh} ${m} ${a + hh} ${x0 + bw} ${a + hh}Z`, fill: `var(${RES[r].col})`, class: 'rib', 'data-a': o.k, 'data-r': r });
    p.append(mk('title', {}, (o.k === '#win' ? 'Windows itself' : o.k === '#rest' ? 'Everything else' : app(o.k).name) + ': ' + RES[r].fmt(o.v[r]) + ' ' + low(RES[r].name))); rib.append(p);
  }
  out.push(rib);
  for (const o of list) {
    const g = mk('g', { class: 'fnode', tabindex: 0, role: 'button', 'data-a': o.k }), name = o.k === '#win' ? 'Windows itself' : o.k === '#rest' ? 'Everything else' : app(o.k).name, cy = o.y + o.bh / 2;
    const main = RK.filter(r => o.v[r]).sort((a, b) => o.v[b] / R[b].full - o.v[a] / R[a].full)[0];
    g.append(mk('rect', { x: 0, y: o.y - 3, width: x0, height: o.bh + 6, fill: 'transparent' }), mk('rect', { x: x0, y: o.y + (o.bh - Math.max(3, o.h)) / 2, width: bw, height: Math.max(3, o.h), rx: 4, fill: css('--r-x') }));
    const fo = mk('foreignObject', { x: 14, y: cy - 13, width: x0 - 24, height: 26 }), d = el('div', 'flab'); add(d, el('span', '', name), el('small', '', main ? RES[main].fmt(o.v[main]) : ''), o.k === '#rest' ? null : icon(o.k)); fo.append(d); g.append(fo);
    const open = () => o.k[0] === '#' ? toast(o.k === '#win' ? 'The many small parts of Windows, added together' : 'Every other program, added together') : go('program', o.k, main || 'c');
    g.onclick = open; g.onkeydown = e => { if (e.key === 'Enter') open(); }; if (o.k[0] !== '#') g.ctx = () => appMenu(o.k, main);
    g.onpointerenter = () => s.setAttribute('data-hi', '1') || s.querySelectorAll('.rib').forEach(p => p.classList.toggle('on', p.dataset.a === o.k)); g.onpointerleave = () => s.removeAttribute('data-hi'); out.push(g);
  }
  const sys = { c: pct(t.c), g: pct(t.g), p: watt(t.pw || (t.cw || 0) + (t.gw || 0)), d: rate(t.ds ?? (t.dr || 0) + (t.dw || 0)), n: rate(t.nt ?? (t.ni || 0) + (t.no || 0)), m: mb(t.m) };
  for (const r of RK) {
    const y = RY[r].y, g = mk('g', { class: 'fnode', tabindex: 0, role: 'button' }), fill = Math.min(rh, RY[r].at - y);
    g.append(mk('rect', { x: x1, y: y - 3, width: W - x1, height: rh + 6, fill: 'transparent' }), mk('rect', { x: x1, y, width: bw, height: rh, rx: 2, fill: `var(${RES[r].col})`, opacity: .22 }), mk('rect', { x: x1, y, width: bw, height: Math.max(1.5, fill), rx: 2, fill: `var(${RES[r].col})` }));
    g.append(mk('text', { x: x1 + 26, y: y + 18, class: 'fname' }, RES[r].name), mk('text', { x: x1 + 26, y: y + 41, class: 'fval', style: `--c:var(${RES[r].col})` }, sys[r]));
    if (rh > 62) g.append(mk('text', { x: x1 + 26, y: y + 58, class: 'fsub' }, { c: 'of all cores', g: 'of what it can do', p: t.cw ? 'processor and graphics card' : 'graphics card only', d: 'read and written', n: 'down and up', m: 'of ' + Math.round((t.mt || 0) / 1024) + ' GB' }[r]));
    const open = () => go('programs', r); g.onclick = open; g.onkeydown = e => { if (e.key === 'Enter') open(); };
    g.onpointerenter = () => s.setAttribute('data-hi', '1') || s.querySelectorAll('.rib').forEach(p => p.classList.toggle('on', p.dataset.r === r)); g.onpointerleave = () => s.removeAttribute('data-hi'); out.push(g);
  }
  if (s.matches(':hover') && s.was === CALM.mode) return; s.was = CALM.mode; s.replaceChildren(...out);
  if (CALM.mode) for (const v of s.querySelectorAll('.fval')) { const b = v.getBBox(), r = mk('rect', { x: b.x - 6, y: b.y, width: b.width + 12, height: b.height, rx: 7, class: 'ftint', style: v.getAttribute('style') }); v.before(r); }
}

// ---------- dial: the whole PC as one shape, with the last hour around it ----------
function buildDial() { const c = el('canvas'); c.id = 'dial'; $('#alt').append(c); c.onclick = e => { const p = dialAt(e); if (p != null) { used(); pin(p); } }; c.onpointermove = e => { c.style.cursor = dialAt(e) != null ? 'pointer' : ''; const k = sliceAt(e); if (k !== dialOn) { dialOn = k; drawDial(); } }; c.onpointerleave = () => { if (dialOn) { dialOn = null; drawDial(); } }; }
let dg = null, dialOn = null; // the slice under the pointer: the middle tells its usual range
function sliceAt(e) { if (!dg) return null; const r = $('#dial').getBoundingClientRect(), x = e.clientX - r.left - dg.x, y = e.clientY - r.top - dg.y, d = Math.hypot(x, y); return d < dg.r * .34 || d > dg.r ? null : RK[Math.floor((Math.atan2(y, x) + Math.PI * 2.5) % (Math.PI * 2) / (Math.PI / 3)) % 6]; }
function dialAt(e) { if (!dg) return null; const r = $('#dial').getBoundingClientRect(), x = e.clientX - r.left - dg.x, y = e.clientY - r.top - dg.y, d = Math.hypot(x, y); if (d < dg.r + 6 || d > dg.r + 40) return null; const a = (Math.atan2(y, x) + Math.PI * 2.5) % (Math.PI * 2); return dg.t1 - 3600e3 + a / (Math.PI * 2) * 3600e3; }
function quant(a, q) { a = a.filter(v => v > 0).sort((x, y) => x - y); return a.length ? a[Math.min(a.length - 1, Math.floor(a.length * q))] : 0; }
// the readings sit inside their slices; only in a panel too low for that do they stand beside the dial
function dialPlan(w, h, room) {
  const inside = Math.min(h / 2 - 46, w / 2 - 46, 250);
  if (inside >= 110 || w < 740) return { inside: true, R: Math.max(inside, 24) };
  return { inside: false, R: Math.max(Math.min(h / 2 - 46, w / 2 - 62 - room), 24), room };
}
function drawDial() {
  const c = $('#dial'), t = moment(); if (!c) return; const f = fit(c); if (!f || !t) return; const { g, w, h } = f;
  g.font = face(12); const plan = dialPlan(w, h, g.measureText('usually 88.8 MB/s to 88.8 MB/s').width), range = {}, cx = w / 2, cy = h / 2, R = plan.R, r0 = R * .34, day = S.day, now = S.last ? S.last.t + 1000 : Date.now(); dg = { x: cx, y: cy, r: R, t1: now };
  const peak = f => Math.max(1, ...day.map(f)), sys = {
    c: [t.c, 100, p => p.c, pct], g: [t.g, 100, p => p.g, pct], p: [t.pw || (t.cw || 0) + (t.gw || 0), peak(p => (p.cw || 0) + (p.gw || 0)) * 1.15, p => (p.cw || 0) + (p.gw || 0), watt], d: [t.da, 100, p => p.da, pct],
    n: [t.nt ?? (t.ni || 0) + (t.no || 0), peak(p => p.ni + p.no) * 1.1, p => p.ni + p.no, rate], m: [t.mt ? t.m / t.mt * 100 : 0, 100, p => p.mt ? p.m / p.mt * 100 : 0, () => mb(t.m)] };
  const arc = Math.PI * 2 / 6, soft = (v, m, k) => r0 + (R - r0) * Math.min(1, k === 'n' ? Math.pow(v / m, .4) : v / m);
  RK.forEach((k, i) => {
    const a0 = i * arc - Math.PI / 2 + .03, a1 = a0 + arc - .06, [v, m, hist] = sys[k], col = css(RES[k].col), sec = (ri, ro) => { g.beginPath(); g.arc(cx, cy, ro, a0, a1); g.arc(cx, cy, ri, a1, a0, true); g.closePath(); };
    g.fillStyle = css('--raise'); g.globalAlpha = .55; sec(r0, R); g.fill();
    const lo = soft(quant(day.map(hist), .25), m, k), hi = soft(quant(day.map(hist), .9), m, k);
    g.globalAlpha = 1; { const f = g.createRadialGradient(cx, cy, r0, cx, cy, R); f.addColorStop(0, `color-mix(in srgb,${col} ${plan.inside ? 22 : 45}%,transparent)`); f.addColorStop(1, plan.inside ? `color-mix(in srgb,${col} 48%,transparent)` : col); g.fillStyle = f; } const at = Math.max(r0 + 2, soft(v, m, k)); sec(r0, at); g.fill();
    if (plan.inside) { g.strokeStyle = col; g.lineWidth = 4; g.beginPath(); g.arc(cx, cy, Math.max(r0 + 2, at - 2), a0, a1); g.stroke(); }
    if (hi - r0 > 2) { g.strokeStyle = css('--ink'); g.lineWidth = 1.4; g.globalAlpha = plan.inside ? .4 : .75; for (const q of [lo, hi]) { g.beginPath(); g.arc(cx, cy, q, a0, a1); g.stroke(); } g.globalAlpha = 1; }
    const am = (a0 + a1) / 2, cos = Math.cos(am), sin = Math.sin(am), text = sys[k][3](v), fm = z => k === 'm' ? mb(z / 100 * t.mt) : sys[k][3](z), a = quant(day.map(hist), .25), b = quant(day.map(hist), .9);
    range[k] = !b ? '' : fm(a) === fm(b) ? fm(a) : fm(a) + ' to ' + fm(b); g.textBaseline = 'middle';
    const tint = (x, y, n, z) => { g.fillStyle = col; g.globalAlpha = .22; g.beginPath(); g.roundRect(x - 7, y - z * .6, n + 14, z * 1.18, 8); g.fill(); g.globalAlpha = 1; };
    if (plan.inside) {
      const far = R * (Math.abs(sin) < .1 ? .7 : .76), x = cx + cos * far, y = cy + sin * far, z = Math.min(25, R * .13), z2 = Math.max(11, Math.min(13, R * .06)), most = R * .62; g.textAlign = 'center'; g.lineJoin = 'round'; g.lineWidth = 5; g.strokeStyle = css('--halo'); g.fillStyle = css('--ink');
      const put = (s, y, px, w) => { g.font = face(px, w); const n = g.measureText(s).width; if (n > most) g.font = face(px * most / n, w); if (w === 700 && CALM.mode) tint(x - Math.min(n, most) / 2, y, Math.min(n, most), px); else { g.globalAlpha = .55; g.strokeText(s, x, y); g.globalAlpha = 1; } g.fillStyle = css('--ink'); g.fillText(s, x, y); };
      put(RES[k].name, y - z * .72, z2, 400); put(text, y + z2 * .62, z, 700); return;
    }
    // beside the dial, joined to its slice by a line
    const side = Math.sign(cos), tx = cx + side * Math.max(cos * side * (R + 44) + 10, R * .9 + 60), ly = Math.max(34, Math.min(h - 32, cy + sin * (R + 44)));
    g.strokeStyle = css('--line2'); g.lineWidth = 1; g.beginPath(); g.moveTo(cx + cos * (R + 34), cy + sin * (R + 34)); g.lineTo(tx - side * 6, ly); g.stroke();
    g.textAlign = side > 0 ? 'left' : 'right'; g.fillStyle = col; g.beginPath(); g.arc(tx + side * 5, ly - 25, 5, 0, 7); g.fill(); g.fillStyle = css('--ink2'); g.font = face(13); g.fillText(RES[k].name, tx + side * 16, ly - 25);
    g.font = face(28, 700); if (CALM.mode) { const n = g.measureText(text).width; tint(side > 0 ? tx : tx - n, ly, n, 28); }
    g.fillStyle = tone(col); g.fillText(text, tx, ly);
    g.fillStyle = css('--ink3'); g.font = face(12); if (b) { const all = 'usually ' + range[k]; g.fillText(g.measureText(all).width > plan.room ? range[k] : all, tx, ly + 23); }
  });
  // the last hour, clockwise, ending at the top
  const pts = S.hour || [], a = t => (t - now + 3600e3) / 3600e3 * Math.PI * 2 - Math.PI / 2;
  g.lineWidth = 12; g.strokeStyle = css('--raise'); g.beginPath(); g.arc(cx, cy, R + 20, 0, Math.PI * 2); g.stroke();
  g.lineWidth = 12; for (const p of pts) { const q = Math.max(p.c, p.g) / 100; g.globalAlpha = .2 + .8 * q; g.strokeStyle = css('--r-x'); g.beginPath(); g.arc(cx, cy, R + 20, a(p.t), a(p.t + (S.hourStep || 6000)) + .002); g.stroke(); } g.globalAlpha = 1;
  g.strokeStyle = css('--lag'); g.lineWidth = 16; for (const i of S.inc.values()) if (i.t1 > now - 3600e3 && isLag(i)) { const s = a(Math.max(i.t0, now - 3600e3)); g.beginPath(); g.arc(cx, cy, R + 20, s, Math.max(s + .02, a(i.t1))); g.stroke(); }
  g.fillStyle = css('--ink3'); g.font = face(11); g.textAlign = 'center'; g.textBaseline = 'middle';
  g.fillText('now', cx, cy - R - 36); g.fillText('30 min ago', cx, cy + R + 37);
  if (S.pin != null) { const s = a(S.pin); g.strokeStyle = css('--ink'); g.lineWidth = 3; g.beginPath(); g.moveTo(cx + Math.cos(s) * (R + 10), cy + Math.sin(s) * (R + 10)); g.lineTo(cx + Math.cos(s) * (R + 32), cy + Math.sin(s) * (R + 32)); g.stroke(); }
  // the middle says how it feels
  g.fillStyle = css('--halo'); g.beginPath(); g.arc(cx, cy, r0 - 5, 0, Math.PI * 2); g.fill(); g.fillStyle = css('--ink'); g.textAlign = 'center';
  if (dialOn && plan.inside) {
    const s = range[dialOn] || 'not known yet'; let z = Math.min(20, r0 * .3); g.font = face(z, 700); z *= Math.min(1, r0 * 1.66 / g.measureText(s).width); g.font = face(z, 700); g.fillText(s, cx, cy + r0 * .2);
    g.fillStyle = css('--ink2'); g.font = face(Math.min(13, r0 * .2)); g.fillText(RES[dialOn].name, cx, cy - r0 * .34); g.fillText('usually', cx, cy - r0 * .08); return;
  }
  const big = t.fp ? String(Math.round(t.fp)) : inet(t) > 0 ? String(Math.round(inet(t))) : pct(t.c); g.font = face(r0 * .62, 700); g.fillText(big, cx, cy - r0 * .1);
  if (r0 > 22) { const s = t.fp ? 'frames a second' : inet(t) > 0 ? 'ms ping' : 'processor'; g.fillStyle = css('--ink2'); g.font = face(13); g.font = face(13 * Math.min(1, r0 * 1.6 / g.measureText(s).width)); g.fillText(s, cx, cy + r0 * .38); }
}
async function loadHour() { if (S.look !== 'dial') return; const now = Date.now(); try { S.hour = await api(`/api/range?from=${now - 3600e3}&to=${now}&n=360`); S.hourStep = 10e3; } catch { } }

// ---------- the buttons on a selection ----------
function lagButton(a, b) { const l = lagIn(a, b); if (!l.length) return []; const k = btn('solid', l.length > 1 ? `Why ${l.length} lag moments?` : 'Why the orange?', () => l.length > 1 ? whyMenu(l, k) : openIncident(l[0].id)); return [k]; }
function pill() {
  const p = $('#pill'), on = S.sel && !S.dragged && S.look === 'lanes'; p.hidden = !on; if (!on) return; const [a, b] = S.sel; if (b < S.view[0] || a > S.view[1]) { p.hidden = true; return; }
  if (p.dataset.k !== a + '-' + b) { p.dataset.k = a + '-' + b; p.replaceChildren(el('b', '', dur(b - a)), ...lagButton(a, b), btn('ghost', 'Zoom', zoomSel), btn('ghost', 'Clear', () => goLive())); }
  const w = p.offsetWidth, x = (Math.max(0, X(a)) + Math.min(W, X(b))) / 2; p.style.left = Math.max(4, Math.min(W - w - 4, x - w / 2)) + 'px';
}
$('#pill').addEventListener('pointerdown', e => e.stopPropagation()); $('#pill').addEventListener('pointerup', e => e.stopPropagation());
