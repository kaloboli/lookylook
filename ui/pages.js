'use strict';
// ---------- the programs beside the timeline ----------
const impact = a => (a.c || 0) * 1.6 + (a.g || 0) * .8 + (a.e || 0) * .25 + Math.min(40, RES.d.of(a) / 5e6) + Math.min(30, RES.n.of(a) / 5e5) + (a.m || 0) / 700;
const COLS = [{ k: 'name', t: 'Program', kind: 'text', of: a => a.k === '#win' ? 'The small parts' : app(a.k).name }, ...RK.map(k => ({ k, t: RES[k].short || RES[k].name, kind: 'num', of: RES[k].of, sw: k, cls: 'r' }))];
function side() { if (S.page !== 'board') return; if (S.open) casePanel(); else closeCase(); for (const p of on('programs')) programs(p, true); }
const whenText = () => CALM.mode ? calmWhen() : S.open && S.pinTick ? 'at ' + clock(S.pinTick.t) : S.sel ? 'average, ' + clock(S.sel[0]) + ' to ' + clock(S.sel[1]) : S.pin != null ? 'at ' + clock(S.pin) : 'right now';

// Programs in the groups people think in: mine, the helpers, and Windows.
const GROUPS = ['Your programs', 'Helpers in the background', 'Windows itself'];
const groupOf = k => { if (k === '#win') return 2; const a = app(k); return a.kind !== 'app' && a.kind ? 2 : a.need === 'h' || a.need === 'k' || a.tag === 'hardware' || a.tag === 'update' ? 1 : 0; };
S.ins = []; S.flagNew = store('flagNew') || false;
async function loadInsights() { if (S.page !== 'board' && S.page !== 'programs' && S.ins.length) return; try { takeInsights(await api('/api/insights')); if (S.page === 'board') for (const p of on('programs')) { p.orderAt = Math.min(p.orderAt, Date.now() - 3900); programs(p); } } catch { } }
const insOf = k => S.ins.filter(i => i.app === k);
function insMenu(i) { const m = appMenu(i.app, i.res); return { title: { icon: icon(i.app), text: insText(i), sub: i.why }, items: [...judgeItems('finding', i), archItem('finding', i.key, i), SEP, ...m.items] }; }
function insRow(i, open, words) {
  const r = el('button', 'row insr'); add(r, icon(i.app), add(el('span', 't'), el('b', '', insText(i)), el('small', '', i.why)), i.mark ? el('span', 'mine', markText(i)) : null, i.sev > 1 && !i.arch ? sevIcon(2) : null); r.onclick = open; words ? tray(r, i) : tuck(r, 'finding', [i.key], !i.arch); return ctx(r, () => insMenu(i));
}
function insText(i) {
  const n = app(i.app).name, t = i.text; if (i.kind === 'leak') return `${n}: ${t}`; if (i.kind === 'busy') return `${n} is using ${t}`; if (['blame', 'idle', 'back'].includes(i.kind)) return `${n} is ${t}`.replace('is blamed', 'was blamed'); if (i.kind === 'unsigned') return `${n} ${/^new/.test(t) ? 'is ' : ''}${t}`; if (i.kind === 'new') return `${n} is ${t}`; return `${n} ${t}`;
}
function programs(p, fresh) {
  if (!p.seen || p.casing) return;
  let ptab = p.tab; const box = p.el;
  if (fresh || !ptab || !ptab.isConnected) {
    const h = el('header'), w = el('span', 'when'), f = el('input', 'filter');
    f.placeholder = 'Find a program'; f.type = 'search'; f.setAttribute('aria-label', 'Find a program'); f.value = p.filter; f.oninput = () => { p.filter = f.value; programs(p); };
    const t = el('h2'); const a = el('a', '', 'Programs'); a.href = '#programs'; t.append(a); add(h, t, w, f);
    const th = () => sortHead(p.sort, COLS, 'tr th', () => { p.orderAt = 0; ptab.th.replaceWith(ptab.th = th()); programs(p); }, false); ptab = p.tab = el('div', 'ptable'); ptab.th = th();
    ptab.w = w; ptab.body = el('div', 'scroll'); ptab.rows = new Map(); ptab.heads = GROUPS.map(g => el('div', 'gh', g)); ptab.know = el('div', 'know');
    ptab.body.onpointerenter = () => ptab.hold = true; ptab.body.onpointerleave = () => ptab.hold = false;
    add(ptab, ptab.know, ptab.th, ptab.body); box.replaceChildren(h, ptab); p.chip = h.insertBefore(el('span', 'from'), w); chipOf(p); p.orderAt = 0;
  }
  const t = calmMoment((S.pin != null || S.sel) ? S.pinTick : S.last), live = S.pin == null && !S.sel;
  ptab.w.textContent = whenText();
  if (!t) { ptab.body.replaceChildren(el('p', 'empty', S.pin != null ? 'Nothing was recorded at that moment.' : 'Waiting for the first readings.')); ptab.rows.clear(); ptab.know.replaceChildren(); return; }
  if (!ptab.rows.size) ptab.body.replaceChildren();
  let list = t.a || [], parts = new Set(); const got = given(p); if (got) list = list.filter(got.app ? a => a.k === got.app : a => got.talk.has(a.k));
  const q = p.filter.trim().toLowerCase();
  if (q) list = list.filter(a => { const i = app(a.k); return (i.name + ' ' + i.exe + ' ' + (i.svc || '') + ' ' + (i.what || '') + ' ' + (i.co || '')).toLowerCase().includes(q); });
  else if (!got) {
    const f = foldWindows(list, impact, .06);
    if (f.rest.length) {
      const w = { k: '#win', n: f.rest.length }; for (const a of f.rest) for (const k of ['c', 'g', 'e', 'r', 'w', 'i', 'o', 'm']) w[k] = (w[k] || 0) + (a[k] || 0);
      list = [...f.list, w]; if (p.winOpen) { f.rest.forEach(a => parts.add(a.k)); list = [...list, ...f.rest]; }
    }
  }
  // the two things most worth saying, one per program
  const seen = new Set(), top = live && !q && !got ? S.ins.filter(i => i.score >= 34 && !seen.has(i.app) && seen.add(i.app)) : [], key = top.slice(0, 2).map(i => i.app + i.text + i.why).join() + top.length;
  if (ptab.know.dataset.k !== key) { ptab.know.dataset.k = key; ptab.know.replaceChildren(...top.slice(0, 2).map(i => insRow(i, () => { p.cards.add(i.app); p.show = i.app; programs(p); }))); if (top.length > 2) ptab.know.append(link(`${top.length - 2} more worth knowing`, () => go('programs', S.res || 'c'))); }
  // rows stay put: the order changes every few seconds at most, and never under the pointer
  const now = Date.now(), by = new Map(list.map(a => [a.k, a]));
  if (!live || q || got || now - p.orderAt > (ptab.hold || p.cards.size ? 1e9 : 4000) || (p.winOpen !== ptab.wo)) {
    const flat = !!sortOf(p.sort), put = l => flat ? sorted(p.sort, COLS, l) : l.sort((a, b) => impact(b) - impact(a)), main = put(list.filter(a => !parts.has(a.k))), order = [];
    const onGrid = () => put(list.filter(a => parts.has(a.k))).map(a => a.k); // the small parts of Windows stay under their own line
    if (flat) for (const a of main) { order.push(a.k); if (a.k === '#win') order.push(...onGrid()); } // sorted means one list, top to bottom
    else     for (let g = 0; g < 3; g++) { const l = main.filter(a => q ? g === 0 : groupOf(a.k) === g).map(a => a.k); if (!l.length) continue; if (!q) order.push('#g' + g); if (g === 2 && l.includes('#win')) l.push(...l.splice(l.indexOf('#win'), 1)); order.push(...l); if (l.includes('#win')) order.push(...onGrid()); }
    p.order = order; p.orderAt = now; ptab.wo = p.winOpen;
  }
  const seq = p.order.filter(k => k.startsWith('#g') || by.has(k)).slice(0, 150);
  const cur = new Set([...S.inc.values()].filter(i => isLag(i) && i.t1 >= t.t - 5000 && i.t0 <= t.t + 5000).map(i => i.causes[0] && i.causes[0].app));
  const full = Object.fromEntries(RK.map(r => [r, Math.max(RES[r].full(t), ...list.map(RES[r].of))])); full.p = Math.max((t.cw || 0) + (t.gw || 0), full.p === 120 ? 1 : 0, ...list.map(RES.p.of)) || 1;
  const want = new Set(seq); for (const [k, r] of ptab.rows) if (!want.has(k)) { r.remove(); r.card && r.card.remove(); ptab.rows.delete(k); } ptab.heads.forEach((h, i) => { if (!want.has('#g' + i)) h.remove(); });
  if (!seq.length && got) { ptab.body.replaceChildren(el('p', 'empty', got.app ? `${app(got.app).name} isn’t running ${live ? 'right now' : 'at that moment'}.` : `No program is talking to ${got.name} ${live ? 'right now' : 'at that moment'}.`)); ptab.rows.clear(); return; }
  ptab.body.querySelectorAll('.empty').forEach(e => e.remove());
  let prev = null; const place = e => { if (prev ? prev.nextSibling !== e : ptab.body.firstChild !== e) prev ? prev.after(e) : ptab.body.prepend(e); prev = e; };
  for (const k of seq) {
    if (k.startsWith('#g')) { place(ptab.heads[+k[2]]); continue; }
    const a = by.get(k); let r = ptab.rows.get(k);
    if (!r) {
      r = el('div', 'tr'); r.tabIndex = 0; r.setAttribute('role', 'button'); const n = el('span', 'nm'), tx = el('span', 'two'); r.nm = el('b', '', k === '#win' ? 'The small parts' : app(k).name); r.ct = el('small', 'ct'); r.sub = el('small', 'sub2'); add(tx, add(el('span', 'one'), r.nm, r.ct), r.sub); add(n, icon(k), tx); r.append(n); r.cells = {};
      for (const c of RK) { const d = amount('', 0, c); d.classList.add('cell'); r.cells[c] = [d, d.firstChild]; r.append(d); }
      const open = k === '#win' ? () => { p.winOpen = !p.winOpen; programs(p); } : () => { const was = p.cards.has(k); p.cards.clear(); if (!was) p.cards.add(k); pick(p, was ? null : { app: k }); programs(p); };
      r.onclick = open; r.onkeydown = e => { if (e.target === r && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); e.stopPropagation(); open(); } };
      if (k !== '#win') { const by1 = () => { const s = sortOf(p.sort); return appMenu(k, s && RES[s[0]] ? s[0] : 'c'); }; ctx(r, by1); more(n, by1); }
      ptab.rows.set(k, r);
    }
    const open = k === '#win' ? p.winOpen : p.cards.has(k), ins = live && k !== '#win' ? insOf(k)[0] : null; r.setAttribute('aria-expanded', String(open)); r.classList.toggle('openrow', open);
    r.ct.textContent = k !== '#win' && a.n > 1 ? '×' + a.n : ''; r.ct.title = a.n > 1 ? a.n + ' processes' : ''; r.classList.toggle('culprit', cur.has(k)); r.classList.toggle('part', parts.has(k));
    const sub = k === '#win' ? `${a.n} quiet pieces of Windows, added together` : ins ? cap(ins.text) : whatShort(app(k), t); if (r.sub.textContent !== sub) { r.sub.textContent = sub; r.sub.title = k === '#win' ? '' : app(k).what || ''; } r.sub.classList.toggle('hot2', !!ins && ins.sev > 1);
    for (const c of RK) {
      const v = RES[c].of(a), [d, n] = r.cells[c], f = v / full[c], zero = c === 'd' ? v < 1000 : c === 'n' ? v < 1 : v < .05, s = zero ? '–' : c === 'n' ? ((a.o || 0) > (a.i || 0) ? '↑' : '↓') + rate(Math.max(a.i || 0, a.o || 0)) : RES[c].fmt(v);
      if (n.data !== s) n.data = s; d.classList.toggle('z', zero); level(d, zero ? 0 : f);
    }
    r.classList.toggle('picked', picked(p, 'app', k)); place(r);
    if (k !== '#win' && open) { if (!r.card) { r.card = el('div', 'acard'); aboutCard(r.card, k); } place(r.card); } else if (r.card) { r.card.remove(); r.card = null; }
    if (p.show === k) { p.show = null; requestAnimationFrame(() => r.scrollIntoView({ block: 'nearest' })); }
  }
}

const KIND = { game: 'Game', browser: 'Web browser', chat: 'Chat', media: 'Music and video', work: 'Work', cloud: 'Cloud files', launcher: 'Game launcher', hardware: 'Hardware helper', security: 'Protection', dev: 'For developers', tool: 'Tool', remote: 'Remote access', vpn: 'VPN', ai: 'AI', update: 'Updater' };
// one line under the name; when the name already says it, say how it's being used instead
function whatShort(a, t) {
  if (a.what && a.what !== a.name) { const m = /^([^.,]+)[.,] (.+)$/.exec(a.what); return m && a.name.toLowerCase().includes(m[1].toLowerCase()) ? cap(m[2]) : a.what; } const k = KIND[a.tag] || a.exe || ''; if (!a.front || !t) return k; const d = t.t - a.front;
  return k + (d < 5000 ? ', in front now' : d > 0 ? ', last in front ' + ago(d) + ' ago' : '');
}

// ---------- one program, introduced ----------
const NEED = { k: ['Windows needs it', 'leave it running'], h: ['Belongs to another program', 'closing it can switch off something you use'], s: ['Safe to close', 'you only lose what it does until you open it again'], y: ['Yours to decide', 'close it when you’re done with it'] };
function whyRuns(a) {
  if (a.kind === 'service') return 'Windows runs it in the background'; const p = a.by && S.apps[a.by], since = a.began ? ', running for ' + ago(Date.now() - a.began) : '';
  if (a.auto) return 'Starts with Windows, from ' + a.auto + since; if (a.kind === 'windows') return 'Part of Windows' + since;
  if (p && /^explorer\.exe$/i.test(p.exe)) return 'You opened it' + since; if (p) return 'Started by ' + p.name + since; return since ? cap(since.slice(2)) : '';
}
const rangeText = (u, r) => u[2] < r.min ? '' : (u[0] < r.min ? 'up to ' + r.fmt(u[2]) : Math.abs(u[2] - u[0]) < u[2] * .12 ? 'about ' + r.fmt(u[1]) : r.fmt(u[0]) + ' to ' + r.fmt(u[2]));
function insActs(i, again) { // the same three choices as on the Programs page
  const s = el('span', 'insacts'), b = (t, on, fn) => { const k = link(t, () => fn().then(again)); if (on) k.setAttribute('aria-pressed', 'true'); s.append(k); };
  b('Real problem', i.mark > 0, () => judge('finding', i, 1)); b('False alarm', i.mark < 0, () => judge('finding', i, -1)); b(i.arch ? 'Archived. Put back' : 'Archive', false, () => archive('finding', [i.key], !i.arch)); return s;
}
async function aboutCard(box, id, full) {
  let v; try { v = await api('/api/about?id=' + id); } catch (e) { box.replaceChildren(el('p', 'empty', e.message)); return; } if (!v) return;
  const a = Object.assign(S.apps[id] || {}, v.app), w = v.week, need = NEED[a.need], f = el('dl', 'facts'), fact = (k, x) => { if (x) add(f, el('dt', '', k), typeof x === 'string' ? el('dd', '', x) : add(el('dd'), x)); }, out = [];
  out.push(el('p', 'says', a.what && a.what !== a.name ? a.what.replace(/\.?$/, '.') : whatShort(a, S.last) + '.'));
  for (const i of v.insights) out.push(add(el('div', 'insight' + (i.sev > 1 ? ' hot2' : '')), sevIcon(i.sev > 1 ? 2 : 1), add(el('span'), el('b', '', cap(i.text)), el('small', '', i.why), insActs(i, () => aboutCard(box, id, full)))));
  fact('Why it runs', whyRuns(a)); fact('Need it?', need && need[0] + ', ' + need[1]); fact('Made by', signText(a) + (a.co && a.signer && !a.signer.includes(a.co.split(' ')[0]) ? ', file says ' + a.co : ''));
  if (v.mins >= 60) { const s = ['c', 'g', 'm', 'd', 'n'].map(k => [k, rangeText(v.usual[k], RES[k])]).filter(x => x[1]).map(([k, s]) => low(RES[k].name) + ' ' + s); fact('Usually', s.length ? cap(s.join(', ')) : 'Next to nothing'); } else fact('Usually', 'Known after an hour of running');
  if (w.secs > 60) { const s = ['ran ' + ago(w.secs * 1000)]; if (w.in + w.out > 5e7) s.push(`received ${bytes(w.in)}, sent ${bytes(w.out)}`); if (w.wrote > 1e9) s.push('wrote ' + bytes(w.wrote)); if (w.j > 3.6e5) s.push('used ' + kwh(w.j) + (money(w.j) ? ' (' + money(w.j) + ')' : '')); fact('This week', cap(s.join(', '))); }
  if (v.lag && v.fix) fact('To stop that', v.fix);
  if (v.kids.length) fact('Started', v.kids.slice(0, 5).map(k => app(k).name).join(', ') + (v.kids.length > 5 ? ` and ${v.kids.length - 5} more` : ''));
  if (full) { fact('File', a.path || a.exe); fact('Version', a.ver); fact('Services', a.svc); fact('First seen', a.first ? when(a.first) : ''); fact('First online', a.net ? when(a.net) : ''); }
  out.push(f);
  const acts = el('div', 'acts'); if (!full) acts.append(btn('ghost', 'Open its history', () => go('program', id, RES[S.sort] ? S.sort : 'c'))); add(acts, v.lag ? btn('ghost', 'Its lag moments', () => { S.lagOf = id; go('lag'); }) : null, a.path ? btn('ghost', 'Open file location', () => show('folder', id)) : null); out.push(acts);
  box.replaceChildren(...out);
}

// ---------- one lag moment, explained ----------
async function openIncident(id) {
  const far = S.oldLag && S.oldLag.get(id); if (far) { S.inc.set(id, far); S.oldLag.delete(id); } const i = S.inc.get(id); if (!i) return;
  if (S.page !== 'board') { const on = $('#nav a[aria-current]'); S.from = [location.hash, on ? on.firstChild.data.trim() : 'the page']; S.openNext = id; return go('board'); }
  if (S.look === 'flow' || S.look === 'dial') setLook('lanes');
  S.open = id; S.pin = null; S.sel = null; S.pinTick = null;
  const mid = (i.t0 + i.t1) / 2, half = Math.max(45e3, (i.t1 - i.t0) * 1.6);
  goTo(mid - half, mid + half); side(); lagList(); if (stacked()) $('.casebox').scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  try { const k = await api('/api/at?t=' + Math.round(mid)); if (S.open === id) S.pinTick = k; } catch { } netList();
}
async function casePanel() {
  const i = S.inc.get(S.open); if (!i) { S.open = null; return side(); }
  const h = el('header'), c = el('div', 'case'), top = i.causes[0] || {}, more = btn('ghost', 'More', e => { const r = more.getBoundingClientRect(), m = lagMenu(i); openMenu(r.left, r.bottom + 4, null, [{ t: 'Programs at that second', fn: () => pin((i.t0 + i.t1) / 2) }, ...m.items.slice(1)], more); });
  more.setAttribute('aria-haspopup', 'menu'); add(h, add(el('div', 'when1'), el('b', '', when(i.t0).replace(/\d\d:\d\d$/, '') + clock(i.t0)), el('span', '', i.t1 - i.t0 < 1000 ? '' : dur(i.t1 - i.t0 + 1))), more, S.from ? btn('ghost', 'Back to ' + S.from[1], () => { const [to] = S.from; goLive(); location.hash = to; }) : btn('ghost', 'Close', () => goLive())); ctx(h, () => lagMenu(i));
  const tell = el('div', 'check'), numbers = el('div', 'check'), fc = el('div'), det = el('div', 'det'), todo = top.fix && !normal(i) ? el('p', 'det', top.fix) : null;
  det.append(numbers, fc, el('div', 'sub', 'What LookyLook went by'));
  for (const x of i.causes) {
    const d = el('div', 'cause'), ul = el('ul'); for (const e of x.ev || []) ul.append(el('li', '', e));
    if (x.app) ul.append(add(el('li'), link('Open ' + app(x.app).name, () => go('program', x.app, { cpu: 'c', gpu: 'g', disk: 'd', net: 'n', mem: 'm' }[x.lane] || 'c'))));
    add(d, icon(x.app, x.lane), el('b', '', x.text), conf(x.score >= .78 ? 'strong' : x.score >= .55 ? 'likely' : 'guess'), ul); det.append(d);
  }
  const like = [...S.inc.values()].filter(x => x.sig === i.sig && x.id !== i.id).sort((a, b) => b.t0 - a.t0);
  if (like.length) { det.append(el('div', 'sub', `Same cause ${like.length} other ${like.length > 1 ? 'times' : 'time'}`)); for (const x of like.slice(0, 8)) det.append(lagRow(x)); }
  let ft = null; const chart = () => { if (ft && !fc.firstChild) frameChart(fc, ft); };
  c.append(tell, ...folds([['What to do', todo, null, null, 'todo'], ['Details', det, chart]])); caseBox().replaceChildren(h, c); checkBox(i, tell, numbers);
  if (i.kind === 'stutter' || i.kind === 'freeze') { try { const r = await api('/api/incident?id=' + i.id); if (S.open === i.id && r.ft && r.ft.length > 5) { ft = r.ft; if (!det.hidden) chart(); } } catch { } }
}
function link(t, fn) { const b = btn('lnk', t, e => { e.stopPropagation(); fn(); }); return b; }
function frameChart(box, ft) {
  const w = el('div', 'fchart'), c = el('canvas'), tip = el('i', 'tip'); tip.hidden = true; add(w, c, tip); add(box, el('div', 'sub', 'How long each frame took'), w);
  const f = fit(c); if (!f) return; const g = f.g, r = { width: f.w, height: f.h, left: f.left };
  const t0 = ft[0].t, t1 = ft[ft.length - 1].t + ft[ft.length - 1].m, mx = niceMax(Math.max(...ft.map(f => f.m))), med = median(ft.map(f => f.m)), lim = Math.max(40, med * 4);
  const x = t => (t - t0) / (t1 - t0) * r.width, y = v => (r.height - 18) * (1 - Math.min(1, v / mx)) + 2;
  g.fillStyle = css('--line'); g.fillRect(0, y(0), r.width, 1);
  for (const f of ft) { const bad = f.m >= lim; g.fillStyle = bad ? css('--lag') : css('--ink3'); g.fillRect(x(f.t), y(f.m), Math.max(bad ? 2.5 : 1, x(f.t + f.m) - x(f.t) - .3), y(0) - y(f.m)); }
  g.fillStyle = css('--ink3'); g.textBaseline = 'top'; g.fillText(ms(mx), 2, 2); g.textBaseline = 'bottom'; g.fillText(clock(t0), 0, r.height); g.textAlign = 'right'; g.fillText(clock(t1), r.width, r.height);
  w.onpointermove = e => { const l = w.getBoundingClientRect().left, t = t0 + (e.clientX - l) / r.width * (t1 - t0), near = ft.filter(f => Math.abs(x(f.t) - x(t)) < 5), b = near.length ? near.reduce((a, f) => f.m > a.m ? f : a) : ft.reduce((a, f) => Math.abs(f.t - t) < Math.abs(a.t - t) ? f : a); tip.hidden = false; tip.textContent = ms(b.m) + ' at ' + clock(b.t); tip.style.top = Math.max(0, y(b.m) - 24) + 'px'; tip.style.left = Math.max(0, Math.min(r.width - tip.offsetWidth, x(b.t) - tip.offsetWidth / 2)) + 'px'; };
  w.onpointerleave = () => tip.hidden = true;
}

// ---------- pages ----------
function frame(title, lead, wide) { const w = el('div', 'wrap' + (wide ? ' wide' : '')); if (title) add(w, el('h1', '', title)); if (lead) w.append(el('p', 'lead', lead)); $('#page').replaceChildren(w); return w; }
function cells(r, ...c) { for (const x of c) r.append(typeof x === 'string' ? el('span', 'w', x) : x); return r; }
function seg(items, on, fn, name) { const s = el('div', 'seg'); s.setAttribute('role', 'group'); if (name) s.setAttribute('aria-label', name); for (const [v, n, k] of items) { const b = btn('', '', () => fn(v)); if (k) b.append(swatch(k)); b.append(document.createTextNode(n)); b.setAttribute('aria-pressed', String(v === on)); s.append(b); } return s; }
// The time shown is shared by Programs, Network and each program's page. A length is kept, a stretch in the past only until the window closes.
function pageRange(fn) { const open = popBy && popBy.classList.contains('when') && !$('#pop').hidden, w = rangeButton({ get: () => S.prange, set(r) { S.prange = r; if (r.span) store('pspan', r.span); fn(); } }); if (open) { popBy = w.b; w.b.setAttribute('aria-expanded', 'true'); } return w; }
S.prange = store('pspan') ? { span: store('pspan') } : null; // chosen on first use, to suit how much is recorded
function spanFor() { if (!S.prange) S.prange = { span: Date.now() - (S.since || Date.now()) < 6 * 3600e3 ? 3600 : 86400 }; return rangeEnds(S.prange).map(Math.round); }

// how a number compares with the program's own normal
function versus(v, usual, r) {
  if (!usual || usual < RES[r].min) return null; const q = v / usual;
  if (q >= 2) return ['up', (q >= 10 ? Math.round(q) : q.toFixed(1).replace('.0', '')) + '× its usual']; if (q <= .5) return ['down', 'less than usual']; return ['', 'as usual'];
}
Object.assign(RES.c, { min: .3 }); Object.assign(RES.g, { min: 1 }); Object.assign(RES.p, { min: 1 }); Object.assign(RES.d, { min: 5e4 }); Object.assign(RES.n, { min: 2e3 }); Object.assign(RES.m, { min: 30 });

function spark(vals, ok, col, w = 220, h = 26) {
  const c = el('canvas', 'spark'); requestAnimationFrame(() => {
    const f = fit(c); if (!f) return; const g = f.g, mx = Math.max(...vals) || 1, bw = f.w / vals.length; g.fillStyle = css(col);
    vals.forEach((v, i) => { if (!ok[i]) return; const y = Math.max(v > 0 ? 1 : 0, v / mx * (f.h - 2)); g.globalAlpha = .5 + .5 * v / mx; bar(g, i * bw, f.h - y, Math.max(1, bw - (bw > 4 ? 1 : 0)), y); }); g.globalAlpha = .35; g.fillStyle = css('--line2'); g.fillRect(0, f.h - 1, f.w, 1);
  }); return c;
}

// Who used a resource, over any span. The Network page is this with services inside.
async function usagePage(res, net) {
  const [from, to] = spanFor(); S.res = res; const r = RES[res], w = frame(net ? 'Network' : 'Programs', net ? 'Who used the connection, and which services they were talking to.' : 'What stands out right now, then who used what, and when.', true);
  const bar = el('div', 'bar'); if (net) bar.append(netSeg('programs')); else bar.append(seg(RK.map(k => [k, RES[k].name, k]), res, k => go('programs', k), 'Resource')); bar.append(pageRange(() => usagePage(res, net)));
  const f = el('input', 'filter'); f.type = 'search'; f.placeholder = net ? 'Find a program or service' : 'Find a program'; f.setAttribute('aria-label', f.placeholder); bar.append(f);
  const sum = el('div', 'sums'), chart = el('div', 'box big'), list = el('div', 'box'), know = el('div', 'knowing'); add(w, know, bar, sum, chart, list);
  if (!net) { const put = () => { if (!know.isConnected) return; const nA = S.insAway.length; if (!nA) S.insShelf = false; const shelf = S.insShelf, of = shelf ? S.insAway : S.ins, n = of.length, l = of.slice(0, S.allIns || n === 7 ? 60 : 6);
    if (!n && !nA) return know.replaceChildren(); const foot = el('div', 'insfoot'), k = of.map(i => i.key); know.replaceChildren(...l.map(i => insRow(i, () => go('program', i.app, i.res || 'c'), true)), foot);
    if (!n) foot.append(el('span', '', 'Nothing stands out.')); if (n > 7) foot.append(link(S.allIns ? 'Show fewer' : `${n - 6} more ${shelf ? 'archived' : 'worth knowing'}`, () => { S.allIns = !S.allIns; put(); }));
    if (nA) add(foot, el('i'), link(shelf ? 'Back to current' : `Archived, ${nA}`, () => { S.insShelf = !shelf; put(); })); else foot.append(el('i')); if (n > 1) foot.append(link(shelf ? 'Put all back' : 'Archive all', () => archive('finding', k, !shelf))); }; S.insDraw = put; put(); api('/api/insights').then(v => { takeInsights(v); put(); }).catch(() => { }); } list.append(el('p', 'empty', 'Reading the recording.'));
  const me = S.token = {}; let v;
  try { v = await api(`/api/who?res=${res}&from=${from}&to=${to}&n=240`); } catch (e) { list.replaceChildren(el('p', 'empty', e.message)); return; }
  if (S.token !== me) return;
  const g = v.grid, total = v.apps.reduce((s, a) => s + a.tot, 0) || 1;
  sums(sum, res, v, total); bigStack(chart, v, res);
  const body = () => {
    const q = f.value.trim().toLowerCase(); let apps = v.apps, folded = null;
    if (q) apps = apps.filter(a => { const i = app(a.k); return (i.name + ' ' + i.exe + ' ' + (i.svc || '') + ' ' + (a.sites || []).map(s => [s.s, ...(s.a || []).map(x => x.s)].join(' ')).join(' ')).toLowerCase().includes(q); });
    else { const x = foldWindows(apps, a => a.tot, .05); if (x.rest.length) { apps = x.list; folded = x.rest; } }
    const sum1 = res === 'p' || res === 'd' || res === 'n', cols = [{ k: 'name', t: 'Program', kind: 'text', of: a => a.name || app(a.k).name },
      net ? { k: 'to', t: 'Talking to', kind: 'text', of: a => siteText((a.sites || []).filter(s => s.i + s.o > 0)) } : { k: 'usual', t: 'Against its own usual', kind: 'num', of: a => a.usual >= r.min ? a.avg / a.usual : null }, { t: timeText(S.prange) },
      ...(net ? [{ k: 'in', t: 'Received', kind: 'num', cls: 'r', of: a => a.i || 0 }, { k: 'out', t: 'Sent', kind: 'num', cls: 'r', of: a => a.o || 0 }] : [{ k: 'avg', t: res === 'p' ? 'Energy' : res === 'd' ? 'Moved' : res === 'n' ? 'Transferred' : 'Average', kind: 'num', cls: 'r', of: a => sum1 ? a.tot : a.avg }, { k: 'peak', t: 'Peak', kind: 'num', cls: 'r', of: a => a.peak }]), { k: 'share', t: 'Share', kind: 'num', cls: 'r', of: a => a.tot }];
    const most = f => Math.max(1e-9, ...apps.map(f)), top = net ? [most(a => a.i || 0), most(a => a.o || 0)] : [sum1 ? most(a => a.tot) : most(a => a.peak), most(a => a.peak)];
    const head = sortHead(net ? 'network' : 'usage', cols, 'row us hd', body);
    const out = [head]; const biggest = apps[0] ? apps[0].tot : 1;
    const row = (a, part) => {
      const x = el('button', 'row us' + (part ? ' part' : '')), sites = (a.sites || []).filter(s => s.i + s.o > 0), vs = versus(a.avg, a.usual, res), open = S.netOpen.has(a.k);
      const mid = net ? add(el('span', 't'), el('b', '', siteText(sites))) : el('span', 'vs ' + (vs ? vs[0] : ''), vs ? vs[1] : '');
      ctx(x, () => appMenu(a.k, res)); add(x, icon(a.k), add(el('span', 't'), el('b', '', a.name || app(a.k).name), a.k === '#win' || net ? null : el('small', '', whatShort(app(a.k), S.last))), mid, spark(a.s, g.ok, r.col));
      add(x, ...(net ? [amount(bytes(a.i), (a.i || 0) / top[0], 'n', 'w'), amount(bytes(a.o), (a.o || 0) / top[1], 'n', 'w')] : [amount(res === 'p' ? kwh(a.tot) : sum1 ? bytes(a.tot) : r.fmt(a.avg), (sum1 ? a.tot : a.avg) / top[0], res, 'w'), amount(r.fmt(a.peak), a.peak / top[1], res, 'w')]), amount(pct(a.tot / total * 100), a.tot / total, net ? 'n' : res, 'w')); out.push(x);
      if (net || a.k === '#win') {
        x.setAttribute('aria-expanded', String(open)); x.append(chev(open)); x.onclick = () => { open ? S.netOpen.delete(a.k) : S.netOpen.add(a.k); body(); };
        if (open) {
          if (a.k === '#win') for (const z of sorted(net ? 'network' : 'usage', cols, folded)) row(z, true);
          else { const d = el('div', 'svcs'), mx = sites[0] ? sites[0].i + sites[0].o : 1; for (const s of sites.slice(0, 30)) d.append(...siteRow(s, a.k, mx)); add(d, link('Open ' + app(a.k).name + "'s history", () => go('program', a.k, 'n'))); out.push(d); }
        }
      } else { x.title = 'Open its history'; x.append(chev(false)); x.onclick = () => go('program', a.k, res); }
    };
    if (folded) { const s = folded.reduce((s, a) => { s.tot += a.tot; s.avg += a.avg; s.peak = Math.max(s.peak, a.peak); s.i += a.i || 0; s.o += a.o || 0; a.s.forEach((v, i) => s.s[i] += v); return s; }, { k: '#win', name: `Windows itself, ${folded.length} parts`, tot: 0, avg: 0, peak: 0, i: 0, o: 0, s: new Array(g.n).fill(0) }); const m = new Map(); for (const a of folded) for (const z of a.sites || []) { const o = m.get(z.s) || { s: z.s, i: 0, o: 0 }; o.i += z.i; o.o += z.o; m.set(z.s, o); } s.sites = [...m.values()].sort((a, b) => b.i + b.o - a.i - a.o); apps = [...apps, s].sort((a, b) => b.tot - a.tot); }
    for (const a of sorted(net ? 'network' : 'usage', cols, apps).slice(0, 80)) row(a);
    if (!apps.length) out.push(el('p', 'empty', q ? 'Nothing matches.' : srcBad('kernel') || 'Nothing recorded for this span yet.')); list.replaceChildren(...out);
  };
  f.oninput = body; body();
  if (net) {
    const fresh = Object.values(S.apps).filter(a => a.net && Date.now() - a.net < 7 * 864e5).sort((a, c) => c.net - a.net);
    if (fresh.length) { const n = el('div', 'box'); n.append(el('h2', '', 'First time online this week')); for (const a of fresh.slice(0, 20)) { const x = el('button', 'row netrow'); add(x, icon(a.id), add(el('span', 't'), el('b', '', a.name), el('small', '', signText(a) + (a.path ? ', ' + a.path : ''))), el('span', 'w', when(a.net))); x.onclick = () => go('program', a.id, 'n'); n.append(x); } w.append(n); }
  }
}
// One service, or everything that has no name. That one unfolds into its addresses.
function siteRow(s, k, mx) {
  const line = (tag, cls, name, x, menu) => { const l = ctx(el(tag, cls), menu), b = el('i'); b.style.width = Math.max(1, (x.i + x.o) / mx * 100) + '%'; return add(l, name, add(el('span', 'bar'), b), el('span', 'w', '↓ ' + bytes(x.i)), el('span', 'w', '↑ ' + bytes(x.o))); };
  const at = s.a || [], ips = at.map(x => x.s), menu = () => siteMenu(s.s, k, ips); if (s.s !== NONAME) return [line('div', 'svc', siteName(s.s, k), s, menu)];
  if (!at.length) { const n = siteName(s.s, k); n.lastChild.textContent = 'LookyLook didn’t keep these addresses yet'; return [line('div', 'svc', n, s, menu)]; }
  const l = line('button', 'svc', siteName(s.s, k, ips), s, menu), box = el('div', 'svcat'), left = { i: Math.max(0, s.i - at.reduce((n, x) => n + x.i, 0)), o: Math.max(0, s.o - at.reduce((n, x) => n + x.o, 0)) };
  for (const x of at) box.append(line('div', 'svc', el('span', 'sn', x.s), x, () => siteMenu(x.s, k, [x.s])));
  if (left.i + left.o >= 1e3) { const n = add(el('span', 'sn'), el('span', '', 'Others')); n.title = 'Less busy addresses, and any from before LookyLook kept them'; box.append(line('div', 'svc', n, left, menu)); }
  const show = open => { box.hidden = !open; l.setAttribute('aria-expanded', String(open)); l.title = open ? 'Fold away' : 'Show each address'; }; show(S.addrOpen.has(k));
  l.onclick = () => { const open = box.hidden; open ? S.addrOpen.add(k) : S.addrOpen.delete(k); show(open); }; return [l, box];
}
S.addrOpen = new Set();
function siteText(s) { if (!s.length) return ''; const n = s.slice(0, 2).map(x => x.s); return s.length <= 2 ? n.join(' and ') : n.join(', ') + ' and ' + (s.length - 2) + ' more'; }
function sums(box, res, v, total) {
  const it = (n, big, small) => box.append(add(el('div'), el('span', '', n), el('b', '', big), el('small', '', small || '')));
  const hours = v.secs / 3600;
  if (res === 'p') {
    const [c, g] = v.joules, j = c + g; if (!j) return it('Power', 'No reading', srcNote('sys') || 'Neither Windows nor NVIDIA reported watts in this span.');
    it('Energy used', kwh(j), money(j) || 'Set a price in Settings to see the cost'); it('Average draw', watt(j / Math.max(1, v.secs)), 'while the PC was on, ' + ago(v.secs * 1000));
    it('Graphics card', kwh(g), pct(g / j * 100)); it('Processor', c ? kwh(c) : 'No reading', c ? pct(c / j * 100) : 'see Settings'); it('Just being on', kwh(Math.max(0, j - total)), 'not caused by any program');
  } else {
    const a = v.apps[0]; if (!a) return; it('Used most by', app(a.k).name, pct(a.tot / total * 100) + ' of the total');
    if (res === 'n') { it('Received', bytes(v.apps.reduce((s, a) => s + (a.i || 0), 0))); it('Sent', bytes(v.apps.reduce((s, a) => s + (a.o || 0), 0))); } else if (res === 'd') it('Moved in total', bytes(total));
    const odd = v.apps.filter(a => a.usual && a.usual >= RES[res].min && a.avg / a.usual >= 2).sort((a, b) => b.avg / b.usual - a.avg / a.usual)[0]; it('Furthest from normal', odd ? app(odd.k).name : 'Nobody', odd ? versus(odd.avg, odd.usual, res)[1] : 'everything is as usual'); it('PC was on', ago(v.secs * 1000), 'in this span');
  }
}
function bigStack(box, v, res) {
  const c = el('canvas'), tip = el('div', 'stip'); tip.hidden = true; add(box, c, tip); const r = RES[res], gr = v.grid, to = gr.from + gr.n * gr.step;
  const parts = v.apps.slice(0, 5).map(a => ({ n: app(a.k).name, k: a.k, s: a.s })), rest = new Array(gr.n).fill(0); for (const a of v.apps.slice(5)) a.s.forEach((x, i) => rest[i] += x); parts.push({ n: 'Everything else', s: rest });
  if (res === 'p') { const idle = v.watts.map((w, i) => Math.max(0, w - parts.reduce((s, p) => s + p.s[i], 0))); parts.push({ n: 'Just being on', s: idle, idle: true }); }
  const paint = at => {
    const f = fit(c); if (!f) return; const { g, w, h } = f, top = new Array(gr.n).fill(0); parts.forEach(p => p.s.forEach((x, i) => top[i] += x)); const mx = niceMax(Math.max(...top)), bot = h - 24, hh = bot - 16, bw = w / gr.n, base = new Array(gr.n).fill(0);
    lagBands(g, gr.from, to, w, 0, bot, () => .16);
    parts.forEach((p, n) => { g.fillStyle = p.k ? css(r.col) : css(p.idle ? '--line2' : '--ink3'); g.globalAlpha = p.k ? TINT[n] : p.idle ? .55 : .45; p.s.forEach((x, i) => { if (!gr.ok[i] || !x) return; const a = x / mx * hh; g.fillRect(i * bw, bot - base[i] / mx * hh - a, Math.max(1, bw - (bw > 5 ? 1 : 0) + .3), Math.max(.4, a - (a > 4 ? 1 : 0))); base[i] += x; }); });
    g.globalAlpha = 1; g.fillStyle = css('--line'); g.fillRect(0, bot, w, 1); g.fillStyle = css('--ink3'); g.textAlign = 'right'; g.textBaseline = 'top'; g.fillText(r.fmt(mx), w - 4, 3); timeAxis(g, gr.from, to, w, h - 10); if (at != null) { g.fillStyle = css('--ink2'); g.fillRect((at + .5) * bw, 0, 1, bot); }
  };
  requestAnimationFrame(() => paint()); new ResizeObserver(() => paint()).observe(box);
  const tAt = e => { const b = c.getBoundingClientRect(); return gr.from + (e.clientX - b.left) / b.width * (to - gr.from); }, slack = () => 4 / c.clientWidth * (to - gr.from); c.onclick = e => openAt(tAt(e), slack());
  c.onpointermove = e => { c.style.cursor = lagAt(tAt(e), slack()).length ? 'pointer' : ''; const b = c.getBoundingClientRect(), i = Math.max(0, Math.min(gr.n - 1, Math.floor((e.clientX - b.left) / b.width * gr.n))); paint(i); tip.replaceChildren(el('b', '', when(gr.from + i * gr.step))); if (!gr.ok[i]) tip.append(el('small', '', 'The PC was off')); else parts.forEach((p, n) => { if (!p.s[i]) return; const s = el('i', 'swatch'); s.style.background = p.k ? `var(${r.col})` : 'var(--ink3)'; s.style.opacity = p.k ? TINT[n] : .5; add(tip, add(el('span'), s, el('em', '', p.n), el('b', '', r.fmt(p.s[i])))); }); lagTip(tip, tAt(e), slack()); tip.hidden = false; const x = e.clientX - b.left; tip.style.left = (x + tip.offsetWidth + 24 > b.width ? x - tip.offsetWidth - 14 : x + 14) + 'px'; tip.style.top = '10px'; };
  c.onpointerleave = () => { tip.hidden = true; paint(); };
}

const blamed = (i, id) => isLag(i) && i.causes[0] && i.causes[0].app === id && i.causes[0].score >= .5;

// ---------- one program, its whole story ----------
async function programPage(id, res, keep) {
  const [from, to] = spanFor(); res = RES[res] ? res : 'c'; const a = app(id), me = S.token = {};
  if (!keep || S.prog !== id) { S.prog = id; S.beside = null; $('#page').replaceChildren(el('div', 'wrap wide')); }
  let v, hrs; try { [v, hrs] = await Promise.all([api(`/api/program?id=${id}&from=${from}&to=${to}&n=480`), S.hoursOf === id ? S.hours : api('/api/hours?id=' + id)]); } catch (e) { return toast(e.message); }
  if (S.token !== me) return; S.hoursOf = id; S.hours = hrs;
  const w = el('div', 'wrap wide'), now = S.last && (S.last.a || []).find(x => x.k === id), r = RES[res], cur = now ? r.of(now) : 0, u = v.usual[res], learned = v.mins >= 60;
  let say = now ? 'Running now' : v.ran ? 'Not running right now' : 'Not running in this span';
  if (now) { if (!learned) say = `Using ${r.fmt(cur)} of ${low(r.name)} now. Its usual is known after an hour of running.`; else if (u[2] && cur > u[2] * 1.5 && cur > r.min * 2) say = `Using far more ${low(r.name)} than usual: ${r.fmt(cur)} now, normally up to ${r.fmt(u[2])}.`; else if (u[2] < r.min) say = cur < r.min ? `Quiet on ${low(r.name)}, as usual.` : `Normally quiet on ${low(r.name)}, but using ${r.fmt(cur)} now.`; else say = `Behaving as usual. ${r.name} is ${r.fmt(cur)} now, normally ${u[0] < r.min / 4 ? 'up to ' : r.fmt(u[0]) + ' to '}${r.fmt(u[2])}.`; }
  const back = btn('ghost', 'Back', () => history.length > 1 ? history.back() : go('board')); add(w, add(el('div', 'who'), icon(id), add(el('div', 't'), el('h1', '', a.name), el('p', 'lead', say)), back)); ctx(w.lastChild, () => appMenu(id, res));
  add(w, add(el('div', 'bar'), seg(RK.map(k => [k, RES[k].name, k]), res, k => go('program', id, k, true), 'Resource in focus'), pageRange(() => programPage(id, res, true))));
  const grid = el('div', 'pgrid'), left = el('div', 'box plot'), right = el('div', 'pright'); add(grid, left, right); w.append(grid);
  const top = $('#page').scrollTop; $('#page').replaceChildren(w); $('#page').scrollTop = keep ? top : 0;
  story(left, v, id, res);

  { const ib = el('div', 'box intro'); add(ib, el('h2', '', 'What it is')); const c = el('div', 'acard'); ib.append(c); right.append(ib); aboutCard(c, id, true); }
  // what moves with it
  const links = v.links[res] || [], lb = el('div', 'box'); add(lb, el('h2', '', 'What moves with its ' + low(r.name)));
  if (!links.length) lb.append(el('p', 'empty', learned ? 'Nothing reliable. Its jumps come and go on their own.' : 'Needs a few jumps to learn from.'));
  for (const l of links) {
    const same = l.k === id, q = RES[l.r], x = el('button', 'row lk'), on = S.beside && S.beside.k === l.k && S.beside.r === l.r; x.setAttribute('aria-pressed', String(!!on));
    add(x, icon(l.k), add(el('span', 't'), el('b', '', (same ? 'Its own ' : app(l.k).name + ', ') + low(q.name)), el('small', '', `${l.h} of ${l.n} times, ` + (l.l >= 1 ? `about ${ms(l.l * 1000).replace('.0', '')} later` : l.l <= -1 ? `about ${ms(-l.l * 1000).replace('.0', '')} before` : 'at the same moment'))), swatch(l.r));
    x.title = same ? 'Bring it into focus' : 'Lay it under the timeline'; x.onclick = () => { if (same) return go('program', id, l.r, true); S.beside = on ? null : l; programPage(id, res, true); }; lb.append(x);
  }
  if (links.length) lb.append(el('p', 'fine', 'They jump together far more often than chance. That is a strong hint, not proof of cause.')); right.append(lb);

  // habits
  const hb = el('div', 'box'); add(hb, el('h2', '', 'When it uses ' + low(r.name)), heat(hrs, res)); right.append(hb);
  if (v.sites && v.sites.length) { const sb = el('div', 'box'), mx = v.sites[0].i + v.sites[0].o; add(sb, el('h2', '', 'Talking to')); const d = el('div', 'svcs flat'); for (const s of v.sites.slice(0, 12)) d.append(...siteRow(s, id, mx)); sb.append(d); right.append(sb); }
  const inc = [...S.inc.values()].filter(i => blamed(i, id)).sort((x, y) => y.t0 - x.t0);
  if (inc.length) { const b = el('div', 'box'); add(b, el('h2', '', `Blamed for ${inc.length} lag ${inc.length > 1 ? 'moments' : 'moment'}`)); for (const i of inc.slice(0, 6)) b.append(lagRow(i)); right.append(b); }
}
async function story(box, v, id, res) {
  const g = v.grid, to = g.from + g.n * g.step, order = [res, ...RK.filter(k => k !== res)], rows = order.map(k => ({ k, id, s: v.s[k], u: v.usual[k], big: k === res }));
  if (S.beside) { try { const o = await api(`/api/program?id=${S.beside.k}&from=${g.from}&to=${to}&n=480`); rows.splice(1, 0, { k: S.beside.r, id: S.beside.k, s: o.s[S.beside.r].slice(0, g.n), u: o.usual[S.beside.r], beside: true }); } catch { } }
  const L = el('div', 'slabels'), P = el('div', 'splot'), c = el('canvas'), line = el('div', 'sline'), sum = el('div', 'sline sel'); line.hidden = true; sum.hidden = true; add(P, c, sum, line); add(box, L, P);
  for (const q of rows) {
    const r = RES[q.k], other = q.id !== id, e = el(q.big || other ? 'div' : 'button', 'sl' + (q.big ? ' big' : '') + (other ? ' other' : '')); e.style.setProperty('--c', `var(${r.col})`); q.v = el('b', 'v'); q.t = el('span', 's');
    const share = v.share[q.k]; add(e, add(el('span', 'n'), other ? icon(q.id) : swatch(q.k), other ? el('span', 'cut', app(q.id).name) : r.name), q.v, q.t); q.base = other ? low(r.name) + ', laid alongside' : q.big && share ? pct(share * 100) + ' of all ' + low(r.name) + ' used' : 'peak ' + r.fmt(v.peak[q.k]);
    if (q.big && (q.k === 'd' || q.k === 'n')) q.base = bytes(v.tot[q.k]) + ' in total, ' + pct((share || 0) * 100) + ' of the PC'; if (e.tagName === 'BUTTON') { e.title = 'Bring into focus'; e.onclick = () => go('program', id, q.k, true); } L.append(e);
  }
  const run = v.run.map((n, i) => g.ok[i] ? n / g.ok[i] : -1);
  const paint = at => {
    const f = fit(c); if (!f) return; const { g: x, w, h } = f, ax = 22, rh = 12, unit = (h - ax - rh) / rows.reduce((s, q) => s + (q.big ? 3.4 : 1), 0), bw = w / g.n; let y = 0;
    lagBands(x, g.from, to, w, 0, h - ax, i => blamed(i, id) ? .38 : .1);
    for (const q of rows) {
      const hh = unit * (q.big ? 3.4 : 1), r = RES[q.k], bot = y + hh - 3, topY = y + 10, vals = q.s, peak = Math.max(...vals, 0), mx = niceMax(Math.max(peak, r.min, q.big && q.u && v.mins >= 60 ? q.u[2] * 1.1 : 0)), Y = z => bot - Math.min(1, z / mx) * (bot - topY), col = css(r.col);
      x.fillStyle = css('--line'); x.fillRect(0, Math.round(y), w, 1);
      if (q.big && q.u && v.mins >= 60 && q.u[2] > 0) { x.fillStyle = css('--ink2'); x.globalAlpha = .14; x.fillRect(0, Y(q.u[2]), w, Math.max(2, Y(q.u[0]) - Y(q.u[2]))); x.globalAlpha = 1; x.fillStyle = css('--ink2'); x.textAlign = 'left'; x.textBaseline = 'bottom'; x.fillText('its usual range', 6, Y(q.u[2]) - 3 < topY + 8 ? Y(q.u[2]) + 14 : Y(q.u[2]) - 3); }
      x.beginPath(); let on = false, s0 = 0; const segs = []; for (let i = 0; i < g.n; i++) { if (!g.ok[i]) { if (on) segs.push([s0, i - 1]); on = false; continue; } const X = (i + .5) * bw; if (!on) { x.moveTo(X, Y(vals[i])); s0 = i; on = true; } else x.lineTo(X, Y(vals[i])); } if (on) segs.push([s0, g.n - 1]);
      x.strokeStyle = col; x.lineWidth = q.big ? 2.4 : 1.9; x.lineJoin = x.lineCap = 'round'; x.stroke(); x.fillStyle = fade(x, col, topY, bot, q.big ? .5 : .4, .04); for (const [a, b] of segs) { x.beginPath(); x.moveTo((a + .5) * bw, bot); for (let i = a; i <= b; i++) x.lineTo((i + .5) * bw, Y(vals[i])); x.lineTo((b + .5) * bw, bot); x.fill(); if (a === b) x.fillRect(a * bw, Y(vals[a]), Math.max(2, bw), bot - Y(vals[a])); } x.globalAlpha = 1;
      x.fillStyle = css('--ink3'); x.textAlign = 'right'; x.textBaseline = 'top'; x.fillText(r.fmt(mx), w - 3, y + 4); q.y = y; q.h = hh; y += hh;
    }
    // when it was running at all
    x.fillStyle = css('--line'); x.fillRect(0, y, w, 1); for (let i = 0; i < g.n; i++) if (run[i] > 0) { x.fillStyle = css('--ink2'); x.globalAlpha = .35 + .5 * run[i]; x.fillRect(i * bw, y + 5, bw + .4, 5); } x.globalAlpha = 1; timeAxis(x, g.from, to, w, h - 10);
    [...L.children].forEach((e, i) => { e.style.top = rows[i].y + 'px'; e.style.height = rows[i].h + 'px'; });
    for (const q of rows) { const z = at != null ? q.s[at] : null; q.v.textContent = z != null ? (g.ok[at] ? RES[q.k].fmt(z) : 'PC off') : RES[q.k].fmt(q.s.reduce((s, a, i) => s + (g.ok[i] ? a : 0), 0) / Math.max(1, g.ok.filter(Boolean).length)); q.t.textContent = at != null ? when(g.from + at * g.step) : q.big ? 'on average. ' + q.base : q.beside ? q.base : 'on average, ' + q.base; }
  };
  requestAnimationFrame(() => paint()); new ResizeObserver(() => paint()).observe(P);
  const slot = e => { const b = P.getBoundingClientRect(); return Math.max(0, Math.min(g.n - 1, Math.floor((e.clientX - b.left) / b.width * g.n))); };
  P.onpointermove = e => { const b = P.getBoundingClientRect(); line.hidden = false; line.style.left = e.clientX - b.left + 'px'; paint(slot(e)); }; P.onpointerleave = () => { line.hidden = true; paint(); };
  P.title = 'Click to see the whole PC at that moment'; P.onclick = e => { const t = g.from + (slot(e) + .5) * g.step; go('board'); const half = Math.max(150e3, g.step * 2); setTimeout(() => { goTo(t - half, t + half); pin(t); }, 30); };
}
function heat(h, res) {
  const w = el('div', 'heat'), v = h.use[res], mx = Math.max(...v) || 1, r = RES[res]; w.append(el('span'));
  for (let i = 0; i < 24; i++) w.append(el('i', 'hh', i % 6 === 0 ? two(i) : ''));
  ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].forEach((d, n) => { w.append(el('span', '', d)); for (let i = 0; i < 24; i++) { const c = n * 24 + i, e = el('i'); if (h.on[c]) { e.style.background = `var(${r.col})`; e.style.opacity = v[c] > 0 ? .12 + .88 * Math.sqrt(v[c] / mx) : .05; } else e.className = 'no'; e.title = `${d} ${two(i)}:00, ` + (h.on[c] ? r.fmt(v[c]) + ' on average' : 'not recorded yet'); w.append(e); } });
  return w;
}

// ---------- lag, flags, log, settings ----------
// Who got in the way this week: it was felt, it came back, and there's something to do about it. A fault that
// Windows itself logged counts the first time. A game is never one, since it's what the PC is there for.
const FAULT = new Set(['gpudrv', 'drive', 'hw']);
function offenders(days = 7) {
  const m = new Map(), from = Date.now() - days * 864e5;
  for (const i of allLag()) {
    const c = i.causes[0]; if (!c || i.t1 < from || c.score < .55 || !isLag(i) || !c.fix || c.app && (c.app === i.app || app(c.app).tag === 'game')) continue;
    const k = c.app || c.kind; let o = m.get(k); if (!o) m.set(k, o = { c, n: 0, lost: 0, last: 0, ids: [] });
    o.n++; if (!i.arch) o.live = true; o.lost += i.lost || 0; o.ids.push(i); if (i.t0 > o.last) { o.last = i.t0; o.c = c; }
  }
  return [...m.values()].filter(o => o.live && (o.n > 1 || FAULT.has(o.c.kind))).sort((a, b) => b.lost - a.lost || b.n - a.n);
}
// what it did to you, in the words of the moments themselves
function harm(o) { const m = new Map(); for (const i of o.ids) m.set(i.title, (m.get(i.title) || 0) + 1); return [...m].sort((a, b) => b[1] - a[1])[0][0]; }
const NOUN = { slowdrive: 'A slow drive', drive: 'A drive that stops answering', vram: 'Full graphics memory', lan: 'The link to your router', isp: 'Your internet provider', gpudrv: 'The graphics driver', hw: 'A hardware fault', clock: 'A slowed-down processor', heat: 'Heat' };
const culprit = c => c.app ? app(c.app).name : NOUN[c.kind] || c.text.replace(/ (blocked everything else|and slowed down)$/, '');
const srcBad = k => { const s = S.src.get(k); return s && s.ok === 2 ? 'Not available: ' + s.note : ''; };
const srcNote = k => { const s = S.src.get(k); return s ? s.note : ''; };
const newest = o => o.ids.sort((a, b) => b.t0 - a.t0)[0].id;

S.lagShelf = false; S.lagFind = ''; S.lagOpen = new Set(); S.lagMost = 300;
const shelfSeg = (on, live, away, fn, calm) => seg([[false, `Current${live ? ', ' + live : ''}`], ...(calm ? [['normal', `Normal use, ${calm}`]] : []), [true, `Archived${away ? ', ' + away : ''}`]], on, fn, 'Which ones');
function finder(what, value, fn) { const f = el('input', 'filter'); f.type = 'search'; f.placeholder = what; f.setAttribute('aria-label', what); f.value = value; f.dataset.find = what; f.oninput = () => { fn(f.value); const n = $('#page .filter'); if (n && n !== f) { n.focus(); n.setSelectionRange(n.value.length, n.value.length); } }; return f; }
// ---------- trouble on a beat ----------
const BEATLANE = { lag: 'frames', ping: 'ping', driver: 'intr' };
const beatSpan = b => `${b.n} times between ${clock(b.t0, false)} and ${clock(b.t1, false)}`;
// the last dozen of them on the timeline, with the lane that shows them
function seeBeat(b) {
  const k = BEATLANE[b.kind], add1 = !shown.includes(k), old = shown.slice(); if (S.page !== 'board') go('board'); if (S.look !== 'lanes') setLook('lanes');
  if (add1) { shown = [...shown, k]; buildLanes(); toast(`The ${LANES[k].name} lane is here for now`, () => { shown = old; buildLanes(); paint(); }); }
  goTo(Math.max(b.t0 - 5e3, b.t1 - b.every * 12e3), b.t1 + 5e3);
}
const beatMenu = (b, all) => ({ title: { text: b.text, sub: beatSpan(b) }, items: [{ t: 'See it on the timeline', fn: () => seeBeat(b) }, ...(b.with || []).filter(id => S.apps[id]).map(id => ({ t: app(id).name + '’s history', fn: () => go('program', id) })), SEP, { t: b.arch ? 'Put back on the list' : 'Archive', k: b.arch ? '' : 'Delete', fn: () => archive('beat', all, !b.arch) }, { t: 'Copy it', fn: () => copy([b.text, beatSpan(b) + ', ' + when(b.t1), b.fix].join('\n')) }] });
// One line for the same beat, however many evenings it was there
function beatBox(away) {
  const l = [...S.beats.values()].filter(b => !!b.arch === away && b.t1 > Date.now() - 7 * 864e5).sort((a, b) => b.t1 - a.t1), m = new Map(); if (!l.length) return null;
  for (const b of l) { const k = b.kind + Math.round(b.every) + (b.with || []); m.has(k) ? m.get(k).push(b) : m.set(k, [b]); }
  const box = el('div', 'box'); box.append(el('h2', '', 'Comes back on a steady beat'));
  for (const g of m.values()) {
    const b = g[0], ids = g.map(x => x.id), r = el('button', 'row beat'), more = g.length - 1;
    add(r, icon((b.with || [])[0], { lag: 'frames', ping: 'ping', driver: 'intr' }[b.kind]), add(el('span', 't'), el('b', '', b.text), el('small', '', beatSpan(b) + (more ? `. Also on ${more} earlier ${more > 1 ? 'occasions' : 'occasion'} this week` : ''))), el('span', 'fix', b.fix), el('span', 'w', when(b.t1)), chev(false));
    r.onclick = () => seeBeat(b); tuck(r, 'beat', ids, !away); box.append(ctx(r, () => beatMenu(b, ids)));
  }
  return box;
}
function lagPage() {
  loadLags(); const typing = document.activeElement && document.activeElement.dataset.find, of = S.lagOf, q = S.lagFind.trim().toLowerCase(), every = allLag().filter(i => !of || blamed(i, of)).sort((a, b) => b.t0 - a.t0), shelfOf = i => i.arch ? true : normal(i) ? 'normal' : false, count = k => every.filter(i => shelfOf(i) === k).length, nCalm = count('normal'), nLive = count(false), shelf = of ? null : S.lagShelf === 'normal' && !nCalm ? false : S.lagShelf, away = shelf === true;
  const all = every.filter(i => (of || shelfOf(i) === shelf) && (!q || [i.title, i.what, ...i.causes.map(c => c.text + ' ' + (c.app ? app(c.app).name : ''))].join(' ').toLowerCase().includes(q))), off = of || shelf || q ? [] : offenders(), rated = every.filter(i => i.vote), right = rated.filter(i => i.vote > 0).length;
  const w = frame('Lag', every.length ? `${(every.length - nCalm).toLocaleString('en-GB')} moments on record.` + (rated.length ? ` You rated ${rated.length}, and ${right} ${right === 1 ? 'was' : 'were'} right.` : ' Open one and say whether the verdict was right, to learn how far to trust it.') : 'Nothing recorded yet. Stutters, freezes and dropouts show up here with their cause.');
  const redo = () => { const y = $('#page').scrollTop; lagPage(); $('#page').scrollTop = y; }, bar = el('div', 'bar'), ids = l => l.filter(i => !i.old && !i.open).map(i => i.id);
  if (of) add(bar, el('span', '', 'Every moment blamed on ' + app(of).name + ', archived ones too'), btn('ghost', 'Show all', () => { S.lagOf = null; lagPage(); }));
  else if (every.length || S.beats.size) { add(bar, shelfSeg(shelf, nLive, count(true) + [...S.beats.values()].filter(b => b.arch).length, v => { S.lagShelf = v; S.lagMost = 300; lagPage(); }, nCalm), finder('Find a cause or program', S.lagFind, v => { S.lagFind = v; redo(); })); if (ids(all).length > 1) { const b = btn('ghost', away ? 'Put all back' : 'Archive all', () => archive('lag', ids(all), !away)); b.title = away ? 'Every moment shown here' : 'Off this list, still on record'; bar.append(b); } }
  w.append(bar);
  if (shelf === 'normal' && all.length) w.append(el('p', 'fine', 'The PC was busy, you were switching windows, or a game hitched by itself. None of it counts as lag. Open one and press “It was real” if it bothered you.'));
  const beat = of || q || shelf === 'normal' ? null : beatBox(away); if (beat) w.append(beat);
  if (!off.length && shelf === false && !q && nLive && !beat) w.append(el('p', 'fine', 'Nothing got in your way more than once this week. Single moments are below.'));
  if (off.length) {
    const cols = [{ k: 'who', t: 'Cause', kind: 'text', of: o => culprit(o.c) }, { t: 'What to do' }, { k: 'n', t: 'Times', kind: 'num', cls: 'r', of: o => o.n }, { k: 'lost', t: 'Lag', kind: 'num', cls: 'r', of: o => o.lost }, { k: 'last', t: 'Last', kind: 'time', cls: 'r', of: o => o.last }];
    const b = el('div', 'box'); b.append(el('h2', '', 'Repeat offenders this week'), sortHead('offenders', cols, 'row off hd', redo));
    for (const o of sorted('offenders', cols, off.slice(0, 8))) { const r = el('button', 'row off'); add(r, icon(o.c.app, o.c.lane), add(el('span', 't'), el('b', '', culprit(o.c)), el('small', '', harm(o))), el('span', 'fix', o.c.fix || '')); cells(r, String(o.n), ms(o.lost), when(o.last)); r.append(chev(false)); r.onclick = () => openIncident(newest(o)); ctx(r, () => lagMenu(o.ids[0])); b.append(r); }
    w.append(b);
  }
  // By time, the days stay apart and one cause that struck five times in a day is one line. By anything else it's a plain list.
  const cols = [{ k: 'cause', t: 'Cause', kind: 'text', of: i => (i.causes[0] || {}).text }, { k: 'what', t: 'What happened', kind: 'text', of: i => i.title + ', ' + i.what }, { k: 'match', t: 'Match', kind: 'num', of: i => i.vote ? (i.vote > 0 ? 4 : 0) : { strong: 3, likely: 2, guess: 1 }[i.conf] || 1 }, { k: 'when', t: 'When', kind: 'time', cls: 'r', of: i => i.t0 }];
  const by = sortOf('lag'), days = !by || by[0] === 'when', box = el('div', 'box'), list = sorted('lag', cols, all); let left = S.lagMost;
  const row = (i, part) => {
    const c = i.causes[0] || {}, r = el('button', 'row inc' + (part ? ' part' : '')); add(r, icon(c.app, c.lane), add(el('span', 't'), el('b', '', c.text)), add(el('span', 't'), el('small', '', normal(i) ? i.aside : i.title + ', ' + low(i.what))), i.vote ? el('span', 'conf', i.vote > 0 ? 'You: right' : 'You: wrong') : normal(i) ? el('span', 'conf') : conf(i.conf), el('span', 'w', days ? clock(i.t0) : when(i.t0)), chev(false));
    r.onclick = () => openIncident(i.id); if (!i.old && !i.open) tuck(r, 'lag', [i.id], !i.arch); box.append(ctx(r, () => lagMenu(i))); left--;
  };
  const many = (l, key) => {
    const i = l[0], c = i.causes[0] || {}, open = S.lagOpen.has(key), r = el('button', 'row inc'), t = l.map(x => x.t0), a = Math.min(...t), b = Math.max(...t); add(r, icon(c.app, c.lane), add(el('span', 't'), el('b', '', c.text)), add(el('span', 't'), el('small', '', `${normal(i) ? i.aside + ', ' : ''}${l.length} times between ${clock(a, false)} and ${clock(b, false)}`)), normal(i) ? el('span', 'conf') : conf(i.conf), el('span', 'w', clock(i.t0)), chev(open));
    r.setAttribute('aria-expanded', String(open)); r.dataset.key = key; r.onclick = () => { open ? S.lagOpen.delete(key) : S.lagOpen.add(key); redo(); const n = $(`#page [data-key="${CSS.escape(key)}"]`); n && n.focus({ preventScroll: true }); }; const can = ids(l);
    if (can.length) tuck(r, 'lag', can, !away); box.append(ctx(r, () => ({ title: { icon: icon(c.app, c.lane), text: c.text || i.title, sub: l.length + ' times' }, items: [{ t: open ? 'Fold away' : 'Show each one', fn: () => r.onclick() }, { t: 'Open the latest', fn: () => openIncident(i.id) }, SEP, { t: `${away ? 'Put back' : 'Archive'} these ${l.length}`, k: away ? '' : 'Delete', off: can.length ? '' : 'They’re too far back for that', fn: () => archive('lag', can, !away) }] }))); left--; if (open) for (const x of l) if (left > 0) row(x, true);
  };
  if (list.length) box.append(sortHead('lag', cols, 'row inc hd', redo)); w.append(box);
  if (!days) { for (const i of list) if (left > 0) row(i); } else {
    const m = new Map(); for (const i of list) { const d = new Date(i.t0).toDateString(); m.has(d) ? m.get(d).push(i) : m.set(d, [i]); }
    for (const [d, l] of m) {
      if (left <= 0) break; const can = ids(l), name = sameDay(l[0].t0, Date.now()) ? 'Today' : sameDay(l[0].t0, Date.now() - 864e5) ? 'Yesterday' : new Date(l[0].t0).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: new Date(l[0].t0).getFullYear() === new Date().getFullYear() ? undefined : 'numeric' });
      box.append(add(el('div', 'hgrp'), name, el('small', '', String(l.length)), can.length > 1 && !of && m.size > 1 ? link(away ? 'Put this day back' : 'Archive this day', () => archive('lag', can, !away)) : null));
      const g = new Map(); for (const i of l) { const k = of ? i.id : i.sig || i.id; g.has(k) ? g.get(k).push(i) : g.set(k, [i]); } for (const [k, x] of g) if (left > 0) x.length > 1 ? many(x, d + '|' + k) : row(x[0]);
    }
  }
  if (left <= 0) box.append(btn('row moreaway', 'Show more', () => { S.lagMost += 300; redo(); }));
  if (!list.length && beat && shelf) box.remove(); else if (!list.length && every.length) box.append(el('p', 'empty', q ? 'Nothing matches.' : shelf ? 'Nothing archived. Rest the pointer on a moment and press the box at its end, or press Delete.' : 'All archived. The next stutter, freeze or dropout shows up here.')); if (!every.length) box.remove();
  if (typing) { const f = $('#page .filter'); if (f) { f.focus({ preventScroll: true }); f.setSelectionRange(f.value.length, f.value.length); } }
}
function flagMenu(f) {
  const set = v => api('/api/flag', { id: f.id, known: v }).then(() => { f.known = v; if (S.page === 'flags') flagsPage(); lookList(); toast(v ? "Marked as known. It won't be raised again." : 'Back on the list'); }).catch(e => toast(e.message));
  return { title: { text: f.title, sub: when(f.t) }, items: [{ t: f.known ? 'Warn me again' : 'I know this, never raise it again', fn: () => set(!f.known) }, ...(f.known ? [] : [archItem('flag', f.id, f)]), SEP, ...judgeItems('flag', f), SEP,
    { t: 'Rewind to when it happened', fn: () => { if (S.page !== 'board') go('board'); goTo(f.t - 15e4, f.t + 15e4); pin(f.t); } }, f.rule.startsWith('home-') ? { t: 'See it on the Network page', fn: () => go('network', 'home') } : { t: 'Its program’s history', off: f.app && S.apps[f.app] ? '' : 'No program is tied to it', fn: () => go('program', f.app, 'n') }, { t: 'Open file location', off: f.app && app(f.app).path ? '' : 'No file is tied to it', fn: () => show('folder', f.app) }, SEP, { t: 'Copy it', fn: () => copy([f.title, f.why, f.detail].filter(Boolean).join('\n')) }] };
}
function eventMenu(e) {
  return { title: { text: e.title, sub: when(e.last) }, items: [{ t: 'Read the full entry', fn: () => go('log', e.key) }, archItem('event', e.key, e), SEP, ...judgeItems('event', e), SEP, { t: 'Rewind to the last time', fn: () => { if (S.page !== 'board') go('board'); goTo(e.last - 15e4, e.last + 15e4); pin(e.last); } }, { t: 'Search the web for it', fn: () => web(`Windows event ${e.prov} ${e.eid}`) }, { t: 'Open Event Viewer', fn: () => show('page', 'events') }, SEP, { t: 'Copy it', fn: () => copy(`${e.title}\n${e.prov} ${e.eid}\n${e.sample || ''}`) }] };
}
const siteMenu = (s, k, ips) => ({ title: { icon: icon(k), text: s, sub: 'used by ' + app(k).name }, items: [...(ips && ips.length ? [...ips.slice(0, 3).map(a => ({ t: 'Search the web for ' + a, fn: () => web(`"${a}" who owns this address`) })), { t: ips.length > 1 ? 'Copy the addresses' : 'Copy the address', fn: () => copy(ips.join('\n')) }] : [{ t: 'Search the web for ' + short(s, 32), fn: () => web(`"${s}" what is this server`) }, { t: 'Copy the name', fn: () => copy(s) }]), SEP, ...appMenu(k, 'n').items] });
const short = (s, n) => s.length > n ? s.slice(0, n - 1) + '…' : s;
const LEVELS = [[3, 'Important'], [2, 'Take a look'], [1, 'Worth knowing'], [0, 'Routine']]; // the same words, in the same order, wherever things are ranked
S.flagShelf = false; S.flagOpen = new Map();
function flagsPage() {
  const every = [...S.flags.values()].sort((a, b) => (S.flagNew ? 0 : b.sev - a.sev) || b.t - a.t), live = every.filter(f => !put_away(f)).length, shelf = S.flagShelf, l = every.filter(f => put_away(f) === shelf), ids = l.filter(f => !f.known).map(f => f.id);
  const w = frame('Flags', (live ? `${live} change${live > 1 ? 's' : ''} from this PC’s normal. ` : 'Nothing out of the ordinary. ') + (S.learning ? 'Still learning what is normal here, for the first day.' : '')), bar = el('div', 'bar'), b = el('div', 'box');
  if (every.length) { bar.append(shelfSeg(shelf, live, every.length - live, v => { S.flagShelf = v; flagsPage(); })); if (l.length > 1) bar.append(seg([[false, 'Most serious first'], [true, 'Newest first']], !!S.flagNew, v => { S.flagNew = v; store('flagNew', v); flagsPage(); }, 'Order')); if (ids.length > 1) { const x = btn('ghost end', shelf ? 'Put all back' : 'Archive all', () => archive('flag', ids, !shelf)); x.title = shelf ? 'Except the ones you know' : 'Off this list, still on record. Each comes back if it happens again.'; bar.append(x); } w.append(bar); }
  if (!l.length) b.append(el('p', 'empty', !every.length ? 'New startup entries, unsigned programs going online, scripts that hide themselves and similar show up here.' : shelf ? 'Nothing archived.' : 'All dealt with. Anything new shows up here, and so does an archived one that happens again.'));
  const set = (f, v) => api('/api/flag', { id: f.id, known: v }).then(() => { f.known = v; if (S.page === 'flags') relist(); });
  const one = f => {
    const open = S.flagOpen.has(f.id) ? S.flagOpen.get(f.id) : f.sev === 3 && !shelf, r = el('button', 'row fl'), d = el('div', 'open fopen'), dl = el('dl', 'facts'), acts = el('div', 'acts');
    add(r, sevIcon(f.sev), add(el('span', 't'), el('b', '', f.title), open ? null : el('small', '', f.why)), el('span', 'nolog', f.known ? 'You know this one' : markText(f)), el('span', 'w', when(f.t)), chev(open)); r.setAttribute('aria-expanded', String(open)); r.dataset.key = f.id;
    r.onclick = () => { S.flagOpen.set(f.id, !open); relist(); const n = $(`#page [data-key="${f.id}"]`); n && n.focus({ preventScroll: true }); }; if (!f.known) tuck(r, 'flag', [f.id], !f.arch); b.append(ctx(r, () => flagMenu(f))); if (!open) return;
    add(dl, el('dt', '', 'Why'), el('dd', '', f.why), el('dt', '', 'Innocent reasons'), el('dd', '', f.benign), el('dt', '', 'Next'), el('dd', '', f.next)); if (f.detail) add(dl, el('dt', '', 'Seen'), add(el('dd'), el('pre', '', f.detail)));
    const k = btn('ghost', f.known ? 'Warn me again' : 'I know this', () => set(f, !f.known).then(() => toast(f.known ? "Marked as known. It won't be raised again." : 'Back on the list', () => set(f, !f.known))).catch(e => toast(e.message))); k.title = f.known ? 'Put it back on the list' : 'Take it off the list and never raise it again';
    add(acts, k); if (!f.known) { const x = btn('ghost', f.arch ? 'Put back on the list' : 'Archive', () => archive('flag', [f.id], !f.arch)); x.title = f.arch ? '' : 'Off the list for now. It comes back if it happens again.'; acts.append(x); }
    if (f.app && S.apps[f.app]) acts.append(btn('ghost', 'Its program’s history', () => go('program', f.app, 'n'))); if (f.rule.startsWith('home-')) acts.append(btn('ghost', 'See it on the Network page', () => go('network', 'home'))); if (f.rule === 'browser-ext') acts.append(btn('ghost', 'See what it sends', () => go('network', 'extensions')));
    b.append(ctx(add(d, dl, judgeBox('flag', f), acts), () => flagMenu(f)));
  };
  if (S.flagNew || shelf) l.forEach(one); else for (const [n, name] of LEVELS) { const g = l.filter(f => f.sev === n); if (g.length) { b.append(add(el('div', 'hgrp'), name, el('small', '', String(g.length)))); g.forEach(one); } }
  w.append(b); if (S.flagAt) { const n = $(`#page [data-key="${S.flagAt}"]`); S.flagAt = null; n && requestAnimationFrame(() => n.scrollIntoView({ block: 'center' })); }
}
function logPage(openKey) {
  const w = frame('Windows log', 'Every entry from the past week, grouped with its twins and put in plain words.');
  const bar = el('div', 'bar'), f = el('input', 'filter'), b = el('div', 'box'); f.type = 'search'; S.evCat = S.evCat || '';
  const nArch = () => [...S.events.values()].filter(e => e.arch).length, tools = () => bar.replaceChildren(seg([[false, 'What matters'], [true, 'Everything'], ['arch', `Archived${nArch() ? ', ' + nArch() : ''}`]], S.evAll || false, v => { S.evAll = v; body(); tools(); }, 'How much'), seg([['', 'All'], ['power', 'Power'], ['hardware', 'Hardware'], ['programs', 'Programs'], ['services', 'Services'], ['security', 'Security'], ['updates', 'Updates'], ['network', 'Network']], S.evCat, v => { S.evCat = v; body(); tools(); }, 'Kind'), f, ...(shown.length > 1 ? [btn('ghost', S.evAll === 'arch' ? 'Put all back' : 'Archive all', () => archive('event', shown, S.evAll !== 'arch'))] : []));
  const near = S.logAt; S.logAt = null; if (near) { const c = add(el('div', 'bar'), el('span', '', 'Only entries within five minutes of ' + when(near).replace(/\d\d:\d\d$/, '') + clock(near)), btn('ghost', 'Show all', () => logPage())); w.append(c); }
  f.placeholder = 'Search the log'; f.setAttribute('aria-label', 'Search the log'); f.oninput = () => { body(); }; add(w, bar, b); let jumped = false, shown = [], openNow = new Set(openKey ? [openKey] : []); if (openKey && (S.events.get(openKey) || {}).arch) S.evAll = 'arch'; else if (openKey && S.evAll === 'arch') S.evAll = false;
  const body = () => {
    const q = f.value.toLowerCase(), now = Date.now(), all = [...S.events.values()];
    const l = all.filter(e => !near || (e.times || []).some(t => Math.abs(t - near) < 3e5)).filter(e => S.evAll === 'arch' ? e.arch : near || S.evAll ? true : !e.arch && (q || openNow.has(e.key) || e.rank >= 1)).filter(e => (!S.evCat || e.cat === S.evCat) && (!q || (e.title + e.prov + e.eid + e.sample + e.plain).toLowerCase().includes(q))).sort((x, y) => y.rank - x.rank || y.last - x.last);
    const cols = [{ k: 'what', t: 'What happened', kind: 'text', of: e => e.title }, { t: 'Past 7 days' }, { k: 'n', t: 'Count', kind: 'num', cls: 'r', of: e => e.count }, { k: 'last', t: 'Last', kind: 'time', cls: 'r', of: e => e.last }], out = [sortHead('log', cols, 'row ev hd', body)];
    const groups = sortOf('log') || S.evAll === 'arch' ? [[-1, '']] : LEVELS;
    for (const [n, name] of groups) { const part = n < 0 ? sorted('log', cols, l) : l.filter(e => e.rank === n); if (n >= 0 && part.length) out.push(add(el('div', 'hgrp'), name, el('small', '', String(part.length))));
    for (const e of part) {
      const r = el('button', 'row ev' + (e.rank ? '' : ' noise')), c = el('canvas', 'ticks'), o = el('div', 'open'); o.hidden = !openNow.has(e.key); const ch = chev(!o.hidden); add(r, sevIcon(e.rank), add(el('span', 't'), el('b', '', e.title), e.plain ? el('small', '', e.plain) : null), c); if (e.mark) r.querySelector('.t b').append(el('i', 'mine', markText(e))); cells(r, String(e.count), when(e.last)); r.append(ch); tuck(r, 'event', [e.key], !e.arch);
      add(o, el('pre', '', e.sample || 'Windows gave no further text.'), el('p', 'fine', `Look it up as: ${e.prov} ${e.eid}`), judgeBox('event', e), add(el('div', 'acts'), btn('ghost', e.arch ? 'Put back on the list' : 'Archive', () => archive('event', [e.key], !e.arch))));
      r.setAttribute('aria-expanded', String(!o.hidden)); r.onclick = () => { o.hidden = !o.hidden; o.hidden ? openNow.delete(e.key) : openNow.add(e.key); ch.classList.toggle('dn', !o.hidden); r.setAttribute('aria-expanded', String(!o.hidden)); }; ctx(r, () => eventMenu(e)); ctx(o, () => eventMenu(e)); o.querySelector('pre').classList.add('sel'); out.push(r, o);
      requestAnimationFrame(() => { const f = fit(c); if (!f) return; const g = f.g; g.fillStyle = css('--line2'); g.fillRect(0, f.h / 2, f.w, 1); g.fillStyle = [css('--ink3'), css('--ink2'), css('--warn'), css('--bad')][e.rank]; for (const t of e.times || []) { const x = (t - now + 6048e5) / 6048e5 * f.w; if (x >= 0) g.fillRect(x - 1, 3, 2, f.h - 6); } if (openKey === e.key && !jumped) { jumped = true; r.scrollIntoView({ block: 'center' }); } });
    } }
    const hid = all.reduce((n, e) => n + (e.rank === 0 && !e.arch ? e.count : 0), 0); shown = l.filter(e => S.evAll === 'arch' || !e.arch && e.rank > 0).map(e => e.key); if (!S.evAll && !q && !near && hid) { const p = el('p', 'empty', `${hid.toLocaleString('en-GB')} routine entries hidden. `); p.append(link('Show them', () => { S.evAll = true; body(); tools(); })); out.push(p); } if (!l.length) out.splice(1, 0, el('p', 'empty', near ? 'Windows logged nothing around then.' : S.evAll === 'arch' ? 'Nothing archived.' : q ? 'Nothing matches.' : 'Nothing here that needs you.')); b.replaceChildren(...out);
  };
  S.logDraw = () => { body(); tools(); }; body(); tools();
}
function settingsPage() {
  const w = frame('Settings', [S.pc.cpu, S.pc.gpu || 'graphics card not named', (S.pc.ram || 0) + ' GB', S.pc.os].filter(Boolean).join(', ')), cols = el('div', 'cols'), b1 = el('div', 'box'), b2 = el('div', 'box'), s = el('div', 'box'), tab = S.setTab || 'record', broken = [...S.src.values()].filter(x => x.ok === 2).length; let b = b1;
  w.append(add(el('div', 'bar'), seg([['record', 'Recording'], ['look', 'Looks'], ['keys', 'Mouse and keyboard'], ['data', 'Data sources' + (broken ? `, ${broken} not working` : '')]], tab, v => go('settings', v), 'Settings for'))); if (tab === 'look') return w.append(looksBox());
  b1.append(el('h2', '', 'When it runs, and what it keeps')); b2.append(el('h2', '', 'What it measures')); if (tab === 'record') w.append(add(cols, add(el('div'), b1), add(el('div'), b2)));
  const row = (n, d, ctl) => { const r = el('div', 'set'); ctl.classList.add('ctl'); add(r, el('span', '', n), el('small', '', d), ctl); b.append(r); };
  const sw = (on, name, fn) => { const x = el('button', 'sw'); x.setAttribute('role', 'switch'); x.setAttribute('aria-checked', String(!!on)); x.setAttribute('aria-label', name); x.onclick = async () => { const v = x.getAttribute('aria-checked') !== 'true'; x.disabled = true; try { await fn(v); x.setAttribute('aria-checked', String(v)); toast(name + (v ? ' is on' : ' is off')); } catch (e) { toast(e.message); } x.disabled = false; }; return x; };
  const save = p => api('/api/settings', { settings: { ...S.set, ...p } }).then(() => Object.assign(S.set, p)), field = (name, v, fn, w) => { const h = el('input'); h.type = 'text'; h.value = v; h.style.width = w; h.setAttribute('aria-label', name); h.onchange = () => fn(h.value.trim(), h); return h; };
  const pick = (name, opts, v, fn) => { const k = el('select'); k.setAttribute('aria-label', name); for (const [a, n] of opts) { const o = el('option', '', n); o.value = a; k.append(o); } k.value = v; k.onchange = () => fn(k.value); return k; };
  row('Start with Windows', S.autoNote || 'Records from the moment you sign in.', sw(S.auto, 'Start with Windows', v => api('/api/autostart', { on: v }).then(() => { S.auto = v; setTimeout(() => S.page === 'settings' && settingsPage(), 300); })));
  if (S.up && S.up.can) row('Updates', updateSays(), add(el('span', 'upd'), updateBtn(), sw(S.set.updates === 'on', 'Look for updates', v => save({ updates: v ? 'on' : 'off' }).then(() => { updateBar(); if (v) updateDo('check').catch(() => { }); }))));
  const oa = sw(S.set.openUI && S.auto, 'Open at sign-in', v => save({ openUI: v })); oa.disabled = !S.auto; row('Open this board at sign-in', S.auto ? 'It comes back where you last left it, second screen included.' : 'Turn on Start with Windows first.', oa);
  row('When it opens', 'Normal is this window. Mini is a few numbers in a small one, on top of everything. Right-click it to set it up. The button beside minimise switches too.', pick('When it opens', [['full', 'Normal'], ['mini', 'Mini'], ['ask', 'Ask me every time']], S.set.ask ? 'ask' : S.set.mode || 'full', v => keepMode(v === 'ask' ? S.set.mode || 'full' : v, v === 'ask').then(() => toast(v === 'mini' ? 'Saved. Close this window to see it' : 'Saved')).catch(e => { toast(e.message); settingsPage(); })));
  row('Callout at the top', 'The line that says what just went wrong, or that all is smooth. The small cross on it hides one until something new happens.', pick('Callout at the top', CALLOUT, store('callout') || 'all', v => { store('callout', v); hushed = null; callout(); toast('Saved'); }));
  row('Keep every second for', `Using ${bytes(S.size || 0)} now. After that, lag, flags and a summary of each minute stay.`, pick('Keep every second for', [3, 7, 14, 30].map(d => [d, d + ' days']), S.set.keep, v => save({ keep: +v }).then(() => toast('Saved')).catch(e => toast(e.message))));
  row('Never use more than', 'When it gets there, the oldest seconds go first.', pick('Never use more than', [[500, '500 MB'], [1000, '1 GB'], [2000, '2 GB'], [5000, '5 GB']], S.set.cap, v => save({ cap: +v }).then(() => toast('Saved'))));
  b = b2;
  row('Driver delays', 'Names the driver behind a hitch. Turn off to save a little processor time.', sw(S.set.drivers, 'Driver delays', v => save({ drivers: v })));
  row('Ping', 'One tiny ping a second to your router and the address below. When that address goes silent, 9.9.9.9 and your provider’s first box are asked too, and an ordinary secure connection is tried, for a minute at a time, to tell a real outage from pings that something drops. Nothing else leaves your home unless you check for drivers or look for updates.', sw(S.set.ping, 'Ping', v => save({ ping: v })));
  row('Address to ping', '1.1.1.1 is Cloudflare. Any IPv4 address that answers pings works.', field('Address to ping', S.set.pingHost || '', (v, h) => save({ pingHost: v }).then(() => toast('Saved')).catch(e => { toast(e.message); h.value = S.set.pingHost; }), '130px'));
  row('Devices at home', 'Asks every address on this network whether a device is there, without a router login. Off on any other network until you turn it on there.', sw(!!(S.homeSum && S.homeSum.on), 'Devices at home', v => homeDo(v ? 'on' : 'off').then(() => { toast(v ? 'Looking for devices' : 'Stopped. Names are kept.'); settingsPage(); }).catch(e => { toast(e.message); settingsPage(); })));
  const pr = el('span'); add(pr, field('Currency', S.set.money || '€', v => save({ money: v }).then(() => toast('Saved')), '44px'), ' ', field('Price per kilowatt-hour', S.set.price || '', (v, h) => { const n = parseFloat(v.replace(',', '.')) || 0; save({ price: n }).then(() => toast(n ? 'Costs now show under Programs, Power' : 'Costs are off')).catch(e => toast(e.message)); }, '76px')); pr.lastChild.placeholder = '0.25'; row('Electricity price', 'Per kilowatt-hour, from your bill. Turns energy into money.', pr);
  const mk = el('div', 'box'); add(mk, add(el('div', 'helpcols inpage'), ...keyList()), el('p', 'fine', 'On an MX Master, the gesture button and the haptic panel send nothing by themselves. In Logi Options+ you can give them any of these keys.')); if (tab === 'keys') {
    b = el('div', 'box'); b.append(el('h2', '', 'Hold a key, see it differently'));
    row('Hold Ctrl for the average of the last', 'Every value on the Board becomes the average of the seconds before it. Short spikes flatten and the trend shows.', pick('Length of the average', [...new Set([10, 30, 60, 120, 300, 600, calmSec()])].sort((a, c) => a - c).map(s => [s, s === 60 ? '1 minute' : howFar(s)]), calmSec(), v => save({ avg: +v }).then(() => toast('Saved')).catch(e => toast(e.message))));
    const own = field('Your own percentile, 1 to 99.9', calmPct(), (v, h) => { const n = Number(v.replace(',', '.').replace(/[p%\s]/gi, '')); if (!(n >= 1 && n <= 99.9)) { toast('Pick a number from 1 to 99.9'); h.value = calmPct(); return; } save({ pct: Math.round(n * 10) / 10 }).then(() => { toast('Saved'); settingsPage(); }).catch(e => { toast(e.message); h.value = calmPct(); }); }, '58px');
    row('Hold Alt for the percentile', 'p95 is the level it was at or better for 95% of the stretch shown. For frame rate and clock speed better means higher, for the rest it means lower.', add(el('span', 'pctl'), seg([50, 95, 99].map(n => [n, 'p' + n]), calmPct(), v => save({ pct: +v }).then(() => { toast('Saved'); settingsPage(); }).catch(e => toast(e.message)), 'Percentile'), own));
    w.append(b, mk);
  }
  const hd = el('div', 'bar inbox'), cp = btn('ghost', 'Copy report', async () => { const r = await (await fetch('/api/report')).text(); try { await navigator.clipboard.writeText(r); toast('Report copied. It names no programs or websites.'); } catch { toast('Copying was blocked by the browser'); } }); add(hd, el('h2', '', 'Where the data comes from'), cp); s.append(hd); if (tab === 'data') w.append(s);
  const lb = el('div', 'box'), ll = btn('ghost', 'Show licences', async () => { ll.disabled = true; try { const l = await api('/api/licences'); ll.remove(); for (const x of l) lb.append(add(el('details', 'lic'), add(el('summary', '', x.name + ' '), el('small', '', x.what)), el('pre', 'sel', x.text))); } catch (e) { toast(e.message); ll.disabled = false; } });
  add(lb, add(el('div', 'bar inbox'), el('h2', '', 'About'), ll), el('p', 'fine', `LookyLook ${S.version}. Copyright 2026 kaloboli. Free software under the GNU General Public License, version 3 or later: you may share and change it under the same terms. It comes with no warranty.`)); if (tab === 'data') w.append(lb);
  for (const x of [...S.src.values()].sort((a, b) => (b.ok === 2) - (a.ok === 2))) { const r = el('div', 'row src' + (x.ok === 2 ? ' bad' : '')), i = sevIcon(x.ok === 2 ? 2 : 1); if (x.ok === 1) { i.replaceChildren(); const p = document.createElementNS(i.namespaceURI, 'path'); p.setAttribute('d', 'M3 9.5l4 4 8-9'); p.setAttribute('fill', 'none'); p.setAttribute('stroke', css('--ok')); p.setAttribute('stroke-width', '2.4'); i.append(p); i.setAttribute('aria-label', 'Working'); } add(r, i, el('span', 't', x.name), el('small', '', x.note || 'Working')); s.append(r); }
}
