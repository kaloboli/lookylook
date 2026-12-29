'use strict';
// Explain with Claude: pick a stretch of time, see what would be handed over, ask.

let ex = null; // the question that is open
const QS = ['What happened here, and why?', 'Is anything here suspicious?', 'What should I change to make this smoother?'];
function closeExplain() { const p = $('#claude'); if (p.hidden) return false; if (ex && ex.stop) ex.stop.abort(); p.hidden = true; ex = null; document.body.classList.remove('asking'); return true; }
const exQuery = x => `from=${x.from}&to=${x.to}&focus=${x.focus || ''}&about=${x.about || ''}&dev=${x.dev || ''}&home=${x.home || ''}&sites=${x.sites ? 1 : 0}`;
const exBody = x => ({ from: x.from, to: x.to, focus: x.focus || '', about: x.about || '', dev: x.dev || '', home: x.home || '', sites: !!x.sites, q: x.q });

async function explain(o) {
  if (ex && ex.stop) ex.stop.abort(); let from = Math.round(o.from), to = Math.round(o.to); if (to - from < 5000) { const m = (from + to) / 2; from = Math.round(m - 2500); to = from + 5000; } if (S.last) to = Math.min(to, S.last.t + 999); if (to - from < 5000) from = to - 5000;
  const x = ex = { ...o, from, to, q: o.q || QS[0], sites: !!store('sites') }; document.body.classList.add('asking'); $('#claude').hidden = false; exForm(x);
  if (o.q && o.focus) return; // a new question about a program always starts fresh
  try { const t = await api('/api/asked?' + exQuery(x)); if (t && ex === x && !x.busy && !x.typed) { x.thread = t; exThread(x); } } catch { }
}
function exHead(x) {
  const n = [...S.inc.values()].filter(i => i.t1 >= x.from && i.t0 <= x.to).length, h = el('header'), day = sameDay(x.from, Date.now()) ? '' : new Date(x.from).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }) + ', ';
  const jump = link(day + clock(x.from) + ' to ' + clock(x.to), () => { if (S.page !== 'board') go('board'); goTo(x.from - (x.to - x.from) * .05, x.to + (x.to - x.from) * .05); }); jump.title = 'Show it on the timeline';
  add(h, el('h2', '', 'Explain with Claude'), btn('ghost', 'Close', closeExplain));
  const what = x.home ? [homeIcon(x.kind), el('b', '', x.name)] : x.dev ? [icon(null, 'intr'), el('b', '', x.name)] : x.focus ? [icon(x.focus), el('b', '', app(x.focus).name)] : [];
  return [h, add(el('div', 'exwhat'), ...what, add(el('span'), jump, `, ${dur(x.to - x.from)}`), n ? el('span', 'exlag', n + (n > 1 ? ' lag moments' : ' lag moment')) : null)];
}
function exForm(x) {
  const p = $('#claude'), c = S.claude || {}, b = el('div', 'exbody'), q = el('textarea'); q.value = x.q; q.rows = 3; q.maxLength = 600; q.id = 'exq'; q.oninput = () => { x.q = q.value; x.typed = true; };
  const lab = el('label', '', 'Your question'); lab.htmlFor = 'exq'; const chips = el('div', 'chips'); for (const s of QS) { const k = btn('', s, () => { q.value = x.q = s; q.focus(); }); chips.append(k); }
  const sites = el('input'); sites.type = 'checkbox'; sites.checked = x.sites; sites.onchange = () => { x.sites = sites.checked; store('sites', x.sites); if (see.open) fill(); };
  const see = el('details', 'exsee'), pre = el('pre', 'sel', 'Reading the recording.'); add(see, el('summary', '', 'See exactly what Claude gets'), pre);
  const fill = async () => { pre.textContent = 'Reading the recording.'; try { const v = await api('/api/brief?' + exQuery(x)); if (ex === x) { pre.textContent = v.text; x.cost = v.cost; } } catch (e) { pre.textContent = e.message; } }; see.ontoggle = () => { if (see.open) fill(); };
  const go1 = btn('solid', c.key ? 'Ask Claude' : 'Open in Claude', () => { if (!x.q.trim()) { toast('Type a question first'); return q.focus(); } c.key ? exAsk(x, false) : exHand(x, go1); }), row = add(el('div', 'exgo'), go1);
  if (c.key) row.append(btn('ghost', 'Open in the Claude app', e => exHand(x, e.target))); else row.append(btn('ghost', 'Copy instead', () => exCopy(x)));
  add(b, lab, q, chips, add(el('label', 'exsites'), sites, el('span', '', 'Include which websites and services were used')), see, row, x.home ? el('p', 'fine', 'Devices are described by kind and maker, never by name. Phones and laptops are only counted.') : null,
    el('p', 'fine', c.key ? 'Goes to Anthropic with your key when you press Ask. Costs a few cents or less.' : c.app === false ? 'The Claude app doesn’t seem to be installed here. Copy the recording and paste it into claude.ai instead.' : 'Opens the Claude app with your question and the recording attached. Nothing is sent until you press send there.'),
    el('p', 'fine', 'Your user name, the PC’s name and network addresses are taken out first.'));
  if (!c.key) b.append(add(el('p', 'fine'), 'Rather have the answer appear here? ', link('Add an API key', () => { closeExplain(); S.toClaude = true; go('settings', 'claude'); })));
  p.replaceChildren(...exHead(x), b); q.focus({ preventScroll: true }); q.select();
}
async function exCopy(x) { try { const v = await api('/api/claude/text', { ask: exBody(x) }); copy(v.text, 'Copied. Paste it into any Claude chat.'); } catch (e) { toast(e.message); } }
let leave = u => { location.href = u; }; // hands the link to Windows, the page stays
async function exHand(x, b) {
  b.disabled = true;
  try {
    const v = await api('/api/claude/hand', { ask: exBody(x) }); leave(v.link); if (ex !== x) return; const d = el('div', 'exbody');
    add(d, el('h3', '', 'Claude is opening'), el('p', '', 'If a box asks to open Claude, allow it. Your question is filled in and the recording is attached. Read it over, then press send there.'), el('p', 'fine', 'Nothing opened, or the file is missing? Copy the recording and paste it into any Claude chat.'), add(el('div', 'exgo'), btn('ghost', 'Copy the recording', () => exCopy(x)), btn('ghost', 'Try again', () => exForm(x))));
    $('#claude').replaceChildren(...exHead(x), d);
  } catch (e) { toast(e.message); } b.disabled = false;
}

// the answer, with every time in it a link back to the timeline
function exTime(x, h, m, s) {
  const out = []; for (const d = new Date(x.from); d.getTime() < x.to + 864e5; d.setDate(d.getDate() + 1)) { const t = new Date(d); t.setHours(h, m, s || 0, 0); if (t >= x.from - 9e5 && t <= x.to + 3e5) out.push(t.getTime()); if (out.length > 1) return null; } return out[0] ?? null;
}
function inline(x, box, s) {
  const re = /\*\*(.+?)\*\*|`([^`]+)`|\b([01]?\d|2[0-3]):([0-5]\d)(?::([0-5]\d))?\b/g; let at = 0, m;
  while ((m = re.exec(s))) {
    if (m.index > at) box.append(s.slice(at, m.index)); at = re.lastIndex;
    if (m[1] != null) inline(x, box.appendChild(el('b')), m[1]); else if (m[2] != null) box.append(el('code', '', m[2]));
    else { const t = exTime(x, +m[3], +m[4], +(m[5] || 0)); if (t == null) box.append(m[0]); else { const b = link(m[0], async () => { if (S.page !== 'board') go('board'); if (S.look !== 'lanes') setLook('lanes'); if (t < S.view[0] || t > S.view[1] || S.live) goTo(t - 6e4, t + 6e4); pin(t); }); b.title = 'Rewind to this moment'; box.append(b); } }
  }
  if (at < s.length) box.append(s.slice(at));
}
function prose(x, text) {
  const d = el('div', 'answer sel'); let ul = null;
  for (const raw of text.split('\n')) {
    const l = raw.trim(); if (!l) { ul = null; continue; } let m;
    if ((m = /^(?:[-*•]|\d+[.)])\s+(.*)/.exec(l))) { const tag = /^\d/.test(l) ? 'ol' : 'ul'; if (!ul || ul.localName !== tag) d.append(ul = el(tag)); inline(x, ul.appendChild(el('li')), m[1]); }
    else if ((m = /^#+\s+(.*)/.exec(l))) { ul = null; inline(x, d.appendChild(el('h3')), m[1]); } else { ul = null; inline(x, d.appendChild(el('p')), l); }
  } return d;
}
const cents = v => v < .005 ? 'under 1 cent' : v < 1 ? Math.round(v * 100) + (Math.round(v * 100) === 1 ? ' cent' : ' cents') : '$' + v.toFixed(2);
function exThread(x) {
  const p = $('#claude'), b = el('div', 'exbody'), t = x.thread;
  for (const q of t.turns) b.append(el('p', 'asked sel', q.q), prose(x, q.a)); exFollow(x, b, `Answered ${when(t.t)}. ${cap(cents(t.cost))} so far.`); p.replaceChildren(...exHead(x), b); b.scrollTop = 0;
}
function exFollow(x, b, note) {
  const f = el('form', 'follow'), i = el('input'); i.type = 'text'; i.placeholder = 'Ask a follow-up'; i.maxLength = 600; i.setAttribute('aria-label', 'Ask a follow-up'); const s = el('button', 'ghost', 'Ask'); add(f, i, s);
  f.onsubmit = e => { e.preventDefault(); if (!i.value.trim()) return i.focus(); x.q = i.value.trim(); exAsk(x, true); };
  if (S.claude && S.claude.key) b.append(f); b.append(add(el('p', 'fine'), note + ' ', link('Copy', () => copy(x.thread.turns.map(q => q.q + '\n\n' + q.a).join('\n\n'), 'Answer copied')), ' ', link('Start over', () => { x.thread = null; x.typed = true; x.q = QS[0]; exForm(x); })));
}
async function exAsk(x, more) {
  const p = $('#claude'), b = el('div', 'exbody'), live = el('div', 'answer'), old = more && x.thread ? x.thread.turns : []; x.busy = true; x.stop = new AbortController();
  for (const q of old) b.append(el('p', 'asked sel', q.q), prose(x, q.a)); const asked = el('p', 'asked sel', x.q), wait = el('p', 'fine', 'Reading the recording.'), stop = btn('ghost', 'Stop', () => x.stop.abort()); add(b, asked, live, wait, stop); p.replaceChildren(...exHead(x), b); asked.scrollIntoView({ block: 'start' });
  let text = '', end = null, err = null, q = 0; const show = () => { q = 0; const n = prose(x, text); live.replaceChildren(...n.childNodes); };
  try {
    const r = await fetch('/api/claude/ask', { method: 'POST', headers: { 'X-LookyLook': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ ask: exBody(x), more }), signal: x.stop.signal }); if (!r.ok) throw new Error((await r.text()).trim());
    const rd = r.body.getReader(), dec = new TextDecoder(); let buf = '';
    for (; ;) { const { done, value } = await rd.read(); if (done) break; buf += dec.decode(value, { stream: true }); let i; while ((i = buf.indexOf('\n')) >= 0) { const l = buf.slice(0, i); buf = buf.slice(i + 1); if (!l.trim()) continue; const m = JSON.parse(l); if (m.t) { text += m.t; wait.textContent = 'Answering.'; if (!q) q = setTimeout(show, 90); } if (m.err) err = m.err; if (m.done) end = m; } }
  } catch (e) { err = x.stop.signal.aborted ? 'Stopped.' : e.message || 'The answer was cut off.'; }
  clearTimeout(q); show(); x.busy = false; x.stop = null; if (ex !== x) return; wait.remove(); stop.remove();
  if (!end) { add(b, el('p', 'exerr', err || 'The answer was cut off.'), add(el('div', 'exgo'), btn('solid', 'Try again', () => exAsk(x, more)), btn('ghost', 'Change the question', () => { x.typed = true; exForm(x); }))); return; }
  x.thread = { turns: [...old, { q: x.q, a: text }], t: Date.now(), cost: end.total }; exFollow(x, b, `${end.model}, ${cents(end.cost)}.${end.cut ? ' The answer hit its length limit.' : ''}`);
}

// ---------- the buttons on a selection ----------
function lagButton(a, b) { const l = lagIn(a, b); if (!l.length) return []; const k = btn('solid', l.length > 1 ? `Why ${l.length} lag moments?` : 'Why the orange?', () => l.length > 1 ? whyMenu(l, k) : openIncident(l[0].id)); return [k]; }
function pill() {
  const p = $('#pill'), on = S.sel && !S.dragged && S.look === 'lanes'; p.hidden = !on; if (!on) return; const [a, b] = S.sel; if (b < S.view[0] || a > S.view[1]) { p.hidden = true; return; }
  if (p.dataset.k !== a + '-' + b) { p.dataset.k = a + '-' + b; p.replaceChildren(el('b', '', dur(b - a)), btn('solid', 'Explain with Claude', () => explain({ from: S.sel[0], to: S.sel[1] })), ...lagButton(a, b), btn('ghost', 'Zoom', zoomSel), btn('ghost', 'Clear', () => goLive())); }
  const w = p.offsetWidth, x = (Math.max(0, X(a)) + Math.min(W, X(b))) / 2; p.style.left = Math.max(4, Math.min(W - w - 4, x - w / 2)) + 'px';
}
$('#pill').addEventListener('pointerdown', e => e.stopPropagation()); $('#pill').addEventListener('pointerup', e => e.stopPropagation());
