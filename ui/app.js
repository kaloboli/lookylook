'use strict';
// ---------- where the timeline data comes from ----------
function setView() { if (S.live) { const end = S.last ? S.last.t + 1000 : Date.now(); if (S.since0) S.span = (end - S.since0) / 1000; S.view = [end - S.span * 1000, end]; } }
let rangeN = 0, rangeT = 0;
async function load(force) {
  setView();
  if (S.live && S.span <= 900) { S.pts = S.ring; return paint(); }
  const now = Date.now(), every = S.live ? Math.max(2000, S.span * 1000 / 400) : 1e12;
  if (!force && now - rangeT < every) return paint();
  rangeT = now; const n = ++rangeN;
  const [a, b] = S.view, pad = (b - a) * .02;
  try { const v = await api(`/api/range?from=${Math.round(a - pad)}&to=${Math.round(b + pad)}&n=1000`); if (n === rangeN) { S.pts = v; paint(); } } catch { }
}
function paint() { if (document.hidden) return; if (S.page !== 'board') return headline(); drawLook(); drawCharts(true); if (S.look === 'lanes' || S.look === 'score') rail(); if (S.look === 'lanes') labels(); headline(); dayWindow(); }

async function loadDay() {
  const now = Date.now();
  try { S.day = await api(`/api/range?from=${now - 864e5}&to=${now}&n=700`); } catch { return; }
  drawDay();
}
function drawDay() {
  const f = fit($('#daycv')); if (!f) return; const { g, w, h } = f;
  g.fillStyle = css('--raise'); g.fillRect(0, 0, w, h);
  const now = Date.now(), x = t => (t - now + 864e5) / 864e5 * w, bw = Math.max(1, w / 700) + .6;
  g.fillStyle = fade(g, css('--r-x'), 0, h, 1, .6); for (const p of S.day) { const q = Math.max(1.5, Math.max(p.c, p.g) / 100 * (h - 4)); g.fillRect(x(p.t), h - q, bw, q); }
  g.fillStyle = css('--lag'); for (const i of S.inc.values()) if (i.t1 > now - 864e5 && isLag(i)) g.fillRect(x(i.t0) - .5, 0, Math.max(1.5, x(i.t1) - x(i.t0)), h * .45);
}
function dayWindow() {
  const e = $('#daywin'), w = $('#daywrap').clientWidth, now = Date.now(), at = S.look === 'flow' || S.look === 'dial', v = at ? [S.pin ?? now, S.pin ?? now] : S.view;
  const a = Math.max(0, (v[0] - now + 864e5) / 864e5 * w), b = Math.min(w, (v[1] - now + 864e5) / 864e5 * w);
  e.hidden = b <= 0; e.style.left = Math.min(a, w - 5) + 'px'; e.style.width = Math.max(5, b - a) + 'px';
}
$('#daywrap').onclick = e => {
  const r = e.currentTarget.getBoundingClientRect(), t = Date.now() - 864e5 + (e.clientX - r.left) / r.width * 864e5;
  if (S.look === 'flow' || S.look === 'dial') return pin(t);
  const sp = Math.min(S.span, 1800) * 1000; goTo(t - sp / 2, t + sp / 2);
};

function goTo(a, b) {
  const now = S.last ? S.last.t + 1000 : Date.now();
  if (b >= now) { a -= b - now; b = now; }
  S.live = false; S.since0 = null; S.view = [a, b]; S.span = (b - a) / 1000; whoT = scoreT = 0; S.who = S.score = null; mode(); load(true); mark();
}
function goLive(span, since) { // on its own it goes back to the length that was chosen last, or to a day that was open
  S.from = null; if (span) S.since0 = since || null; S.span = span || store('span') || 300;
  S.live = true; S.pin = null; S.pinTick = null; S.sel = null; S.open = null; S.hover = null; whoT = scoreT = 0; S.who = S.score = null; S.smooth.clear(); mode(); load(true); side(); netList(); lagList(); mark();
}
// the past must never be mistaken for now
function mode() {
  const past = !S.live || S.pin != null;
  $('#board').classList.toggle('past', past); const g = $('#golive'); g.hidden = !past; ranges.show();
}
const ranges = rangeButton({
  board: true, get: () => S.live ? S.since0 ? { since: S.since0 } : { span: S.span } : { from: S.view[0], to: S.view[1] },
  set(r) { if (r.to) { S.pin = S.pinTick = S.sel = S.open = null; goTo(r.from, r.to); side(); netList(); lagList(); return; } if (r.span) store('span', r.span); goLive(r.span || (Date.now() - r.since) / 1000, r.since); },
  slide: true, // the timeline keeps up while the slider moves
}); $('.ranges').prepend(ranges);
$('#golive').onclick = () => goLive();

async function pin(t) {
  t = Math.floor(t / 1000) * 1000;
  if (S.last && t > S.last.t) t = S.last.t;
  if (S.live) { S.live = false; S.pts = S.pts.slice(); }
  S.pin = t; S.sel = null; S.open = null; mode();
  S.pinTick = null; if (S.look === 'lanes' || S.look === 'score') paint();
  try { const k = await api('/api/at?t=' + t); if (S.pin === t) { S.pinTick = k; if (k) S.pin = k.t; } } catch { }
  paint(); side(); netList(); lagList(); mark();
}
async function select(a, b) {
  if (S.live) { S.live = false; S.pts = S.pts.slice(); }
  S.sel = [a, b]; S.pin = null; S.open = null; S.pinTick = null; mode(); paint();
  try { const k = await api(`/api/span?from=${Math.round(a)}&to=${Math.round(b)}`); if (S.sel && S.sel[0] === a) S.pinTick = k; } catch { }
  side(); netList(); mark();
}
function nearest(t) {
  const p = S.pts; if (!p.length) return null;
  let a = 0, b = p.length - 1;
  while (a < b) { const m = (a + b + 1) >> 1; if (p[m].t <= t) a = m; else b = m - 1; }
  return p[a];
}
plot.addEventListener('pointermove', e => {
  const x = e.clientX - plot.getBoundingClientRect().left;
  S.hover = Math.min(T(Math.max(0, Math.min(W, x))), S.last ? S.last.t + 999 : 1e15);
  if (S.drag != null && Math.abs(x - S.drag) > 4) { S.sel = [T(Math.max(0, Math.min(x, S.drag))), T(Math.min(W, Math.max(x, S.drag)))]; S.dragged = true; }
  labels(); marks(); plotLag(x);
});
plot.addEventListener('pointerleave', () => { S.hover = null; labels(); marks(); plotLag(); });
plot.addEventListener('pointerdown', e => { if (e.button || e.target.closest('#pill')) return; plot.setPointerCapture(e.pointerId); S.drag = e.clientX - plot.getBoundingClientRect().left; S.dragged = false; });
plot.addEventListener('pointerup', e => {
  const x = e.clientX - plot.getBoundingClientRect().left, d = S.dragged; if (S.drag == null) return; S.drag = null; S.dragged = false; used();
  if (d && S.sel) select(S.sel[0], S.sel[1]); else if (!openAt(T(x), 4 / W * (S.view[1] - S.view[0]))) pin(T(x)); plotLag();
});

// ---------- the one line that matters ----------
// It sits in the header, beside the clock, and in the window's own title, so it also shows in the taskbar.
function headline() {
  if (S.page === 'board') ranges.show();
  const box = $('#headline'), h = $('#headline b'), p = $('#headline small'), now = S.last ? S.last.t : Date.now();
  const put = (a, b, lag, id) => {
    const name = a + ' · LookyLook'; if (document.title !== name) document.title = name; if (h.textContent === a && p.textContent === b && box.lag === id) return;
    h.textContent = a; p.textContent = b; box.title = a + '\n' + b; box.lag = id; box.className = lag ? 'lag' : S.live ? '' : 'then'; callout(); placeHeadline();
  };
  const cause = why;
  if (S.open && S.inc.get(S.open)) { const i = S.inc.get(S.open); if (!believed(i)) return put('You called this a false alarm', i.title + ' at ' + clock(i.t0) + '. It no longer counts.'); if (normal(i)) return put('Normal use at ' + clock(i.t0), i.aside + '.'); return put(cause(i), i.title + ' at ' + clock(i.t0) + '. ' + i.what + '.', true, i.id); }
  if (S.sel) return put(clock(S.sel[0]) + ' to ' + clock(S.sel[1]), 'Averages over this stretch of ' + dur(S.sel[1] - S.sel[0]) + '.');
  if (S.pin != null) return put('Rewound to ' + clock(S.pin) + (sameDay(S.pin, Date.now()) ? '' : ', ' + new Date(S.pin).toLocaleDateString('en-GB', { weekday: 'long' })), 'The whole board shows that second. Arrow keys step.');
  if (!S.live) return put(clock(S.view[0], false) + ' to ' + clock(S.view[1], false) + (sameDay(S.view[0], Date.now()) ? '' : ', ' + new Date(S.view[0]).toLocaleDateString('en-GB', { weekday: 'long' })), 'Click a moment to see what every program was doing.');
  const all = [...S.inc.values()].filter(isLag).sort((a, b) => b.t1 - a.t1), l = all.find(i => !i.arch);
  if (!S.last) return put('Starting to record', 'The first readings take a few seconds.');
  if (l && now - l.t1 < 60000) return put(cause(l), l.title + ' ' + (now - l.t1 < 3000 ? 'just now' : ago(now - l.t1) + ' ago') + '. ' + l.what + '.', true, l.id);
  const f = all.find(i => FELT.has(i.kind)), since = Math.max(f ? f.t1 : 0, S.since || 0), every = all.filter(i => sameDay(i.t0, now) && FELT.has(i.kind)), today = every.filter(i => !i.arch), away = every.length - today.length;
  put('Smooth for ' + ago(now - since), today.length ? `${today.length} lag ${today.length > 1 ? 'moments' : 'moment'} today, the last at ${clock(today[0].t0, false)}` : away ? `Today’s ${away > 1 ? away + ' lag moments are' : 'lag moment is'} archived` : 'No lag recorded today');
}

// Beside the menu where there's room to read it, otherwise on a line of its own across the whole board.
function placeHeadline() {
  const top = $('#top'), box = $('#headline'), used = [...top.children].filter(e => e !== box).reduce((n, e) => n + e.offsetWidth + 20, 0), pad = getComputedStyle(top), up = top.clientWidth - parseFloat(pad.paddingLeft) - parseFloat(pad.paddingRight) - used >= 300 && innerWidth > 1100;
  if (up === (box.parentNode === top)) return; up ? top.insertBefore(box, $('#top .right')) : $('#board').prepend(box);
}
// What the callout may show is a choice: everything, only trouble, or nothing. Dismissed, it stays away until the next thing happens.
const CALLOUT = [['all', 'Always'], ['lag', 'Only when something goes wrong'], ['off', 'Never']];
let hushed = null;
function callout() { const box = $('#headline'), as = store('callout') || 'all', id = box.lag; if (id && id !== hushed) hushed = null; box.hidden = as === 'off' || (S.open && S.page === 'board') || (id ? id === hushed && id !== S.open : S.live && (hushed !== null || as === 'lag')); $('#headline .hx').hidden = !id; }
function hush() { hushed = $('#headline').lag; callout(); toast('Dismissed until something new happens', () => { hushed = null; callout(); }); }
$('#headline .hx').append(svg('M4 4l8 8M12 4l-8 8', 1.8)); $('#headline .hx').onclick = hush;
$('#headline').ctx = () => { const i = S.inc.get($('#headline').lag), as = store('callout') || 'all'; return { title: { text: 'This callout' }, items: [...(i ? [{ t: 'See why', fn: () => openIncident(i.id) }, { t: 'Dismiss', fn: hush }, { t: 'It’s a false alarm', fn: () => judgeLag([i], -1) }, SEP] : []), ...CALLOUT.map(([v, t]) => ({ t: 'Show it: ' + low(t), on: v === as, fn: () => { store('callout', v); hushed = null; callout(); } }))] }; };
$('#headline .hsay').onclick = () => { const id = $('#headline').lag; if (id && S.inc.has(id)) openIncident(id); else if (S.page !== 'board') go('board'); };
new ResizeObserver(placeHeadline).observe($('#top')); new ResizeObserver(placeHeadline).observe($('#nav'));

// ---------- the three lists along the bottom ----------
function lagRow(i) {
  const c = i.causes[0] || {}, r = el('button', 'row lagrow' + (i.id === S.open ? ' on' : ''));
  add(r, icon(c.app, c.lane), add(el('span', 't'), el('b', '', why(i)), el('small', '', i.title + ', ' + low(i.what))), el('span', 'w', when(i.t0)));
  r.onclick = () => openIncident(i.id); if (!i.old && !i.open) tuck(r, 'lag', [i.id], !i.arch); return ctx(r, () => lagMenu(i));
}
function fill(box, rows, empty) { const t = box.scrollTop; box.replaceChildren(...(rows.length ? rows : [el('p', 'empty', empty)])); box.scrollTop = t; }
function lagList() { for (const p of on('lag')) lagPanel(p); }
function lagPanel(p) {
  if (!p.seen || p.casing) return; const got = given(p), mine = i => !got || blamed(i, got.app), all = [...S.inc.values()].filter(mine), live = all.filter(i => !i.arch && !normal(i)).sort((a, b) => b.t0 - a.t0), row = i => { const r = lagRow(i); r.addEventListener('click', () => pick(p, { app: (i.causes[0] || {}).app, time: [i.t0, i.t1] })); r.classList.toggle('picked', picked(p, 'time', i.t0)); return r; };
  p.clear.hidden = !live.length || p.tab !== 'recent'; p.clear.onclick = () => archive('lag', live.filter(i => !i.open).map(i => i.id));
  const none = got ? `${app(got.app).name} hasn’t been blamed for any.` : '';
  if (p.tab === 'recent') return fill(p.list, live.slice(0, 40).map(row), none || (all.some(i => i.arch) ? 'All archived. The next stutter or freeze shows up here with its cause.' : 'Nothing yet. The next stutter or freeze shows up here with its cause.'));
  fill(p.list, offenders().filter(o => !got || o.c.app === got.app).map(o => {
    const r = el('button', 'row lagrow'); add(r, icon(o.c.app, o.c.lane), add(el('span', 't'), el('b', '', culprit(o.c)), el('small', '', `${harm(o)}, ${o.n} ${o.n > 1 ? 'times' : 'time'} this week`)), el('span', 'w', when(o.last))); r.onclick = () => { pick(p, { app: o.c.app }); openIncident(newest(o)); }; return r;
  }), none || 'Nothing got in your way more than once this week.');
}

// One row per program, however many addresses it talks to. The services are one click away.
const siteOf = c => c.s || c.h || c.a;
function connsNow() { // what was talking at the moment the board shows
  if (CALM.sites) return calmConns();
  const then = S.pin != null || S.sel || S.open, past = then ? S.pinTick : null, now = Date.now();
  return then && !past ? [] : past ? (past.n || []).map(c => ({ ...c, ei: c.i || 0, eo: c.o || 0 })) : [...S.conns.values()].filter(c => now - c.at < 10000);
}
function netList() { const l = on('net'); if (!l.length) return; const src = connsNow(); for (const p of l) netPanel(p, src); }
function netPanel(p, src) {
  if (!p.seen) return; const then = S.pin != null || S.sel || S.open, m = new Map(), got = given(p); p.when.textContent = then || CALM.mode ? whenText() : 'last 10 seconds';
  if (got) src = src.filter(got.dev ? c => got.dev.includes(c.a) : got.site ? c => siteOf(c) === got.site : c => c.k === got.app);
  for (const c of src) { let o = m.get(c.k); if (!o) m.set(c.k, o = { k: c.k, i: 0, o: 0, r: 0, s: new Map() }); o.i += c.ei; o.o += c.eo; o.r = Math.max(o.r, c.r || 0); if (c.ai != null) { o.i = c.ai; o.o = c.ao; } const n = siteOf(c), q = o.s.get(n) || { s: n, i: 0, o: 0, n: 0, at: new Map() }; q.i += c.ei; q.o += c.eo; q.n++; if (n === NONAME && c.a && c.a !== n) q.at.set(c.a, (q.at.get(c.a) || 0) + c.ei + c.eo); o.s.set(n, q); }
  const l = [...m.values()].sort((a, b) => b.i + b.o - a.i - a.o), out = [], arrows = x => (x.o > x.i ? '↑ ' : '↓ ') + rate(Math.max(x.i, x.o)), feeds = feeding(p);
  for (const o of l.slice(0, 20)) {
    const s = [...o.s.values()].sort((a, b) => b.i + b.o - a.i - a.o), open = p.open.has(o.k), r = el('button', 'row netrow' + (picked(p, 'app', o.k) ? ' picked' : ''));
    add(r, icon(o.k), add(el('span', 't'), el('b', '', app(o.k).name), el('small', '', (s.length === 1 && app(o.k).name.includes(s[0].s) ? 'its own servers' : siteText(s)) + (o.r ? ', ' + ms(o.r) + ' away' : ''))), el('span', 'w', arrows(o)), chev(open)); r.setAttribute('aria-expanded', String(open)); r.title = open ? 'Fold away' : 'Show each service'; ctx(r, () => appMenu(o.k, 'n'));
    r.onclick = () => { if (feeds) p.open.clear(); open ? p.open.delete(o.k) : p.open.add(o.k); pick(p, open ? null : { app: o.k }); netList(); }; out.push(r);
    if (open) {
      const d = el('div', 'svcs small'); for (const q of s.slice(0, 10)) { const ips = [...q.at].sort((a, b) => b[1] - a[1]).map(x => x[0]), v = add(ctx(el(feeds ? 'button' : 'div', 'svc'), () => siteMenu(q.s, o.k, ips)), siteName(q.s, o.k, ips), el('span', 'w', q.n > 1 ? q.n + ' addresses' : ''), el('span', 'w', arrows(q))); if (feeds) { const was = picked(p, 'site', q.s); v.classList.toggle('picked', was); v.onclick = () => { pick(p, was ? { app: o.k } : { app: o.k, site: q.s }); netList(); }; } d.append(v); }
      add(d, link('Open its history', () => go('program', o.k, 'n'))); out.push(d);
    }
  }
  const quiet = !got ? (then ? 'Nothing was using the internet then.' : 'Quiet. Nothing is using the internet.') : got.dev || got.site ? `Nothing ${then ? 'was talking to ' + got.name + ' then' : 'is talking to ' + got.name}.` : `${got.name} ${then ? 'wasn’t using the internet then' : 'isn’t using the internet'}.`;
  fill(p.list, out, srcBad('kernel') || quiet);
}
// What the menu's badges and every Flags panel show
function lookList() {
  const f = [...S.flags.values()].filter(x => !put_away(x)).sort((a, b) => b.sev - a.sev || b.t - a.t), e = [...S.events.values()].filter(x => x.rank >= 2 && !x.arch).sort((a, b) => b.rank - a.rank || b.last - a.last);
  if (S.page === 'board') for (const p of on('look')) lookPanel(p, f, e);
  const n = f.filter(x => x.sev >= 2).length, b = $('#nflags'); b.hidden = !n; b.textContent = n; $('#nsrc').hidden = ![...S.src.values()].some(s => s.ok === 2);
}
function lookPanel(p, f, e) {
  if (!p.seen) return; const got = given(p), out = []; if (got) { const exe = (app(got.app).exe || '?').toLowerCase(); f = f.filter(x => x.app === got.app); e = e.filter(x => (x.key + ' ' + x.sample).toLowerCase().includes(exe)); }
  const row = (sev, a, b, c, fn) => { const r = el('button', 'row lookrow'); add(r, sevIcon(sev), add(el('span', 't'), el('b', '', a), el('small', '', b)), el('span', 'w', c)); r.onclick = fn; out.push(r); return r; }; p.clear.hidden = !f.length && !e.length; p.clear.onclick = () => clearLook(f.map(x => x.id), e.map(x => x.key));
  for (const x of f) tuck(ctx(row(x.sev, x.title, x.why, when(x.t), () => { pick(p, x.app ? { app: x.app } : null); if (!feeding(p) || !x.app) go('flags', x.id); }), () => flagMenu(x)), 'flag', [x.id]);
  for (const x of e.slice(0, 12)) tuck(ctx(row(x.rank, x.title, x.plain || x.sample, (x.count > 1 ? x.count + ' times, ' : '') + when(x.last), () => go('log', x.key)), () => eventMenu(x)), 'event', [x.key]);
  fill(p.list, out, got ? `Nothing about ${app(got.app).name}.` : S.flags.size + S.events.size ? 'Nothing new. What you archived is still on both pages.' : 'Nothing suspicious, nothing broken.');
}

// flags and log entries share a panel, so they are archived, and brought back, together
async function clearLook(flags, events, on = true) { await archive('flag', flags, on, true); await archive('event', events, on, true); const n = flags.length + events.length; toast(on ? `${n} archived. ${n > 1 ? 'They come' : 'It comes'} back if ${n > 1 ? 'they happen' : 'it happens'} again.` : 'Back on the list', () => clearLook(flags, events, !on)); }

// ---------- moving between pages; the back button works ----------
function go(page, ...a) {
  const rep = a[2] === true && location.hash.startsWith('#program/'), h = '#' + [page, ...a.filter(x => typeof x === 'string').map(encodeURIComponent)].join('/');
  if (rep) { history.replaceState(null, '', h); return route(true); } if (location.hash === h) return route(); location.hash = h;
}
function route(keep) {
  const [page, a, b] = (location.hash.slice(1) || 'board').split('/').map(decodeURIComponent), known = ['board', 'programs', 'program', 'network', 'lag', 'devices', 'tuning', 'flags', 'log', 'settings'].includes(page) ? page : 'board';
  S.page = known; S.token = null; if (known !== 'board') { restyle(null); arrange(false); closeCase(); } $('#board').hidden = known !== 'board'; $('#page').hidden = known === 'board'; $('#card').hidden = true; closePick();
  $$('#nav a').forEach(x => { if (x.dataset.page === known || (known === 'program' && x.dataset.page === 'programs')) x.setAttribute('aria-current', 'page'); else x.removeAttribute('aria-current'); });
  boardButton(); if (known === 'board') { place(); const rs = S.restore; S.restore = null; if (rs) { lookList(); drawDay(); return restore(rs); } mode(); load(true); side(); lagList(); netList(); lookList(); drawDay(); if (S.openNext) { const n = S.openNext; S.openNext = null; openIncident(n); } return; }
  if (!keep) $('#page').scrollTop = 0;
  ({ programs: () => usagePage(RES[a] ? a : S.res || 'c'), network: () => { S.netview = ['home', 'programs', 'extensions'].includes(a) ? a : store('netview') || 'programs'; if (a) store('netview', S.netview); S.netview === 'home' ? homePage() : S.netview === 'extensions' ? extPage() : usagePage('n', true); }, program: () => programPage(a, b, keep), lag: lagPage, devices: devicesPage, tuning: tunePage, flags: () => { if (a) { S.flagOpen.set(a, true); S.flagShelf = !!(S.flags.get(a) && put_away(S.flags.get(a))); S.flagAt = a; } flagsPage(); }, log: () => logPage(a), settings: () => { S.setTab = ['look', 'keys', 'data'].includes(a) ? a : 'record'; settingsPage(); } })[known]();
}
addEventListener('hashchange', () => route());

// ---------- the live feed ----------
let paintQ;
function later() { if (!paintQ) paintQ = setTimeout(() => { paintQ = 0; if (document.hidden) return; if (S.page === 'board') { paint(); lagList(); lookList(); } else { lookList(); if (S.page === 'lag' && !S.lagOf || S.page === 'flags' && !$('#page:hover')) relist(); if (S.page === 'settings' && S.setTab === 'data' && !$('#page:hover') && !$('#page :focus')) settingsPage(); } }, 80); }
function onTick(t) {
  S.last = t; if (t.fg && S.apps[t.fg]) S.apps[t.fg].front = t.t; S.ring.push({ ...t, a: undefined, n: undefined }); if (S.ring.length > 1000) S.ring.splice(0, S.ring.length - 940);
  if (!S.since) S.since = S.ring[0].t;
  const now = Date.now();
  for (const c of t.n || []) { const k = c.k + c.a + c.p, o = S.conns.get(k); if (o) { o.at = now; o.h = c.h || o.h; o.s = c.s || o.s; o.ei += ((c.i || 0) - o.ei) * .35; o.eo += ((c.o || 0) - o.eo) * .35; o.r = c.r || o.r; } else S.conns.set(k, { ...c, at: now, ei: c.i || 0, eo: c.o || 0 }); }
  if (t.t % 60000 === 0) for (const [k, c] of S.conns) if (now - c.at > 60000) S.conns.delete(k);
  if (document.hidden) { if (t.t % 10000 === 0) headline(); return; } // the taskbar still shows it
  $('#clock').textContent = clock(now, false);
  const me = (t.a || []).filter(a => /^lookylook/i.test(app(a.k).exe)), use = f => me.reduce((n, a) => n + (a[f] || 0), 0), all = use('m'), own = t.om || 0;
  $('#cost').textContent = me.length ? `LookyLook uses ${pct(use('c'))}, ${mb(all)}` + (own && all - own > 1 ? ` (${mb(own)} to record)` : '') : ''; $('#clock').title = $('#cost').textContent;
  $('#cost').title = own && all - own > 1 ? `The recorder uses ${mb(own)}. This window uses ${mb(all - own)}, which you get back by closing it. Recording carries on.` : 'The recorder and this window. Closing the window gives its memory back, and recording carries on.';
  if (S.page === 'tuning') tuneLive(t);
  if (S.page !== 'board') return headline();
  if (CALM.mode && S.live && Date.now() - CALM.at > (S.span > 2400 ? 15e3 : 1900)) calmApps();
  if (S.live) { load(); for (const p of on('programs')) programs(p); netList(); }
}
const ON = {
  tick: onTick,
  devices: () => loadDevices().then(() => { if (S.page === 'devices') devicesPage(true); }),
  net: s => { homeBadge(s); if (homeOn()) homePage(); },
  app: a => { S.apps[a.id] = a; if (a.icon) noIcon.delete(a.id); },
  incident: i => { S.inc.set(i.id, i); if (S.page === 'board') drawDay(); if (S.open === i.id && !$('.casebox:hover')) side(); later(); },
  drop: id => { S.inc.delete(id); later(); },
  arch: a => { setArch(a.what, a.ids, a.on); if (!document.hidden) relist(); },
  mark: m => { setMark(m.what, m.ids, m.mark); if (!document.hidden) relist(); },
  flag: f => { const was = S.flags.get(f.id), known = was && was.t === f.t; S.flags.set(f.id, f); later(); if (f.sev === 3 && !f.known && !known) toast(f.title); },
  event: g => { S.events.set(g.key, g); later(); },
  beat: b => { S.beats.set(b.id, b); later(); },
  update: u => { S.up = u; updateBar(); later(); },
  source: s => { S.src.set(s.key, s); later(); },
};
async function boot() {
  if (window.mine && !(window.chrome && chrome.webview) && !Object.keys(window.chosen || {}).length) { window.mine = false; api('/api/looks', { looks: Object.fromEntries(Object.entries(localStorage).filter(([k]) => k.startsWith('bb.'))) }).catch(() => { }); }
  const b = await api('/api/boot');
  if (S.version && S.version !== b.version) return location.reload(); // LookyLook was updated while this window was open
  $('#ver').textContent = b.version || '';
  Object.assign(S, { version: b.version, apps: b.apps, set: b.settings, pc: b.pc, auto: b.autostart, autoNote: b.autostartNote, demo: b.demo, size: b.size, learning: b.learning, last: b.last, up: b.update });
  S.oldLag = null; S.inc = new Map((b.incidents || []).map(i => [i.id, i])); S.flags = new Map((b.flags || []).map(f => [f.id, f])); S.events = new Map((b.events || []).map(e => [e.key, e])); S.beats = new Map((b.beats || []).map(x => [x.id, x])); S.src = new Map((b.sources || []).map(s => [s.key, s]));
  if (S.set.bare) bareLinks(); useBoards(b.boards); $('#demo').hidden = !b.demo; $('#welcome').hidden = b.demo || b.autostart || b.settings.welcomed; $('#clock').textContent = clock(Date.now(), false); updateBar();
  const to = b.last ? b.last.t : Date.now(); S.ring = await api(`/api/range?from=${to - 905e3}&to=${to}&n=4000`);
  if (b.greet) welcome(); else starting(false);
  S.since = b.oldest || (S.ring[0] && S.ring[0].t) || Date.now(); loadDay(); loadHour(); lookList(); loadInsights(); setTimeout(loadDevices, 2500); loadHome().catch(() => { });
}
function connect() {
  const s = new EventSource('/api/stream'); let first = true;
  s.onopen = () => { $('#lost').hidden = true; if (!first) boot().then(() => S.page === 'board' && load(true)).catch(() => { }); first = false; };
  s.onerror = () => { $('#lost').hidden = false; };
  s.onmessage = e => { const m = JSON.parse(e.data); ON[m.k] && ON[m.k](m.d); };
}
$('#wyes').onclick = async () => { try { await api('/api/autostart', { on: true }); S.auto = true; toast('LookyLook now starts with Windows'); } catch (e) { return toast(e.message); } done(); };
$('#wno').onclick = () => { done(); toast('You can turn it on later in Settings'); };
function done() { $('#welcome').hidden = true; setTimeout(updateBar, 50); S.set.welcomed = true; api('/api/settings', { settings: S.set }).catch(() => { }); setTimeout(paint, 50); }
document.addEventListener('visibilitychange', () => { if (!document.hidden && S.last) { rangeT = 0; if (S.page === 'board') { load(true); side(); lagList(); lookList(); } } });
new ResizeObserver(() => { if (S.page === 'board') { paint(); drawDay(); } }).observe($('#stage'));
setInterval(loadDay, 120e3); setInterval(loadHour, 10e3); setInterval(() => { if (!document.hidden) loadInsights(); }, 20e3);
{ $('meta[name=theme-color]').content = css('--page'); frameTone(); optics(); dressMini(); }
buildLanes(); mode();
document.fonts.load('13px ' + css('--font')).finally(() => boot().then(() => { route(); setLook(['score', 'flow', 'dial'].includes(store('look')) ? store('look') : 'lanes'); connect(); }).catch(e => { console.error(e); $('#lost').hidden = false; setTimeout(() => location.reload(), 4000); }));
