'use strict';
// ---------- browser extensions: who sends what, and where to ----------
// Without the add-on this is what Firefox's own files allow, and says "probably".
// With it, Firefox names the sender of each request.
S.ext = null; S.extOpen = new Set();
const extOn = () => S.page === 'network' && S.netview === 'extensions';
const REACH = { every: 'Can read every site', some: 'Can read some sites', none: 'Reads no sites' };
const extHot = e => (e.rows || []).filter(r => r.sev > 1 && !r.known);
const extSent = e => (e.rows || []).reduce((n, r) => n + r.up, 0);
const extSev = e => Math.max(0, ...extHot(e).map(r => r.sev));
const extDo = (what, id, on, said) => api('/api/browser', { what, id, on }).then(v => { S.ext = v; if (extOn()) extDraw(); if (said) toast(said); }).catch(e => toast(e.message));
const addonHelp = 'https://github.com/kaloboli/lookylook/blob/main/docs/manual.md#browser-extensions';

let extT = 0, extSig = '';
async function extPage() {
  clearTimeout(extT); extSig = ''; if (S.ext) extDraw(); else frame('Network', 'Reading your extensions.', true);
  const tick = async () => {
    if (!extOn()) return;
    try { if (!document.hidden) { S.ext = await api('/api/browser'); if (extOn() && !String(getSelection())) extDraw(); } } catch (e) { if (!S.ext) { frame('Network', e.message, true); return; } }
    if (extOn()) { clearTimeout(extT); extT = setTimeout(tick, 5000); }
  }; tick();
}

function extWhat(e, v) { // the one line that matters about an extension
  const hot = extHot(e), g = (e.guess || [])[0];
  if (hot.length) return [cap(hot[0].title), hot.length > 1 ? `And ${hot.length - 1} more` : ''];
  if ((e.rows || []).length) return [e.rows.some(r => r.known) ? 'You know this one' : 'Looks normal', `${e.rows.length} ${e.rows.length > 1 ? 'destinations' : 'destination'}`];
  if (v.addon.state === 'on') return [e.on ? 'Sent nothing so far' : 'Turned off', ''];
  if (g) return [`Probably talks to ${g.to}`, `Firefox sent ${bytes(g.o)} there in the last 24 hours`];
  if (!e.on) return ['Turned off', ''];
  return [v.private ? 'Can’t tell' : e.many ? 'Can’t tell' : e.shut ? 'Can’t tell' : 'Nothing seen', v.private ? 'Firefox keeps the names of sites to itself' : e.many ? 'Its code names too many addresses' : e.shut ? 'Its file couldn’t be read' : 'Firefox didn’t talk to an address that only its code names'];
}
function extMenu(e) {
  const open = S.extOpen.has(e.id);
  return { title: { icon: thing('intr'), text: e.name, sub: e.ver ? 'Version ' + e.ver : '' }, items: [{ t: open ? 'Fold away' : 'Show details', fn: () => extFold(e) }, { t: 'Search the web for it', fn: () => web(`"${e.name}" Firefox extension privacy`) }, { t: 'Copy what it sends', off: (e.rows || e.guess || []).length ? '' : 'Nothing seen', fn: () => copy([e.name, ...(e.rows || []).map(r => `${r.to}: ${bytes(r.up)} sent, ${r.n} requests${r.title ? ', ' + r.title : ''}`), ...(e.rows ? [] : (e.guess || []).map(g => `${g.to}: probably, ${bytes(g.o)} sent`))].join('\n'), 'Copied') }] };
}
function extFold(e) { S.extOpen.has(e.id) ? S.extOpen.delete(e.id) : S.extOpen.add(e.id); extDraw(); }
function extRow(e, v, most, out) {
  const open = S.extOpen.has(e.id), s = extSev(e), n = extSent(e), g = (e.guess || []).reduce((a, x) => a + x.o, 0), [a, b] = extWhat(e, v), r = el('button', 'row xt');
  add(r, s ? sevIcon(s) : sevIcon(0), add(el('span', 't'), el('b', '', e.name), el('small', '', REACH[e.reach] || 'Not installed for good')), add(el('span', 't'), el('b', '', a), b ? el('small', '', b) : null), amount(n ? bytes(n) : g ? 'up to ' + bytes(g) : '', Math.max(n, g) / most, 'n', 'w'), chev(open));
  r.setAttribute('aria-expanded', String(open)); r.dataset.key = e.id; r.onclick = () => extFold(e); out.push(ctx(r, () => extMenu(e))); if (!open) return;
  const d = el('div', 'open xopen');
  for (const x of (e.rows || []).slice().sort((p, q) => (q.sev - p.sev) || q.up - p.up)) {
    const hot = x.sev > 1, k = x.x + ' ' + x.to, live = x.live ? `, ${x.live} live ${x.live > 1 ? 'connections' : 'connection'} it can’t measure` : '';
    d.append(add(el('div', 'xto'), add(el('span', 't'), el('b', '', x.to), hot ? el('p', '', cap(x.title) + '. ' + x.why) : null, el('small', '', `${x.n} ${x.n > 1 ? 'requests' : 'request'} since ${when(x.first)}, the last ${when(x.last)}${live}`)), el('span', 'w', x.up ? bytes(x.up) + ' sent' : 'Only fetches'),
      hot ? btn('ghost', x.known ? 'Warn me again' : 'I know this', () => extDo('known', k, !x.known, x.known ? 'Back on the list' : 'Marked as known. It won’t be raised again.')) : null));
  }
  if (!e.rows) for (const x of (e.guess || [])) d.append(add(el('div', 'xto'), add(el('span', 't'), el('b', '', x.to), el('small', '', 'Only its code names this address. If you opened that site yourself, that counts too.')), el('span', 'w', `↓ ${bytes(x.i)}`), el('span', 'w', `↑ ${bytes(x.o)}`)));
  if (!(e.rows || []).length && !(e.guess || []).length) d.append(el('p', '', b || a));
  out.push(d);
}
function addonBox(v) {
  const a = v.addon, box = el('div', 'box xadd');
  if (a.state === 'waiting') return add(box, add(el('div'), el('h2', '', 'Is this your Firefox?'), el('p', '', `The add-on wants to connect. It should show the code ${a.code}.`)), btn('solid', 'Allow', () => extDo('allow', a.code, true, 'Connected')));
  if (a.state === 'none') return add(box, add(el('div'), el('h2', '', 'Know for sure who sends what'), el('p', '', 'From outside, Firefox is one program, so this page can only work out who probably sent something. LookyLook’s add-on for Firefox names the extension behind each request. It never reads contents and tells only this PC.')), btn('solid', 'Get the add-on', () => window.open(addonHelp, '_blank', 'noopener')));
  return null;
}
function extDraw() {
  const v = S.ext; if (!v || !extOn()) return; const sig = JSON.stringify([v, [...S.extOpen]]); if (sig === extSig) return; extSig = sig;
  const pg = $('#page'), top = pg.scrollTop, at = document.activeElement && pg.contains(document.activeElement) && document.activeElement.dataset, key = at && at.key, col = at && at.col;
  const l = v.exts, hot = l.filter(e => extSev(e)), sure = v.addon.state === 'on', all = l.filter(e => e.on && e.reach === 'every').length;
  const say = !v.found && !l.length ? 'Firefox isn’t on this PC, or it hasn’t been opened yet.' : hot.length ? (hot.length > 1 ? `${hot.length} extensions stand out.` : `${hot[0].name} ${extHot(hot[0])[0].title}.`) : sure ? 'No extension stands out.' : `${all} of your ${l.length} extensions can read every site you open.`;
  const f = frame('Network', say, true), bar = add(el('div', 'bar'), netSeg('extensions')); f.append(bar);
  if (v.addon.state === 'on' || v.addon.state === 'off') bar.append(el('span', 'fine2', sure ? 'The Firefox add-on is connected' : `The add-on last reported ${v.addon.seen ? when(v.addon.seen) : 'nothing yet'}. Is Firefox open?`), btn('ghost end', 'Disconnect', () => extDo('forget', '', false, 'Disconnected. What it reported is gone.')));
  const ab = v.found || l.length || v.addon.state === 'waiting' ? addonBox(v) : null; if (ab) f.append(ab);
  const box = el('div', 'box'), most = Math.max(1, ...l.map(e => Math.max(extSent(e), (e.guess || []).reduce((n, g) => n + g.o, 0))));
  const cols = [{ k: 'name', t: 'Extension', kind: 'text', of: e => e.name }, { k: 'what', t: 'What it does with your browsing', kind: 'state', of: e => extSev(e) }, { k: 'sent', t: 'Sent', kind: 'num', cls: 'r', of: e => extSent(e) || null }], out = [sortHead('extensions', cols, 'row xt hd', () => { extSig = ''; extDraw(); })];
  const sets = sortOf('extensions') ? [['', sorted('extensions', cols, l)]] : [['Stands out', hot], [hot.length ? 'The rest' : '', l.filter(e => e.on && !extSev(e))], ['Turned off', l.filter(e => !e.on && !extSev(e))]];
  for (const [t, g] of sets) { if (!g.length) continue; if (t) out.push(add(el('div', 'hgrp'), t, el('small', '', String(g.length)))); g.forEach(e => extRow(e, v, most, out)); }
  if (!l.length) out.push(el('p', 'empty', 'No extensions found.'));
  add(f, add(box, ...out), el('p', 'fine hfoot', 'What was in the data can’t be seen, only who sent it, where to, when and how much. ' + (sure ? 'A script that an extension puts in a page can look like the page itself. ' : '') + 'Only Firefox is read for now.'));
  pg.scrollTop = top; const b = key ? pg.querySelector(`[data-key="${CSS.escape(key)}"]`) : col ? pg.querySelector(`[data-col="${col}"]`) : null; b && b.focus({ preventScroll: true });
}
