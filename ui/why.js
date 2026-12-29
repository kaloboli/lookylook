'use strict';
// ---------- from anything orange to why, and whether to believe it ----------
// Orange on any chart can be pointed at and clicked, and leads to one place: the
// explanation. That ends in a check, so that a wrong verdict can be caught and
// put away. A moment called a false alarm is no longer drawn or counted.
const believed = i => !(i.vote < 0), isLag = i => believed(i) && !unanswered(i), LEN = i => i.t1 - i.t0;
// What is orange at a time, the shortest first: that's the one that was aimed at.
const lagAt = (t, slack = 0) => [...S.inc.values()].filter(i => isLag(i) && t >= i.t0 - slack && t <= i.t1 + slack).sort((a, b) => LEN(a) - LEN(b));
const why = i => (i.causes[0] || {}).text || i.title;

// A click on a chart. It answers whether there was something to open; a second
// click inside the same moment rewinds as usual.
function openAt(t, slack) { const i = lagAt(t, slack)[0]; if (!i || i.id === S.open) return false; openIncident(i.id); return true; }
function lagTip(tip, t, slack) { // two lines for a chart's own tooltip
  const l = lagAt(t, slack), i = l[0]; if (!i || i.id === S.open) return false;
  add(tip, el('b', '', i.title), el('small', '', `${clock(i.t0)}, ${low(i.what)}`), el('small', 'go', 'Click to see why' + (l.length > 1 ? `. ${l.length - 1} more here` : ''))); return true;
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
const MEASURE = { cpu: ['Processor', t => t.c, pct], gpu: ['Graphics card', t => t.g, pct], disk: ['Disk, time busy', t => t.da, pct], mem: ['Memory', t => t.m, mb], intr: ['Longest driver delay', t => Math.max(t.dm, t.st || 0), ms], frames: ['Slowest frame', t => t.fp ? t.fx : null, ms] };
const answered = l => l.map(inet).filter(v => v > 0), lostOf = l => { const q = l.map(inet).filter(v => v === -1 || v > 0); return q.length ? q.filter(v => v === -1).length / q.length * 100 : null; };

// What the recording says apart from the verdict: before, during and now.
async function checkOf(i) {
  const net = i.kind === 'net', end = i.open && S.last ? S.last.t : i.t1, q = (a, b) => api(`/api/range?from=${Math.round(a)}&to=${Math.round(b)}&n=1000`);
  const [was, then, who] = await Promise.all([q(i.t0 - 3e5, i.t0 - 2e3), q(i.t0, end), net ? api(`/api/who?res=n&from=${Math.round(i.t0)}&to=${Math.round(end)}&n=120`) : null]);
  const now = S.ring.slice(-30), sets = [was, then, now], rows = [], top = i.causes[0] || {}, out = { rows, kept: [], net };
  const put = (name, fn, fmt) => rows.push([name, ...sets.map(l => { const v = l.length ? fn(l) : null; return v == null ? '–' : fmt(v); })]);
  if (net) {
    put('Test pings lost', lostOf, pct); put('Ping', l => { const a = answered(l); return a.length ? median(a) : null; }, ms); put('All downloads', l => mean(l.map(t => t.ni || 0)), rate);
    const s = Math.max(1, (end - i.t0) / 1000), g = who.grid, on = a => { let n = 0, all = 0; a.s.forEach((v, j) => { if (g.ok[j]) { all++; if (v > 20) n++; } }); return all ? n / all : 0; };
    for (const a of who.apps) { const sites = (a.sites || []).filter(x => !NOTOURS.has(x.s)), got = sites.reduce((n, x) => n + x.i, 0); if (got / s >= 50 && on(a) >= .6) out.kept.push({ k: a.k, got, site: (sites.sort((x, y) => y.i - x.i)[0] || {}).s }); }
    out.kept.sort((a, b) => b.got - a.got); out.lost = lostOf(then); out.secs = s;
    const b = top.app && top.lane === 'net' && who.apps.find(a => a.k === top.app); if (b) { const peak = Math.max(...b.s); out.busy = b.s.filter((v, j) => g.ok[j] && v > Math.max(1e5, peak * .1)).length * g.step / 1000; }
  } else {
    const worst = l => { const m = f => { const v = l.map(f).filter(x => x != null); return v.length ? v : null; }; return m; };
    for (const k of new Set([top.lane, 'cpu', 'gpu', 'disk'].filter(k => MEASURE[k]))) { const [n, f, fmt] = MEASURE[k], a = worst(was)(f), b = worst(then)(f), c = worst(now)(f); rows.push([n, a ? fmt(median(a)) : '–', b ? fmt(Math.max(...b)) : '–', c ? fmt(median(c)) : '–']); if (k === top.lane && a && b) out.jump = [n, median(a), Math.max(...b), fmt]; }
  }
  out.say = verdictOn(i, out); return out;
}
// It says so when the recording speaks against the verdict, and when it can't tell.
function verdictOn(i, c) {
  const names = c.kept.slice(0, 2).map(a => app(a.k).name).join(' and '), top = i.causes[0] || {};
  if (unanswered(i)) return ['ok', 'This wasn’t lag', (names ? names + ' kept receiving from the internet, so your connection was up.' : 'Programs kept receiving from the internet, so your connection was up.') + ' Only the test pings went unanswered. It’s kept on record but isn’t counted.'];
  if (c.net) {
    if (top.lane === 'net' && c.busy != null && c.secs > 60 && c.busy < c.secs * .2) return ['bad', 'This looks wrong', `${app(top.app).name} was downloading for ${dur(c.busy * 1000)} of the ${dur(c.secs * 1000)}, so it can’t have filled the connection all that time.` + (names && c.lost > 50 ? ` ${names} kept receiving from the internet throughout.` : '')];
    if (c.lost >= 80 && c.secs >= 20 && names) return ['bad', 'This looks like a false alarm', `${names} kept receiving from the internet all the way through. A real dropout stops everything, so it was probably only the test pings that went unanswered.`];
    if (c.lost >= 80) return ['ok', 'This holds up', 'Pings went unanswered and no program kept receiving from the internet.'];
    if (c.lost >= 5) return ['mid', 'This could be either', names ? `Some pings got lost, but ${names} kept receiving. A weak line does that, and so does something on the way that ignores pings. If nothing felt slow, call it a false alarm.` : 'Some pings got lost, and too little else was online to compare with.'];
    return ['mid', 'Compare the numbers', 'If ping during the moment is close to what it was before, nothing much happened.'];
  }
  if (c.jump) { const [n, a, b, f] = c.jump; return b > a * 1.5 && b > a + 1 ? ['ok', 'The reading fits', `${n} went from ${f(a)} to ${f(b)} at that moment.`] : ['mid', 'The reading barely moved', `${n} was ${f(a)} before and ${f(b)} at most during it, so take the cause as a guess.`]; }
  return ['mid', 'Nothing to compare with', 'No reading belongs to this cause. Go by what you noticed.'];
}
let lastChk = null;
// The answer goes on top, where it's read first, with the numbers further down. A verdict that looks wrong brings no advice.
function checkBox(i, tell, numbers) {
  const show = c => {
    const [k, head, text] = c.say, t = el('div', 'chk'); t.append(...['', '5 min before', c.net ? 'During' : 'At its worst', 'Now'].map(x => el('small', '', x)));
    for (const [n, ...v] of c.rows) t.append(el('span', '', n), ...v.map((x, j) => el('b', j === 1 ? 'then' : '', x)));
    tell.replaceChildren(add(el('div', 'say ' + k), el('b', '', head), el('p', '', text)), rateBox(i)); tell.closest('.case').classList.toggle('doubt', k === 'bad');
    numbers.replaceChildren(el('div', 'sub', 'The recording, whoever is to blame'), t);
    if (c.kept.length) { numbers.append(el('small', 'cap', 'Kept receiving from the internet during it')); for (const a of c.kept.slice(0, 4)) { const r = el('button', 'row'); add(r, icon(a.k), add(el('span', 't'), el('b', '', app(a.k).name), el('small', '', 'from ' + a.site)), el('span', 'w', bytes(a.got))); r.onclick = () => go('program', a.k, 'n'); numbers.append(r); } }
  }, had = lastChk && lastChk.id === i.id ? lastChk : null; // one that is still going on is looked at again every ten seconds, not every second
  if (had) show(had.c); else tell.replaceChildren(add(el('div', 'say'), el('b', '', 'Checking whether this holds up'), el('p', '', 'Comparing it with the rest of the recording.')), rateBox(i));
  if (!had || had.t1 !== i.t1 && Date.now() - had.at > 10e3) checkOf(i).then(c => { lastChk = { id: i.id, t1: i.t1, at: Date.now(), c }; if (tell.isConnected) show(c); }).catch(e => tell.replaceChildren(el('p', 'fine', e.message), rateBox(i)));
}
async function judgeLag(l, v) { // one or many, with a way back
  const old = l.map(i => i.vote || 0), put = f => Promise.all(l.map((i, n) => api('/api/vote', { id: i.id, vote: f(n) }).then(() => { i.vote = f(n); }))).then(() => { paint(); drawDay(); lagList(); if (S.open) casePanel(); });
  try { await put(() => v); } catch (e) { return toast(e.message); }
  if (v) toast(v > 0 ? 'Thanks. Kept as real' : (l.length > 1 ? l.length + ' marked as false alarms.' : 'Marked as a false alarm.') + ' No longer orange, and not held against any program', () => put(n => old[n]).catch(e => toast(e.message)));
}
function rateBox(i) {
  const d = el('div', 'rate'), same = [...S.inc.values()].filter(x => x.sig === i.sig && x.id !== i.id && !x.vote && !x.open);
  if (unanswered(i)) return d; // already judged, nothing left to ask
  if (i.vote) return add(d, el('span', '', i.vote > 0 ? 'You said this was real.' : 'You called this a false alarm.'), i.vote < 0 && same.length ? link(`Same for the ${same.length} like it`, () => judgeLag(same, -1)) : null, link('Change', () => judgeLag([i], 0)));
  return add(d, el('span', '', 'What do you think?'), btn('ghost', 'It was real', () => judgeLag([i], 1)), btn('ghost', 'False alarm', () => judgeLag([i], -1)));
}
