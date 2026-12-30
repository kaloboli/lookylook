'use strict';
// The Board for the Bare style: the same readings as text. It shares nothing
// with the full page, because loading that page is most of what Bare saves.
// Cells are changed in place, every other second, and only when their text is new.
const $ = s => document.querySelector(s), root = document.documentElement, host = window.chrome && chrome.webview, tell = s => { if (host) host.postMessage(s); };
const get = k => { try { return JSON.parse(localStorage.getItem('bb.' + k)); } catch { return null; } };
{ const m = get('mode'); root.dataset.mode = m === 'light' || m !== 'dark' && matchMedia('(prefers-color-scheme:light)').matches ? 'light' : 'dark'; tell(`tone ${root.dataset.mode === 'light' ? 'ffffff' : '111416'} ${root.dataset.mode}`); }
if (host) { $('#frame').hidden = false; for (const b of document.querySelectorAll('#frame button')) b.onclick = () => tell(b.dataset.do); tell('hello'); }

const num = v => v >= 10 ? Math.round(v) : Math.round((v || 0) * 10) / 10, pct = v => num(v) + '%', watt = v => num(v) + ' W', ms = v => v >= 1000 ? (v / 1000).toFixed(1) + ' s' : num(v) + ' ms', mb = v => v >= 1000 ? (v / 1024).toFixed(1) + ' GB' : Math.round(v || 0) + ' MB';
const rate = v => v >= 1e6 ? (v / 1e6).toFixed(1) + ' MB/s' : v >= 1e3 ? Math.round(v / 1e3) + ' KB/s' : Math.round(v || 0) + ' B/s', some = (v, f) => v ? f(v) : '–';
const two = n => String(n).padStart(2, '0'), clock = t => { const d = new Date(t), h = two(d.getHours()) + ':' + two(d.getMinutes()); return d.toDateString() === new Date().toDateString() ? h : d.toLocaleDateString('en-GB', { weekday: 'short' }) + ' ' + h; };
const ago = v => { const s = Math.max(0, Math.round(v / 1000)); return s < 60 ? s + ' s' : s < 3600 ? Math.round(s / 60) + ' min' : s < 172800 ? Math.round(s / 3600) + ' h' : Math.round(s / 86400) + ' days'; };
let pinged = null; // while pings go unanswered only every fifth second is asked, so the last answer stands in between
const ping = t => { if (t.pn !== -2) pinged = t; else if (!pinged || t.t - pinged.t >= 8000 || t.t < pinged.t) return null; const p = t.pn === -2 ? pinged : t; return p.pn === -1 && p.p2 > 0 ? p.p2 : p.pn; };
const warm = v => v ? ` (${Math.round(v)}°)` : '';
// name, value, text, top of the scale (0: the highest seen), and what makes the row worth showing
const LANES = [
  [t => 'Processor' + warm(t.ct), t => t.c, pct, 100], [t => 'Graphics card' + warm(t.gt), t => t.g, pct, 100], [() => 'Frames', t => t.fp, v => Math.round(v) + ' fps', 0, t => t.fp],
  [() => 'Processor power', t => t.cw, watt, 0, t => t.cw], [() => 'Graphics power', t => t.gw, watt, 0, t => t.gw], [() => 'Disk', t => t.da, pct, 100], [() => 'Download', t => t.ni, rate, 0], [() => 'Upload', t => t.no, rate, 0],
  [() => 'Ping', ping, v => v < 0 ? 'lost' : ms(v), 0, t => ping(t)], [() => 'Memory', t => t.mt ? t.m / t.mt * 100 : 0, pct, 100], [() => 'Driver delays', t => Math.max(t.dm || 0, t.st || 0), ms, 0],
];
const CELL = 5000, CELLS = 60, past = new Map(); // each stretch of five seconds, with the highest of every reading
const apps = {}, lag = new Map(), flags = new Map(), events = new Map();
let set = {}, last = null, since = 0, by = 'use', find = '', seen = 0;

// bars draws a row of cells as one shape. The block characters of a font would do,
// but Windows takes some of them from another font, and then the rows don't line up.
const BAR = (c, x) => c === ' ' ? '' : c === 'x' ? `M${x} 2h.3l.7 5h-.3zM${x + .7} 2h.3l-.7 5h-.3z` : `M${x} 8v-${Math.max(+c, .7)}h1V8z`;
function bars(tr, j, text, cls) {
  let td = tr.cells[j]; if (!td || td.kind !== 'bars') { const n = document.createElement('td'), s = n.appendChild(document.createElementNS('http://www.w3.org/2000/svg', 'svg')); n.kind = 'bars'; n.className = cls; s.setAttribute('viewBox', `0 0 ${CELLS} 8`); s.setAttribute('preserveAspectRatio', 'none'); s.setAttribute('aria-hidden', 'true'); n.in = s.appendChild(document.createElementNS(s.namespaceURI, 'path')); td ? td.replaceWith(n) : tr.append(n); td = n; }
  if (td.className !== cls) td.className = cls; if (td.text !== text) td.in.setAttribute('d', [...td.text = text].map(BAR).join(''));
}

// put fills a table. A cell is [text, class, link or what a press does].
function put(body, rows) {
  while (body.rows.length > rows.length) body.deleteRow(-1);
  rows.forEach((r, i) => {
    const tr = body.rows[i] || body.insertRow();
    while (tr.cells.length > r.length) tr.deleteCell(-1);
    r.forEach(([text, cls = '', act], j) => {
      if (cls[0] === 's') return bars(tr, j, text, cls); const kind = typeof act; let td = tr.cells[j]; if (!td || td.kind !== kind) { const n = document.createElement('td'); n.kind = kind; n.in = act ? n.appendChild(document.createElement(kind === 'string' ? 'a' : 'button')) : n; n.in.append(document.createTextNode('')); if (kind === 'function') n.in.onclick = () => n.act(); td ? td.replaceWith(n) : tr.append(n); td = n; }
      if (td.className !== cls) td.className = cls; const t = td.in.firstChild; if (t.data !== text) { t.data = text; if (cls.startsWith('t')) td.title = text; } if (kind === 'string' && td.link !== act) td.in.href = td.link = act; td.act = act;
    });
  });
}
function keep(t) {
  const at = Math.floor(t.t / CELL), was = past.get(at) || LANES.map(() => null); LANES.forEach((l, i) => { const v = l[1](t); if (v != null && (was[i] == null || v < 0 || was[i] >= 0 && v > was[i])) was[i] = v; }); past.set(at, was);
  for (const k of past.keys()) if (k <= at - CELLS) past.delete(k);
}
function line(i, top) {
  const end = Math.floor(last.t / CELL), vs = Array.from({ length: CELLS }, (_, k) => (past.get(end - CELLS + 1 + k) || [])[i]), max = top || Math.max(1e-9, ...vs.map(v => v || 0));
  return vs.map(v => v == null ? ' ' : v < 0 ? 'x' : Math.max(v > 0 ? 1 : 0, Math.min(8, Math.round(v / max * 8)))).join('');
}
const lags = () => [...lag.values()].sort((a, b) => b.t0 - a.t0), calm = i => i.aside && !(i.vote > 0), cause = i => i.causes && i.causes[0] ? i.causes[0].text : i.title;
const FELT = new Set(['stutter', 'freeze', 'hang', 'net', 'restart']);
function head() {
  if (!last) return; const l = lags().filter(x => !calm(x)), i = l.find(x => !x.arch), hot = i && last.t - i.t1 < 60000, f = l.find(x => FELT.has(x.kind)), h = $('#head'), text = hot ? `${cause(i)}. ${i.title}, ${last.t - i.t1 < 3000 ? 'just now' : ago(last.t - i.t1) + ' ago'}` : 'Smooth for ' + ago(last.t - Math.max(f ? f.t1 : 0, since));
  if (h.textContent !== text) { h.textContent = text; h.className = hot ? 'lag' : ''; document.title = text + ' · LookyLook'; }
}
const USES = { use: ['Program'], c: ['Processor', a => a.c, pct], g: ['Graphics', a => a.g, pct], e: ['Power', a => a.e, watt], d: ['Disk', a => (a.r || 0) + (a.w || 0), rate], n: ['Network', a => (a.i || 0) + (a.o || 0), rate], m: ['Memory', a => a.m, mb] };
const heavy = a => (a.c || 0) * 1.6 + (a.g || 0) * .8 + (a.e || 0) * .25 + Math.min(40, USES.d[1](a) / 5e6) + Math.min(30, USES.n[1](a) / 5e5) + (a.m || 0) / 700, nameOf = k => (apps[k] || {}).name || 'Unknown program';
function programs() {
  const of = by === 'use' ? heavy : a => USES[by][1](a) || 0, q = find.trim().toLowerCase(), all = (last.a || []).filter(a => !q || (nameOf(a.k) + ' ' + ((apps[a.k] || {}).exe || '')).toLowerCase().includes(q)).sort((a, b) => of(b) - of(a)), l = all.slice(0, 30);
  put($('#apps tbody'), l.map(a => [[nameOf(a.k) + (a.n > 1 ? ' ×' + a.n : ''), 't', '/#program/' + a.k + '/c'], ...Object.values(USES).slice(1).map(u => [some(u[1](a), u[2]), 'n'])]));
  const m = $('#more'), say = !l.length ? 'Nothing matches.' : all.length > l.length ? `And ${all.length - l.length} that use less. All of them are under Programs.` : ''; if (m.textContent !== say) m.textContent = say;
}
function draw() {
  if (!last || document.hidden) return; head(); const c = $('#clock'), at = clock(Date.now()); if (c.textContent !== at) c.textContent = at;
  const mine = (last.a || []).find(a => /^lookylook/i.test((apps[a.k] || {}).exe || '')), cost = mine ? `LookyLook ${boot.version || ''} uses ${pct(mine.c)}, ${mb(mine.m)}` : 'LookyLook ' + (boot.version || ''); if ($('#cost').textContent !== cost) $('#cost').textContent = cost;
  const end = Math.floor(last.t / CELL), marks = Array.from({ length: CELLS }, (_, k) => { const a = (end - CELLS + 1 + k) * CELL; return lags().some(i => !calm(i) && i.t0 < a + CELL && i.t1 >= a) ? '8' : ' '; }).join('');
  put($('#now'), [...LANES.map((l, i) => [l, i]).filter(([l]) => !l[4] || l[4](last)).map(([l, i]) => [[l[0](last)], [l[2](l[1](last) || 0), 'n'], [line(i, l[3]), 's']]), [['Lag'], [''], [marks, 's lag']]]);
  programs();
  put($('#net'), (last.n || []).slice().sort((a, b) => (b.i || 0) + (b.o || 0) - (a.i || 0) - (a.o || 0)).slice(0, 25).map(x => [[nameOf(x.k), 't', '/#program/' + x.k + '/n'], [x.s || x.h || x.a, 't'], [rate((x.i || 0) + (x.o || 0)), 'n']]));
}
const none = t => [[[t, 'dim']]];
function lists() {
  const l = lags().filter(i => !i.arch && !calm(i)).slice(0, 10); put($('#lag'), l.length ? l.map(i => [[clock(i.t0), 'dim'], [cause(i), 't', '/#lag'], [i.what, 't dim'], i.open ? ['', 'dim'] : ['Archive', '', () => away('lag', i.id, i)]]) : none(lag.size ? 'All archived.' : 'Nothing yet.'));
  const f = [...flags.values()].filter(x => !x.arch && !x.known).map(x => ({ w: x.sev, t: x.t, row: [[clock(x.t), 'dim'], [x.title, 't' + (x.sev === 3 ? ' hot' : ''), '/#flags/' + encodeURIComponent(x.id)], ['Archive', '', () => away('flag', x.id, x)]] })), e = [...events.values()].filter(x => x.rank >= 2 && !x.arch).map(x => ({ w: x.rank, t: x.last, row: [[clock(x.last), 'dim'], [x.title, 't', '/#log/' + encodeURIComponent(x.key)], ['Archive', '', () => away('event', x.key, x)]] }));
  const all = [...f, ...e].sort((a, b) => b.w - a.w || b.t - a.t).slice(0, 12).map(x => x.row); put($('#look'), all.length ? all : none('Nothing suspicious, nothing broken.')); head();
}
async function post(path, body) { const r = await fetch(path, { method: 'POST', headers: { 'X-LookyLook': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) }); if (!r.ok) throw new Error((await r.text()).trim() || 'Something went wrong'); }
let noteT; function note(text, undo) { const n = $('#note'); clearTimeout(noteT); n.hidden = !text; n.replaceChildren(text || ''); if (undo) { const b = document.createElement('button'); b.textContent = 'Undo'; b.style.textDecoration = 'underline'; b.onclick = undo; n.append(' ', b); } if (text && undo !== false) noteT = setTimeout(() => note(''), 8000); }
async function away(what, id, x, on = true) { try { await post('/api/archive', { what, ids: [id], on }); x.arch = on; lists(); note(on ? 'Archived.' : 'Back on the list.', on ? () => away(what, id, x, false) : null); } catch (e) { note(e.message); } }

const ON = {
  tick: t => { last = t; keep(t); if (++seen % 2) draw(); }, app: a => { apps[a.id] = { name: a.name, exe: a.exe }; },
  incident: i => { lag.set(i.id, i); while (lag.size > 400) lag.delete(lag.keys().next().value); lists(); }, drop: id => { lag.delete(id); lists(); }, flag: f => { flags.set(f.id, f); lists(); }, event: g => { events.set(g.key, g); lists(); },
  arch: a => { for (const id of a.ids) { const x = { lag, flag: flags, event: events }[a.what].get(id); if (x) x.arch = a.on; } lists(); }, update: u => update(u),
};
function update(u) { if (u && u.can && u.version && get('skip') !== u.version) note(`LookyLook ${u.version} is ready. Install it under Settings.`, false); }
async function boot() {
  const r = await fetch('/api/boot'); if (r.status === 401) return location.reload(); const b = await r.json();
  if (boot.version && boot.version !== b.version) return location.reload(); boot.version = b.version; // updated while this window was open
  set = b.settings; for (const a of Object.values(b.apps)) ON.app(a); for (const [m, l, k] of [[lag, b.incidents, 'id'], [flags, b.flags, 'id'], [events, b.events, 'key']]) { m.clear(); for (const x of l || []) m.set(x[k], x); }
  const to = b.last ? b.last.t : Date.now(); last = b.last; since = b.oldest || to; past.clear(); for (const t of await (await fetch(`/api/range?from=${to - CELL * CELLS}&to=${to}&n=300`)).json()) keep(t); update(b.update); lists(); draw();
}
{ // the column heads sort
  const tr = $('#apps thead').insertRow(); for (const [k, u] of Object.entries(USES)) { const th = document.createElement('th'), b = document.createElement('button'); th.className = k === 'use' ? '' : 'n'; b.textContent = u[0]; b.title = k === 'use' ? 'Heaviest first' : 'Most first'; b.setAttribute('aria-pressed', String(k === by)); b.onclick = () => { by = k; for (const x of tr.querySelectorAll('button')) x.setAttribute('aria-pressed', String(x === b)); programs(); }; th.append(b); tr.append(th); }
}
$('#mini').hidden = !host; $('#mini').onclick = async () => { try { await post('/api/mode', { what: 'mini', on: !!set.ask }); tell('close'); } catch (e) { note(e.message); } };
$('#leave').onclick = async () => { try { await post('/api/settings', { settings: { ...set, bare: false } }); if (!host) location.href = '/'; else note('Opening again.'); } catch (e) { note(e.message); } };
$('#find').oninput = e => { find = e.target.value; if (last) programs(); };
document.addEventListener('visibilitychange', draw);
function connect() {
  const s = new EventSource('/api/stream'); let first = true, lost = false;
  s.onopen = () => { if (lost) note(''); lost = false; if (!first) boot().catch(() => { }); first = false; }; s.onerror = () => { lost = true; note('The recorder has stopped. Reconnecting.', false); };
  s.onmessage = e => { const m = JSON.parse(e.data); if (ON[m.k]) ON[m.k](m.d); };
}
boot().then(connect).catch(() => { note('The recorder doesn’t answer. Trying again.', false); setTimeout(() => location.reload(), 4000); });
