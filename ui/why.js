'use strict';
// ---------- from anything orange to why, and whether to believe it ----------
// Orange on any chart can be pointed at and clicked, and leads to one place: the
// explanation. That ends in a check, so that a wrong verdict can be caught and
// put away. A moment called a false alarm is no longer drawn or counted, and
// neither is one that nobody could feel: internal/detect/judge.go says which.
const believed = i => !(i.vote < 0), normal = i => !!i.aside && !(i.vote > 0), isLag = i => believed(i) && !unanswered(i) && !normal(i), LEN = i => i.t1 - i.t0;
// What is orange at a time, the shortest first: that's the one that was aimed at.
const lagAt = (t, slack = 0) => [...S.inc.values()].filter(i => isLag(i) && t >= i.t0 - slack && t <= i.t1 + slack).sort((a, b) => LEN(a) - LEN(b));
const said = new Map(); // what the check found instead, so that lists and the callout don't go on blaming someone it ruled out
const why = i => said.get(i.id) || (i.causes[0] || {}).text || i.title;

// A click on a chart. It answers whether there was something to open; a second
// click inside the same moment rewinds as usual.
function openAt(t, slack) { const i = lagAt(t, slack)[0]; if (!i || i.id === S.open) return false; openIncident(i.id); return true; }
function lagTip(tip, t, slack) { // for a chart's own tooltip
  const l = lagAt(t, slack), i = l[0]; if (!i || i.id === S.open) return false;
  add(tip, el('b', '', i.title), el('small', 'go', 'See why' + (l.length > 1 ? `, ${l.length - 1} more here` : ''))); return true;
}
function plotLag(x) { // the moment under the pointer on the timeline, outlined
  const tip = $('#tipbox'), box = $('#lagbox'), slack = 4 / W * (S.view[1] - S.view[0]), t = x == null || S.drag != null ? null : T(x); tip.className = 'stip'; tip.replaceChildren();
  const on = t != null && lagTip(tip, t, slack); tip.hidden = box.hidden = !on; plot.classList.toggle('onlag', !!on); if (!on) return;
  const i = lagAt(t, slack)[0], a = Math.max(0, X(i.t0)), b = Math.min(W, X(i.t1)); box.style.left = a - 1 + 'px'; box.style.width = Math.max(4, b - a + 2) + 'px';
  tip.style.top = '10px'; tip.style.left = (x + tip.offsetWidth + 24 > W ? x - tip.offsetWidth - 14 : x + 14) + 'px';
}
const lagIn = (a, b) => [...S.inc.values()].filter(i => isLag(i) && i.t1 >= a && i.t0 <= b).sort((p, q) => LEN(q) - LEN(p));
function whyMenu(l, at) { const r = at.getBoundingClientRect(); openMenu(r.left, r.bottom + 4, { text: 'What went wrong in there' }, l.slice(0, 10).map(i => ({ t: why(i), sub: `${clock(i.t0)}, ${low(i.title)}, ${low(i.what)}`, fn: () => openIncident(i.id) })), at); }

// ---------- does it hold up? ----------
const NOTOURS = new Set(['Your own network', 'This PC']), mean = l => l.length ? l.reduce((s, v) => s + v, 0) / l.length : null;
const MEASURE = { cpu: ['Processor', t => t.c, pct, '--r-c'], gpu: ['Graphics card', t => t.g, pct, '--r-g'], vram: ['Graphics memory', t => t.vt ? t.v / t.vt * 100 : null, pct, '--r-g'], disk: ['Disk', t => t.da, pct, '--r-d'], mem: ['Memory', t => t.m, mb, '--r-m'], intr: ['Driver delay', t => Math.max(t.dm, t.st || 0), ms, '--ink2'], frames: ['Slowest frame', t => t.fp ? t.fx : null, ms, '--lag'] };
const readingOf = c => MEASURE[c.kind] ? c.kind : c.lane;
const answered = l => l.map(inet).filter(v => v > 0), lostOf = l => { const q = l.map(inet).filter(v => v === -1 || v > 0); return q.length ? q.filter(v => v === -1).length / q.length * 100 : null; };

// What the recording says apart from the verdict. The numbers go under Details, the strips are drawn right away.
async function checkOf(i) {
  const net = i.kind === 'net', end = i.open && S.last ? S.last.t : i.t1, q = (a, b) => api(`/api/range?from=${Math.round(a)}&to=${Math.round(b)}&n=1000`), pad = Math.max(8e3, (end - i.t0) * .12), v0 = i.t0 - pad, v1 = Math.min(end + pad, S.last ? Math.max(end, S.last.t) : 1 / 0);
  const [was, near, who] = await Promise.all([q(i.t0 - 3e5, i.t0 - 2e3), q(v0, v1), net ? api(`/api/who?res=n&from=${Math.round(v0)}&to=${Math.round(v1)}&n=160`) : null]);
  const then = near.filter(t => t.t >= i.t0 - 999 && t.t <= end), now = S.ring.slice(-30), sets = [was, then, now], rows = [], strips = [], top = i.causes[0] || {}, out = { rows, strips, kept: [], net, v0, v1, t0: i.t0, t1: end };
  const put = (name, fn, fmt) => rows.push([name, ...sets.map(l => { const v = l.length ? fn(l) : null; return v == null ? '–' : fmt(v); })]);
  if (net) {
    put('Test pings lost', lostOf, pct); put('Ping', l => { const a = answered(l); return a.length ? median(a) : null; }, ms); put('All downloads', l => mean(l.map(t => t.ni || 0)), rate);
    const s = Math.max(1, (end - i.t0) / 1000), g = who.grid, ms1 = g.step, inside = a => a.s.map((v, j) => [v, j]).filter(([, j]) => g.ok[j] && g.from + (j + 1) * ms1 > i.t0 && g.from + j * ms1 <= end);
    const on = a => { const l = inside(a); return l.length ? l.filter(([v]) => v > 20).length / l.length : 0; };
    for (const a of who.apps) { const sites = (a.sites || []).filter(x => !NOTOURS.has(x.s)), got = sites.reduce((n, x) => n + x.i, 0); if (got / s >= 50 && on(a) >= .6) out.kept.push({ k: a.k, got, a, site: (sites.sort((x, y) => y.i - x.i)[0] || {}).s }); }
    out.kept.sort((a, b) => b.got - a.got); out.lost = lostOf(then); out.secs = s;
    const lost = near.filter(t => inet(t) === -1), slow = answered(then), peak = slow.length ? Math.max(...slow) : 0;
    if (out.lost >= 1) strips.push({ lane: 'ping', name: 'Pings lost', col: '--lag', at: lost.map(t => [t.t, t.t + 1000, 1]), say: pct(out.lost) });
    else if (peak) strips.push({ lane: 'ping', name: 'Ping', col: '--lag', at: near.filter(t => inet(t) > 0).map(t => [t.t, t.t + 1000, inet(t) / peak]), say: 'up to ' + ms(peak) });
    const blame = i.causes.find(c => c.app && c.lane === 'net'), b = blame && who.apps.find(a => a.k === blame.app);
    if (b) { const most = Math.max(...b.s), busy = v => v > Math.max(1e5, most * .1); out.app = blame.app; out.busy = inside(b).filter(([v]) => busy(v)).length * ms1 / 1000; strips.push({ app: b.k, name: app(b.k).name, col: '--r-n', at: b.s.map((v, j) => [g.from + j * ms1, g.from + (j + 1) * ms1, most ? v / most : 0]), say: out.busy >= s * .9 ? 'all along' : dur(out.busy * 1000) }); }
    for (const a of out.kept.filter(a => a.k !== out.app).slice(0, 1)) strips.push({ app: a.k, name: app(a.k).name, col: '--ok', at: a.a.s.map((v, j) => [g.from + j * ms1, g.from + (j + 1) * ms1, v > 20 ? 1 : 0]), say: on(a.a) >= .9 ? 'online all along' : 'online' });
  } else {
    const all = (l, f) => { const v = l.map(f).filter(x => x != null); return v.length ? v : null; }, lead = readingOf(top);
    for (const k of new Set([lead, 'cpu', 'gpu', 'disk'].filter(k => MEASURE[k]))) { const [n, f, fmt] = MEASURE[k], a = all(was, f), b = all(then, f), c = all(now, f); rows.push([n, a ? fmt(median(a)) : '–', b ? fmt(Math.max(...b)) : '–', c ? fmt(median(c)) : '–']); if (k === lead && a && b) out.jump = [n, median(a), Math.max(...b), fmt]; }
    for (const k of new Set(['frames', lead])) { const m = MEASURE[k]; if (!m) continue; const [n, f, fmt, col] = m, a = all(near, f), b = all(then, f); if (!a || !b || k !== 'frames' && out.jump && out.jump[2] <= out.jump[1] * 1.3) continue; const most = Math.max(...a, k === 'gpu' || k === 'cpu' || k === 'disk' || k === 'vram' ? 100 : 0) || 1; strips.push({ lane: k === 'vram' ? 'gpu' : k, name: n, col, at: near.filter(t => f(t) != null).map(t => [t.t, t.t + 1000, f(t) / most]), say: fmt(Math.max(...b)) }); }
  }
  if (normal(i)) for (const s of strips) if (s.col === '--lag') s.col = '--ink2'; // orange means lag
  out.say = verdictOn(i, out); return out;
}
// It says so when the recording speaks against the verdict, and when it can't tell: how sure, the answer, and the reason for whoever wants it.
function verdictOn(i, c) {
  const names = c.kept.slice(0, 2).map(a => app(a.k).name).join(' and '), top = i.causes[0] || {}, up = 'Your internet kept working', brief = c.busy != null && c.secs > 60 && c.busy < c.secs * .2, who = c.app ? app(c.app).name : '', gone = brief ? ` ${who} was downloading for ${dur(c.busy * 1000)} of the ${dur(c.secs * 1000)}, so it isn’t the cause either.` : '';
  if (unanswered(i)) return ['bad', up, (names || 'Programs') + ' kept receiving from the internet. Only the test pings went unanswered, so it isn’t counted as lag.'];
  if (normal(i)) return ['calm', i.aside, 'It’s kept on record under Normal use, and isn’t orange or counted as lag. If you did notice something, say it was real.'];
  if (c.net) {
    if (c.lost >= 80 && c.secs >= 20 && names) return ['bad', up, `${names} kept receiving from the internet all the way through, and a real outage stops everything. Only the test pings got lost.${gone}`];
    if (brief && top.app === c.app) { const next = i.causes[1]; return names && c.lost > 50 ? ['bad', up, `${names} kept receiving from the internet throughout.${gone}`] : next ? ['mid', next.text, `${who} was downloading for only ${dur(c.busy * 1000)} of the ${dur(c.secs * 1000)}, so the next cause is likelier.`] : ['mid', `It wasn’t ${who}`, `It was downloading for only ${dur(c.busy * 1000)} of the ${dur(c.secs * 1000)}.`]; }
    if (c.lost >= 80) return ['ok', top.text, 'Pings went unanswered and no program kept receiving from the internet.'];
    if (c.lost >= 5) return ['mid', top.text, names ? `Some pings got lost, but ${names} kept receiving. A weak line does that, and so does something on the way that ignores pings. If nothing felt slow, call it a false alarm.` : 'Some pings got lost, and too little else was online to compare with.'];
    return top.app && c.busy >= c.secs * .5 ? ['ok', top.text, 'It was busy for most of that time.'] : ['mid', top.text, 'If ping during the moment is close to what it was before, nothing much happened.'];
  }
  if (!(top.score >= .55)) return ['mid', top.text || i.title, 'Nothing in the recording explains it, so this is the best guess.'];
  if (c.jump) { const [n, a, b, f] = c.jump; return b > a * 1.5 && b > a + 1 || f === pct && b >= 95 && b > a + 10 ? ['ok', top.text, `${n} went from ${f(a)} to ${f(b)} at that moment.`] : top.score >= .9 ? ['ok', top.text, (top.ev || [])[0] || ''] : ['mid', top.text, `${n} was ${f(a)} before and ${f(b)} at most during it, so take the cause as a guess.`]; }
  return top.score >= .9 ? ['ok', top.text, (top.ev || [])[0] || ''] : ['mid', top.text || i.title, 'No reading belongs to this cause. Go by what you noticed.'];
}
const SURE = { calm: 'Normal use', bad: 'Looks like a false alarm', mid: 'Not certain', ok: 'The recording agrees' };
// How often it came back. A steady beat points at something on a schedule.
function beatOf(i) {
  const l = [...S.inc.values()].filter(x => x.sig === i.sig && x.t0 <= i.t0).map(x => x.t0).sort((a, b) => a - b).slice(-9); if (l.length < 2) return null;
  const gaps = l.slice(1).map((t, n) => t - l[n]), m = median(gaps), even = gaps.length >= 3 && gaps.every(g => Math.abs(g - m) < m * .1);
  return { at: l, v0: Math.min(l[0], i.t0 - 6e5), say: even ? 'every ' + ago(m) : l.length === 9 ? 'often' : l.length - 1 + (l.length > 2 ? ' times' : ' time') };
}
// One line of the picture: what it is, when it happened, how much.
function stripRow(s, v0, v1, a, b) {
  const r = el('div', 'strip1' + (s.col === '--lag' ? ' hot' : '')), c = el('canvas'); add(r, s.glyph ? add(el('span', 'ic plain'), svg(s.glyph)) : icon(s.app, s.lane), el('span', '', s.name), c, el('b', '', s.say));
  r.draw = () => {
    const f = fit(c); if (!f) return; const { g, w, h } = f, x = t => (t - v0) / (v1 - v0) * w;
    g.fillStyle = css('--raise'); g.beginPath(); g.roundRect(0, 0, w, h, 5); g.fill(); g.save(); g.clip();
    if (a != null) { g.fillStyle = css('--line2'); g.globalAlpha = .45; g.fillRect(x(a), 0, x(b) - x(a), h); g.globalAlpha = 1; }
    g.fillStyle = css(s.col); for (const [p, q, v] of s.at) if (v > .02) { const k = Math.max(2, Math.min(1, v) * h); g.fillRect(x(p), h - k, Math.max(s.dot || 1, x(q) - x(p) + .6), k); }
    g.restore();
  }; return r;
}
let lastChk = null, moreOpen = '';
// One answer, a picture of why, and what to do with it. The rest waits behind two buttons.
function checkBox(i, tell, numbers) {
  const show = c => {
    const [k, head, text] = c.say, t = el('div', 'chk'), pic = el('div', 'pic1'), beat = beatOf(i); t.append(...['', '5 min before', c.net ? 'During' : 'At its worst', 'Now'].map(x => el('small', '', x)));
    for (const [n, ...v] of c.rows) t.append(el('span', '', n), ...v.map((x, j) => el('b', j === 1 ? 'then' : '', x)));
    const l = c.strips.map(s => stripRow(s, c.v0, c.v1, c.t0, c.t1)); if (beat) l.push(stripRow({ glyph: 'M8 1.8a6.2 6.2 0 1 0 .01 0M8 4.500V8l2.500 1.500', name: 'Before', col: '--ink2', dot: 3, at: beat.at.map(t => [t, t, 1]), say: beat.say }, beat.v0, i.t0 + (i.t0 - beat.v0) * .02));
    pic.append(...l); tell.replaceChildren(add(el('div', 'say ' + k), el('small', '', SURE[k]), el('h3', '', head)), pic, rateBox(i, k)); for (const r of l) r.draw();
    tell.closest('.case').classList.toggle('doubt', k === 'bad');
    numbers.replaceChildren(el('p', '', text), t);
    if (c.kept.length) { numbers.append(el('small', 'cap', 'Kept receiving from the internet during it')); for (const a of c.kept.slice(0, 4)) { const r = el('button', 'row'); add(r, icon(a.k), add(el('span', 't'), el('b', '', app(a.k).name), el('small', '', 'from ' + a.site)), el('span', 'w', bytes(a.got))); r.onclick = () => go('program', a.k, 'n'); numbers.append(r); } }
  }, had = lastChk && lastChk.id === i.id ? lastChk : null; // one that is still going on is looked at again every ten seconds, not every second
  if (had) show(had.c); else tell.replaceChildren(add(el('div', 'say'), el('small', '', 'Checking'), el('h3', '', i.title)));
  if (!had || had.t1 !== i.t1 && Date.now() - had.at > 10e3) checkOf(i).then(c => { lastChk = { id: i.id, t1: i.t1, at: Date.now(), c }; if (c.say[0] === 'bad' && said.get(i.id) !== c.say[1]) { said.set(i.id, c.say[1]); lagList(); } if (tell.isConnected) show(c); }).catch(e => tell.replaceChildren(el('p', 'fine', e.message), rateBox(i)));
}
// Buttons that open what most people won't need, one at a time.
function folds(l) {
  const bar = el('div', 'folds'), all = l.filter(x => x[1]);
  const put = () => { for (const [n, box, , b] of all) { box.hidden = moreOpen !== n; b.setAttribute('aria-expanded', String(!box.hidden)); } };
  for (const x of all) { const b = x[3] = btn('ghost', x[0], () => { moreOpen = moreOpen === x[0] ? '' : x[0]; put(); if (moreOpen && x[2]) x[2](); }); b.append(chev()); if (x[4]) b.classList.add(x[4]); bar.append(b); }
  put(); return [bar, ...all.map(x => x[1])];
}
async function judgeLag(l, v) { // one or many, with a way back
  const old = l.map(i => i.vote || 0), put = f => Promise.all(l.map((i, n) => api('/api/vote', { id: i.id, vote: f(n) }).then(() => { i.vote = f(n); }))).then(() => { paint(); drawDay(); lagList(); if (S.open) casePanel(); });
  lastChk = null; // a yes can turn normal use back into lag, so it's checked again
  try { await put(() => v); } catch (e) { return toast(e.message); }
  if (v) toast(v > 0 ? 'Kept as real' : (l.length > 1 ? l.length + ' dismissed' : 'Dismissed, no longer orange'), () => { lastChk = null; put(n => old[n]).catch(e => toast(e.message)); });
}
function rateBox(i, k) {
  const d = el('div', 'rate'), same = [...S.inc.values()].filter(x => x.sig === i.sig && x.id !== i.id && !x.vote && !x.open);
  if (unanswered(i)) return d; // already judged, nothing left to ask
  if (normal(i)) return add(d, btn('ghost', 'It was real', () => judgeLag([i], 1)));
  if (i.vote) return add(d, el('span', '', i.vote > 0 ? 'You kept it as real.' : 'You dismissed it.'), i.vote < 0 && same.length ? link(`Dismiss the ${same.length} like it`, () => judgeLag(same, -1)) : null, link('Undo', () => judgeLag([i], 0)));
  return add(d, btn(k === 'bad' ? 'solid' : 'ghost', 'False alarm, dismiss it', () => judgeLag([i], -1)), btn('ghost', 'It was real', () => judgeLag([i], 1)));
}
