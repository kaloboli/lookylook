'use strict';
// ---------- the kinds of panel ----------
// make builds one, draw fills it, gives and takes say what it can pass on and
// what can filter it, least is the smallest size it can be read at, and tidy
// checks settings that come back from disk. A chart also redraws when resized.
function heading(p, title, ...more) { p.chip = el('span', 'from'); return add(el('header'), add(el('h2'), ...title), p.chip, ...more); }
const pageLink = (t, h) => { const a = el('a', '', t); a.href = h; return a; };
const list = p => { p.list = el('div', 'scroll'); return p.list; };
const SPANS = [[0, 'Same as the timeline'], [300, 'Last 5 minutes'], [900, 'Last 15 minutes'], [1800, 'Last 30 minutes'], [3600, 'Last hour'], [7200, 'Last 2 hours'], [21600, 'Last 6 hours'], [86400, 'Last 24 hours'], [604800, 'Last 7 days'], [2592000, 'Last 30 days']];
const tidyChart = s => ({ span: SPANS.some(x => x[0] === s.span) ? s.span : 0, app: /^[0-9a-f]{6,40}$/.test(s.app) ? s.app : null });

const TYPES = {
  time: { name: 'Timeline', about: 'Every reading on one clock', one: true, least: [780, 380], gives: ['time'], takes: [], never: 'The timeline sets the clock for every panel, so it follows none', draw() { } },
  programs: { name: 'Programs', about: 'Who is using what, right now', least: [380, 240], gives: ['app'], takes: ['app', 'site'], draw: p => programs(p, true),
    make(p) { Object.assign(p, { filter: '', cards: new Set(), order: [], orderAt: 0, winOpen: false, sort: p.id === 'programs' ? 'board' : 'board-' + p.id }); } },
  lag: { name: 'Lag', about: 'The latest lag, and what keeps causing it', least: [300, 170], gives: ['app', 'time'], takes: ['app'], draw: p => lagPanel(p),
    make(p) {
      p.tab = 'recent'; p.clear = btn('lnk', 'Archive all'); p.clear.title = 'Off this list, still on record'; const tabs = el('div', 'tabs');
      for (const [k, t] of [['recent', 'Latest'], ['repeat', 'Repeat offenders']]) { const b = btn('', t, () => { p.tab = k; [...tabs.children].forEach(x => x.setAttribute('aria-pressed', String(x === b))); lagPanel(p); }); b.dataset.lag = k; b.setAttribute('aria-pressed', String(k === p.tab)); tabs.append(b); }
      p.el.append(heading(p, [pageLink('Lag', '#lag')], p.clear, tabs), list(p));
    } },
  net: { name: 'Network', about: 'Who is using the internet, and for what', least: [280, 170], gives: ['app', 'site'], takes: ['app', 'site', 'dev'], draw: p => netPanel(p, connsNow()),
    make(p) { p.open = new Set(); p.when = el('span', 'when'); p.homeA = el('a', 'lnk nethome'); p.homeA.href = '#network/home'; p.homeA.hidden = true; p.el.append(heading(p, [pageLink('Network', '#network/programs')], p.homeA, p.when), list(p)); homeLink(p); } },
  look: { name: 'Flags and Windows log', about: 'What’s suspicious or broken', least: [300, 170], gives: ['app'], takes: ['app'], draw: () => lookList(),
    make(p) { p.clear = btn('lnk', 'Archive all'); p.clear.title = 'Off this list, still on record'; p.el.append(heading(p, [pageLink('Flags', '#flags'), ' and ', pageLink('Windows log', '#log')], p.clear), list(p)); } },
  reading: { name: 'One reading', about: 'Any single reading, large', chart: true, least: [240, 130], gives: [], takes: p => LANES[p.set.lane].res ? ['app', 'time'] : ['time'], title: p => LANES[p.set.lane].name + ' chart', draw: drawReading,
    tidy: s => ({ lane: LANES[s.lane] ? s.lane : 'cpu', ...tidyChart(s) }), make: makeReading },
  activity: { name: 'One program', about: 'Everything one program uses', chart: true, least: [300, 250], gives: [], takes: ['app', 'time'], draw: drawActivity, tidy: tidyChart, make: makeActivity },
  heat: { name: 'Temperatures', about: 'How warm the processor, graphics card and drives are', least: [280, 170], gives: [], takes: ['time'], draw: drawHeat,
    make(p) { p.when = el('span', 'when'); p.el.append(heading(p, ['Temperatures'], p.when), list(p)); } },
  home: { name: 'Devices at home', about: 'What’s on your network, and is it fine', least: [280, 170], gives: ['dev'], takes: [], never: 'This list is always every device', draw: drawHome,
    make(p) { p.when = el('span', 'when'); p.el.append(heading(p, [pageLink('Devices at home', '#network/home')], p.when), list(p)); } },
  ab: { name: 'Running comparison', about: 'The setting you’re measuring now', chart: true, least: [340, 220], gives: [], takes: [], never: 'A comparison always looks at the whole PC', draw: drawAB,
    make(p) { p.body = el('div', 'abody'); p.el.append(heading(p, [pageLink('Measuring now', '#tuning')]), p.body); } },
};

// ---------- fetching, once for all, and never more often than it can change ----------
async function pull1(p, key, url, gap) {
  const now = Date.now(); if (p.key === key && now - p.at < gap) return; p.key = key; p.at = now; const n = p.n = (p.n || 0) + 1;
  try { const v = await api(url); if (n === p.n) { p.data = v; p.dkey = key; TYPES[p.type].draw(p); } } catch { }
}
const gapFor = s => !S.live ? 1e12 : s <= 900 ? 2500 : s <= 7200 ? 10000 : 60000;
function drawCharts(fetch) { if (S.page !== 'board') return; for (const p of panels.values()) if (p.seen && (p.type === 'reading' || p.type === 'activity' || p.type === 'heat')) { TYPES[p.type].draw(p, fetch); chipOf(p); } }
function viewOf(p) {
  const g = given(p), now = S.last ? S.last.t + 1000 : Date.now(); if (g && g.time) { const pad = Math.max(5e3, (g.time[1] - g.time[0]) * .1); return [g.time[0] - pad, Math.min(now, g.time[1] + pad)]; }
  if (p.set.span) { const e = S.live ? now : S.view[1]; return [e - p.set.span * 1000, e]; } return S.view;
}
const fixedView = (p, v) => S.live && !(given(p) || {}).time ? 'live' + (v[1] - v[0]) : v.map(Math.round).join('-');
const markNow = p => p.over != null ? p.over : S.pin != null ? S.pin : S.open && S.inc.get(S.open) ? (S.inc.get(S.open).t0 + S.inc.get(S.open).t1) / 2 : null;
const closest = (pts, t) => pts.length ? pts.reduce((a, p) => Math.abs(p.t - t) < Math.abs(a.t - t) ? p : a) : null;
function chartBox(p) { // rewinds on click, like the timeline
  const w = p.plot = el('div', 'cplot'), c = p.cv = el('canvas'); w.append(c); const at = e => { const r = c.getBoundingClientRect(), [a, b] = p.view || S.view; return a + Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * (b - a); };
  w.onpointermove = e => { p.over = at(e); TYPES[p.type].draw(p); }; w.onpointerleave = () => { p.over = null; TYPES[p.type].draw(p); }; w.onclick = e => { const t = at(e), [a, b] = p.view || S.view; if (openAt(t, 4 / w.clientWidth * (b - a))) return; if (t < S.view[0] || t > S.view[1]) { const h = S.span * 500; goTo(t - h, t + h); } pin(t); }; ctx(w, e => timeMenu(Math.floor(at(e) / 1000) * 1000)); return w;
}
function chartEnds(g, p, w, h, v0, v1) { // time along the bottom, and where the board is rewound to
  g.fillStyle = css('--line'); g.fillRect(0, h, w, 1); timeAxis(g, v0, v1, w, h + AX / 2 + 1); const x = t => (t - v0) / (v1 - v0) * w;
  if (S.pin != null && S.pin >= v0 && S.pin <= v1) { g.fillStyle = css('--ink'); g.fillRect(x(S.pin + 500) - 1, 0, 2, h); }
  if (p.over != null) { const s = clock(p.over, v1 - v0 < 864e5), n = g.measureText(s).width + 14, l = Math.max(0, Math.min(w - n, x(p.over) - n / 2)); g.fillStyle = css('--ink2'); g.fillRect(x(p.over), 0, 1, h); g.fillStyle = css('--ink'); g.beginPath(); g.roundRect(l, h + 3, n, 17, 9); g.fill(); g.fillStyle = css('--page'); g.textAlign = 'center'; g.textBaseline = 'middle'; g.fillText(s, l + n / 2, h + 12); }
}

// ---------- one reading, large ----------
function makeReading(p) { p.name = el('span'); p.warm = el('span', 'warm'); p.big = el('b', 'cval'); p.sub = el('p', 'csub'); const h = heading(p, [p.name, p.warm], p.big); p.el.append(h, p.sub, chartBox(p)); }
function wholePC(p, v0, v1, fetch) {
  const span = (v1 - v0) / 1000, got = given(p); if (v0 === S.view[0] && v1 === S.view[1]) return S.pts; if (S.live && span <= 900 && !(got && got.time)) return S.ring;
  const key = 'pc,' + fixedView(p, [v0, v1]); if (fetch) pull1(p, key, `/api/range?from=${Math.round(v0)}&to=${Math.round(v1)}&n=500`, gapFor(span)); return p.dkey && p.dkey.startsWith('pc,') && Array.isArray(p.data) ? p.data : [];
}
function drawReading(p, fetch) {
  const l = LANES[p.set.lane], got = given(p), who = l.res ? (got && got.app) || p.set.app : null, r = l.res && RES[l.res], [v0, v1] = p.view = viewOf(p), col = l.res ? r.col : '--r-x', span = (v1 - v0) / 1000; let pts, lane = l;
  p.name.textContent = who && !got ? l.name + ', ' + app(who).name : l.name; if (l.res && p.swk !== l.res) { p.swk = l.res; p.name.parentNode.querySelectorAll('.swatch').forEach(x => x.remove()); p.name.before(swatch(l.res)); } p.el.style.setProperty('--c', `var(${col})`);
  if (who) {
    const key = [who, l.res, fixedView(p, [v0, v1])].join(); if (fetch) pull1(p, key, `/api/program?id=${who}&from=${Math.round(v0)}&to=${Math.round(v1)}&n=300`, gapFor(span));
    const d = p.dkey && p.dkey.startsWith(who + ',') && p.data; pts = d ? calmRow(d.s[l.res], d.grid.step, d.grid.ok).map((v, i) => ({ t: d.grid.from + i * d.grid.step, v: d.grid.ok[i] ? v : null })).filter(x => x.v != null) : [];
    lane = { max: { c: 10, g: 10, p: 20, d: 1e6, n: 1e5, m: 200 }[l.res], fmt: r.fmt, a: x => x.v, v: x => r.fmt(x.v), s: () => { const t = r.of((S.last && S.last.a || []).find(a => a.k === who) || {}); return t || !d || d.ran ? app(who).name : app(who).name + ' wasn’t running'; } };
  } else pts = wholePC(p, v0, v1, fetch);
  const calm = who ? null : calmFor(v0, v1), m = markNow(p); if (calm && calm.pts) pts = calm.pts;
  const at = calm && calmAt(calm, m) || (m != null ? closest(pts, m) : who ? pts[pts.length - 1] : S.live ? S.last : pts[pts.length - 1]); p.big.textContent = at ? lane.v(at) : ''; p.warm.textContent = who ? '' : warmth(l, at); sayLane(lane, p.sub, at);
  const f = fit(p.cv); if (!f) return; const { g, w } = f, h = f.h - AX, step = pts.length > 1 ? median(pts.slice(-200).map((q, i, a) => i ? q.t - a[i - 1].t : 1000)) : 1000, x = t => (t - v0) / (v1 - v0) * w, near = pts.filter(q => q.t >= v0 - step * 2 && q.t <= v1 + step);
  lagBands(g, v0, v1, w, 0, h, i => i.causes[0] && (HOT[i.causes[0].lane] === p.set.lane || i.causes[0].lane === 'ping' && lane.over) ? (i.kind === 'net' ? .16 : .36) : i.kind === 'net' ? 0 : .13); const top = laneLines(g, lane, near, x, step, 8, h - 2, css(col), w * step / (v1 - v0), calm && calm.level, w); scaleText(g, top, w, 0); chartEnds(g, p, w, h, v0, v1);
}

// ---------- one program: everything it uses, on one clock ----------
function makeActivity(p) {
  p.name = el('span'); p.names = el('div', 'anames'); p.vals = {}; for (const k of RK) { const v = p.vals[k] = el('b'); v.style.setProperty('--c', `var(${RES[k].col})`); p.names.append(add(el('div'), swatch(k), el('span', '', RES[k].short || RES[k].name), v)); }
  p.none = el('div', 'empty'); p.body = add(el('div', 'abox'), p.names, chartBox(p)); p.el.append(heading(p, [p.name]), p.none, p.body);
}
function drawActivity(p, fetch) {
  const got = given(p), who = (got && got.app) || p.set.app; p.none.hidden = !!who; p.body.hidden = !who;
  const as = (who || '') + '|' + p.from; if (p.whoWas !== as) {
    p.whoWas = as; p.name.replaceChildren(); if (who) { const b = btn('awho', '', () => go('program', who, 'c')); add(b, icon(who), app(who).name); b.title = 'Open its history'; p.name.append(ctx(b, () => appMenu(who))); } else p.name.textContent = 'One program';
    if (!who) { const a = p.from && panels.get(p.from), b = btn('ghost', 'Choose a program', () => { const r = b.getBoundingClientRect(); chooseApp(p, r.left, r.bottom + 4); }); p.none.replaceChildren(el('p', '', a ? `Pick a program in ${panelName(a)}, and everything it uses shows up here.` : 'Shows everything one program uses, on one clock.'), b); }
  }
  if (!who) return; const [v0, v1] = p.view = viewOf(p), key = who + ',' + fixedView(p, [v0, v1]); if (fetch) pull1(p, key, `/api/program?id=${who}&from=${Math.round(v0)}&to=${Math.round(v1)}&n=300`, gapFor((v1 - v0) / 1000));
  const d = p.dkey && p.dkey.startsWith(who + ',') ? p.data : null, f = fit(p.cv); if (!f) return; const { g, w } = f, h = f.h - AX, rh = h / RK.length, gr = d && d.grid, x = t => (t - v0) / (v1 - v0) * w; p.names.style.paddingBottom = AX + 'px';
  if (!d) { g.fillStyle = css('--ink3'); g.textBaseline = 'top'; g.fillText('Reading the recording', 4, 8); return; }
  const m = markNow(p), at = m != null ? Math.floor((m - gr.from) / gr.step) : -1, live = m == null && S.live && (S.last && S.last.a || []).find(a => a.k === who); lagBands(g, v0, v1, w, 0, h, i => blamed(i, who) ? .3 : .1);
  RK.forEach((k, i) => {
    const y = i * rh, s = calmRow(d.s[k], gr.step, gr.ok), mx = niceMax(Math.max({ c: 5, g: 5, p: 10, d: 1e5, n: 1e4, m: 100 }[k], ...s)), col = css(RES[k].col), pts = s.map((v, j) => ({ t: gr.from + j * gr.step, v: gr.ok[j] ? v : null })).filter(q => q.v != null); if (i) { g.fillStyle = css('--line'); g.fillRect(0, Math.round(y), w, 1); }
    laneLines(g, { fix: mx, a: q => q.v }, pts, x, gr.step, y + 7, y + rh - 3, col); scaleText(g, RES[k].fmt(mx), w, y);
    let last = s.length - 1; while (last > 0 && !gr.ok[last]) last--; const v = m != null ? s[at] : live && !CALM.mode ? RES[k].of(live) : S.live && !CALM.mode ? 0 : s[last]; p.vals[k].textContent = v == null ? '–' : RES[k].fmt(v);
  });
  chartEnds(g, p, w, h, v0, v1);
}

// ---------- temperatures ----------
// One row each. What gives no reading says what it would take.
function drawHeat(p, fetch) {
  const [v0, v1] = p.view = viewOf(p), pts = wholePC(p, v0, v1, fetch), got = given(p), m = markNow(p), at = calmAt(calmFor(v0, v1), m) || (m != null ? closest(pts, m) : S.live && !(got && got.time) ? S.last : pts[pts.length - 1]), seen = pts.filter(q => q.t >= v0 && q.t <= v1);
  const drives = [...new Set([at, ...seen].flatMap(t => t && t.kt || []).map(d => d.n))].sort(), past = m != null || !S.live || got && got.time; p.when.textContent = at && past ? clock(at.t, false) : '';
  const row = (k, art, name, of, none) => {
    const v = at && of(at), top = Math.max(0, ...seen.map(t => of(t) || 0)), r = el('div', 'row heatrow'); r.tabIndex = 0; r.style.setProperty('--c', `var(${RES[k].col})`);
    const bar = el('i', 'hbar'), full = el('i'); full.style.width = Math.min(100, v || 0) + '%'; bar.append(full); if (top) { const pk = el('i', 'top'); pk.style.left = Math.min(100, top) + '%'; bar.append(pk); }
    add(r, thing(art), add(el('span', 't'), el('b', '', name), v ? bar : null, el('small', v ? '' : 'wrap', v ? `Highest ${temp(top || v)} since ${clock(v0, false)}` : top ? 'No reading right then' : none)), el('span', 'w', v ? temp(v) : '–'));
    return ctx(r, () => ({ title: { text: name }, items: [{ t: 'Add the temperature lane to the timeline', off: shown.includes('temp') ? 'It’s already there' : '', fn: () => { shown.push('temp'); saveLanes(); toast('Temperature is on the timeline'); } }, { t: 'Open devices', fn: () => go('devices') }] }));
  };
  const y = p.list.scrollTop; p.list.replaceChildren(
    row('c', 'cpu', S.pc.cpu || 'Processor', t => t.ct, NOCPU),
    row('g', 'gpu', S.pc.gpu || 'Graphics card', t => t.gt, 'Read from NVIDIA cards only so far.'),
    ...(drives.length ? drives.map(n => row('d', 'disk', n, t => ((t.kt || []).find(d => d.n === n) || {}).c, '')) : [row('d', 'disk', 'Drives', () => 0, 'None of them says how warm it is.')])); p.list.scrollTop = y;
}

// ---------- devices at home ----------
function drawHome(p) {
  const v = S.home; if (!v || Date.now() - (S.homeAt || 0) > 30e3) { S.homeAt = Date.now(); loadHome().then(() => { for (const q of on('home')) renew(q); }).catch(() => { }); if (!v) return fill(p.list, [], 'Asking your network.'); }
  if (!v.sum.on) { p.when.textContent = ''; return p.list.replaceChildren(el('p', 'empty', 'LookyLook hasn’t looked for devices yet.'), add(el('p', 'empty'), btn('ghost', 'See devices at home', () => go('network', 'home')))); }
  const rank = d => ({ gone: 0, look: 1 }[d.v.state] ?? (d.new ? 2 : d.up ? 3 : 4)), feeds = feeding(p); p.when.textContent = `${v.devs.filter(d => d.up).length} connected`;
  fill(p.list, v.devs.slice().sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name)).map(d => {
    const was = p.pick && p.pick.id === d.id, r = el('button', 'row homerow' + (was ? ' picked' : '')); add(r, homeIcon(d.kind), add(el('span', 't'), el('b', '', d.name), el('small', '', d.v.say)), homeState(d), el('span', 'w', d.up && d.mid ? ms(d.mid) : ''));
    r.onclick = () => { if (!feeds) { S.homeOpen.add(d.id); return go('network', 'home'); } pick(p, was ? null : { id: d.id, name: d.name, dev: [d.ip, ...(d.more || [])] }); drawHome(p); }; return ctx(r, () => homeMenu(d));
  }), 'Nothing answered yet.');
}
function homeLink(p) { const s = S.homeSum, a = p.homeA; if (!s) return; a.textContent = s.on ? `${s.count} ${s.count === 1 ? 'device' : 'devices'} at home` + (s.look ? `, ${s.look} ${s.look > 1 ? 'need' : 'needs'} a look` : s.new ? `, ${s.new} new` : '') : 'See devices at home'; a.hidden = !s.can && !s.on; }

// ---------- the comparison that's running ----------
function drawAB(p) {
  if (!S.tune || Date.now() - (S.tuneAt || 0) > 60e3) { S.tuneAt = Date.now(); api('/api/tune').then(v => { S.tune = v; for (const q of on('ab')) renew(q); }).catch(() => { }); if (!S.tune) return p.body.replaceChildren(el('p', 'empty', 'Reading the recording.')); }
  const t = (S.tune.trials || []).filter(x => !x.end && x.at).sort((a, b) => b.at - a.at)[0];
  if (!t) return p.body.replaceChildren(el('p', 'empty', 'Nothing is being measured. Change a setting from Tuning, and before and after show up here.'), add(el('p', 'empty'), btn('ghost', 'Open Tuning', () => go('tuning'))));
  const [k, word, line] = verdictOf(t), r = (t.results || [])[0], c = el('canvas', 'ab'); p.body.replaceChildren(add(el('div', 'abhead ' + k), el('small', '', t.t), el('strong', '', word), el('p', '', line))); p.body.title = line;
  if (r && (r.before || []).length) { c.setAttribute('role', 'img'); c.setAttribute('aria-label', `${r.name}, before and since the change`); p.body.append(c); abChart(c, r, t); }
}

// ---------- a panel's own settings, and where a lag moment is explained ----------
const again = (title, items) => { const m = $('#menu'); setTimeout(() => openMenu(parseFloat(m.style.left), parseFloat(m.style.top), { text: title }, items), 0); };
const setOf = (p, s) => change(layout().map(q => q.id === p.id ? { ...q, set: { ...q.set, ...s } } : q)); // the old answer goes with it
function appItems(p) {
  const seen = (S.last && S.last.a || []).filter(a => !isWin(a.k)).sort((a, b) => impact(b) - impact(a)).slice(0, 20); return [p.type === 'reading' ? { t: 'The whole PC', on: !p.set.app, fn: () => setOf(p, { app: null }) } : null, SEP, ...seen.map(a => ({ t: app(a.k).name, on: p.set.app === a.k, fn: () => setOf(p, { app: a.k }) }))].filter((x, i) => x || i);
}
function chooseApp(p, x, y) { openMenu(x, y, { text: 'Show which program?' }, appItems(p)); }
function panelMenu(p) {
  const l = layout(), src = l.find(q => q.id === p.from), out = [];
  if (p.type === 'reading') out.push({ t: 'Reading: ' + LANES[p.set.lane].name, fn: () => again('Show which reading?', Object.keys(LANES).map(k => ({ t: LANES[k].name, on: k === p.set.lane, fn: () => { let n = layout().map(q => q.id === p.id ? { ...q, set: { ...q.set, lane: k, app: LANES[k].res ? q.set.app : null } } : q); const b = n.find(q => q.id === p.id), a = n.find(q => q.id === b.from); if (a && whyNot(n, a, b)) b.from = null; change(n); } }))) });
  if (p.type === 'activity' || p.type === 'reading' && LANES[p.set.lane].res) out.push({ t: 'Program: ' + (p.set.app ? app(p.set.app).name : p.type === 'reading' ? 'the whole PC' : 'none'), fn: () => again('Show which program?', appItems(p)) });
  if (p.type === 'activity' || p.type === 'reading') out.push({ t: 'Time: ' + low((SPANS.find(s => s[0] === p.set.span) || SPANS[0])[1]), fn: () => again('Show which time?', SPANS.map(([v, t]) => ({ t, on: v === p.set.span, fn: () => setOf(p, { span: v }) }))) });
  if (takesOf(p).length && l.length > 1) out.push(SEP, { t: src ? 'Follows: ' + panelName(src) : 'Follow another panel', fn: () => again(`What should ${panelName(p)} follow?`, followItems(p)) });
  if (!stacked()) out.push(SEP, S.arranging ? null : { t: 'Arrange the Board', k: 'A', fn: () => arrange(true) }, { t: 'Remove this panel', off: l.length > 1 ? '' : 'Keep at least one panel', fn: () => dropPanel(p.id) }); return { title: { text: panelName(p) }, items: out.filter((x, i) => x || x === SEP) };
}
function followItems(p) { const l = layout(); return [{ t: 'Nothing, always show everything', on: !p.from, fn: () => tie(null, p.id) }, SEP, ...l.filter(q => q.id !== p.id).map(q => ({ t: panelName(q), on: p.from === q.id, off: whyNot(l.map(z => z.id === p.id ? { ...z, from: null } : z), q, p), fn: () => tie(q.id, p.id) }))]; }
function dropPanel(id) { const p = panels.get(id), n = panelName(p); if (layout().length < 2) return toast('Keep at least one panel'); change(without(layout(), id), n + ' is off the Board'); }

// A lag moment opens over the programs, or over what's there instead.
function caseBox() {
  const h = on('programs')[0] || on('lag')[0]; let b = $('.casebox'); const home = h ? h.el : $('#board'); if (!b) b = el('div', 'casebox'); b.classList.toggle('loose', !h); b.classList.toggle('panel', !h);
  if (b.parentNode !== home) { closeCase(); home.append(b); } if (h) { h.casing = true; h.el.classList.add('casing'); } return b;
}
function closeCase() { const b = $('.casebox'); if (b) b.remove(); for (const p of panels.values()) if (p.casing) { p.casing = false; p.el.classList.remove('casing'); if (p.type === 'lag') lagPanel(p); } }
