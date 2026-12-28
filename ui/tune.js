'use strict';
// ---------- tuning: what's worth changing, and what it really did ----------
S.tune = null; S.tuneOpen = new Set(); S.tuneOwn = false; S.tuneFine = false;
const RISK = { 1: ['Low', 'lo'], 2: ['Medium', 'med'] }, KINDS = { yours: 'measured on this PC', tests: 'from tests by others', sure: 'follows from the numbers', none: '' };
const tuning = () => S.page === 'tuning';
const amt = (u, v) => u === 'fps' ? (v >= 10 ? Math.round(v) : v.toFixed(1)) + ' fps' : u === 'ms' ? ms(v) : u === 'W' ? watt(v) : v >= 10 ? Math.round(v) + '' : v.toFixed(1).replace('.0', '');
const share = v => (Math.abs(v) >= 10 ? Math.round(Math.abs(v)) : Math.abs(v).toFixed(1).replace('.0', '')) + '%';
const good = (r, pct) => r.up ? pct > 0 : pct < 0;
const inWords = (r, pct) => Math.abs(pct) < .05 ? 'no change' : pct > 900 ? 'far ' + (good(r, pct) ? 'better' : 'worse') : share(pct) + (good(r, pct) ? ' better' : ' worse');
const asked = (what, id, x, said) => api('/api/tune', { what, id, ...x }).then(v => { S.tune = v; tuneDraw(); if (said) toast(said); return v; }).catch(e => { toast(e.message); });
const howLong = m => m < 60 ? m + ' min' : (m / 60).toFixed(m < 600 ? 1 : 0).replace('.0', '') + ' h';

// What the numbers say, in one word and one line. Nothing is called better
// before it's more than the usual ups and downs.
function verdictOf(t) {
  const r = (t.results || [])[0], g = t.game ? app(t.game).name : '';
  if (t.wait === 'restart') return ['wait', 'Waiting for a restart', 'The change works from the next start of Windows. Measuring begins then.'];
  if (t.wait === 'do') return ['wait', 'Waiting for you', 'LookyLook sees it by itself once it’s done, and starts measuring from that moment.'];
  if (!r || r.say === 'none') return ['wait', 'Nothing to compare with yet', r && r.game ? 'There’s no game on record from before the change.' : 'There’s nothing on record from before the change.'];
  const nums = r.minsB ? `${r.name}: ${amt(r.unit, r.a)} before, ${amt(r.unit, r.b)} since.` : `${r.name}: ${amt(r.unit, r.a)} before.`;
  const after = (S.tune.trials || []).some(o => o.id !== t.id && o.at && o.at === t.from) ? ' between your previous change and this one' : ' on record from before';
  if (r.say === 'early' && t.end) return ['early', 'Not measured long enough', nums];
  if (r.say === 'early') { const few = r.minsA < r.need; return ['early', 'Too early to say', `${nums} ${few ? `Only ${howLong(r.minsA)}${after}, and ${howLong(r.need)} is the least to go by.` : `${howLong(r.minsB)} of ${howLong(r.need)} ${r.game ? 'of play in ' + (g || 'the same game') : r.key === 'busy' ? 'with a busy line' : ''}`.trim() + '.'}`.trim(), few ? r.minsA / r.need : r.minsB / r.need]; }
  const [lo, hi] = [r.lo, r.hi], span = good(r, lo) === good(r, hi) ? `between ${share(Math.abs(lo) < Math.abs(hi) ? lo : hi)} and ${hi > 900 || lo > 900 ? 'far more' : share(Math.abs(lo) < Math.abs(hi) ? hi : lo)}` : `anywhere from ${inWords(r, good(r, lo) ? hi : lo)} to ${inWords(r, good(r, lo) ? lo : hi)}`;
  if (r.say === 'better' || r.say === 'worse') return [r.say, cap(inWords(r, r.pct)), `${nums} That’s more than the usual ups and downs. The real difference lies ${span}.`];
  if (r.say === 'same') return ['same', 'No real difference', `${nums} If there is one, it’s too small to notice.`];
  return ['unclear', 'Can’t tell yet', `${nums} The usual ups and downs are bigger than the difference: it could be ${span}. ${t.end ? '' : 'More time narrows it down.'}`.trim()];
}
const lineBusy = t => (t.ni || 0) + (t.no || 0) > ((S.tune || {}).busyAt || 1.5e6);
const liveOf = (k, t) => !t ? null : { fps: t.fp, slow: t.fx, quiet: inet(t) > 0 && !lineBusy(t) ? inet(t) : null, busy: inet(t) > 0 && lineBusy(t) ? inet(t) : null, router: t.pg > 0 ? t.pg : null, disk: t.dl, driver: t.dm, watts: (t.cw || 0) + (t.gw || 0) }[k] || null;

// ---------- before and after, side by side ----------
function abChart(c, r, t) {
  const f = fit(c); if (!f) return; const g = f.g, a = r.before || [], b = r.after || [], live = t.end ? null : liveOf(r.key, S.last), all = [...a, ...b, ...(live ? [live] : [])], top = 22, h = f.h - 24; if (!all.length) return;
  let lo = Math.min(...all, r.band[0] || Infinity), hi = Math.max(...all, r.band[1]); if (r.unit === 'h') lo = 0; const pad = (hi - lo || hi || 1) * .12; lo = r.unit === 'h' ? 0 : Math.max(0, lo - pad); hi += pad;
  const na = Math.max(a.length, 1), nb = Math.max(b.length, 1), cut = Math.round(f.w * Math.min(.62, Math.max(.4, na / (na + nb)))), y = v => top + (h - top) * (1 - (v - lo) / (hi - lo)), xa = i => 10 + (cut - 22) * (a.length > 1 ? i / (a.length - 1) : 1), xb = i => cut + 12 + (f.w - cut - 74) * (b.length > 1 ? i / (b.length - 1) : 0);
  const v = verdictOf(t)[0], ink = css(v === 'better' ? '--ok' : v === 'worse' ? '--bad' : '--s1');
  if (r.band[1]) { g.fillStyle = css('--sel'); g.fillRect(0, y(r.band[1]), f.w, Math.max(2, y(r.band[0]) - y(r.band[1]))); g.fillStyle = css('--ink3'); g.textAlign = 'left'; g.textBaseline = 'bottom'; g.fillText('usual before', 6, y(r.band[1]) - 2); }
  const line = (l, x, col, w) => { g.strokeStyle = col; g.lineWidth = w; g.lineJoin = 'round'; g.beginPath(); l.forEach((p, i) => i ? g.lineTo(x(i), y(p)) : g.moveTo(x(i), y(p))); g.stroke(); g.fillStyle = col; if (l.length < 40) for (let i = 0; i < l.length; i++) { g.beginPath(); g.arc(x(i), y(l[i]), 2.2, 0, 7); g.fill(); } };
  line(a, xa, css('--ink3'), 1.5); line(b, xb, ink, 2);
  g.setLineDash([5, 4]); g.lineWidth = 1.5; if (r.a) { g.strokeStyle = css('--ink2'); g.beginPath(); g.moveTo(0, y(r.a)); g.lineTo(f.w, y(r.a)); g.stroke(); } g.setLineDash([]);
  g.strokeStyle = css('--ink2'); g.lineWidth = 1; g.beginPath(); g.moveTo(cut + .5, 0); g.lineTo(cut + .5, h); g.stroke();
  g.font = face(12, 700); g.textBaseline = 'top'; g.fillStyle = css('--ink'); g.textAlign = 'right'; g.fillText('Before', cut - 8, 1); g.textAlign = 'left'; g.fillText('Since', cut + 8, 1); g.font = face(11);
  g.fillStyle = css('--ink3'); g.textAlign = 'right'; g.fillText(howLong(r.minsA), cut - 58 * (+css('--fs') || 1), 2); g.textAlign = 'left'; g.fillText(howLong(r.minsB), cut + 50 * (+css('--fs') || 1), 2);
  g.textBaseline = 'middle'; if (live != null) { const ly = y(live); g.fillStyle = ink; g.beginPath(); g.arc(f.w - 52, ly, 4.5, 0, 7); g.fill(); g.strokeStyle = ink; g.globalAlpha = .4; g.beginPath(); g.arc(f.w - 52, ly, 8, 0, 7); g.stroke(); g.globalAlpha = 1; g.fillStyle = css('--ink'); g.fillText(amt(r.unit, live), f.w - 41, ly); }
  g.fillStyle = css('--ink3'); g.textBaseline = 'alphabetic'; g.fillText('earlier', 6, f.h - 5); g.textAlign = 'right'; g.fillText(t.end ? when(t.end) : 'now', f.w - 4, f.h - 5); g.textAlign = 'center'; g.fillText(when(t.at), Math.max(40, Math.min(f.w - 60, cut)), f.h - 5);
}
function trialMenu(t) {
  return { title: { icon: thing(t.icon), text: t.t, sub: t.at ? 'since ' + when(t.at) : 'waiting' }, items: [t.end ? null : { t: 'Keep it', fn: () => asked('keep', t.id, {}, 'Kept. The result stays under Measured before.') }, t.end ? null : { t: t.prev ? 'Undo it' : 'I undid it', fn: () => undoTrial(t) }, SEP, { t: 'Ask Claude about the result', off: t.at ? '' : 'Nothing was measured yet', fn: () => explain(trialAsk(t)) }, { t: 'Rewind to the moment of the change', off: t.at && t.at > Date.now() - 7 * 864e5 ? '' : 'That’s no longer on record', fn: () => { go('board'); goTo(t.at - 15e4, t.at + 15e4); pin(t.at); } }, SEP, { t: t.end ? 'Remove it from the list' : 'Stop measuring, and forget it', fn: () => asked('forget', t.id) }] };
}
function undoTrial(t) { asked('undo', t.id, {}, t.prev ? (/^(sched|trim)$/.test(t.item) ? 'Put back. It takes effect at the next restart.' : 'Put back as it was') : 'Noted. Measuring has stopped.'); }
const trialAsk = t => { const r = (t.results || [])[0] || {}, last = S.last ? S.last.t : Date.now(); return { from: last - 15 * 60e3, to: last, q: `I made this change on ${when(t.at)}: “${short(t.t, 90)}”. ${r.name || ''}: ${r.a ? amt(r.unit, r.a) : '?'} before, ${r.b ? amt(r.unit, r.b) : '?'} since (${verdictOf(t)[1].toLowerCase()}). What does that tell me, and should I keep it?`.slice(0, 590) }; };

function trialBox(t) {
  const [k, word, line, part] = verdictOf(t), r = (t.results || [])[0], b = el('article', 'box trial ' + k), h = el('div', 'trh'), by = { lookylook: 'LookyLook changed it', you: 'You changed it', seen: 'LookyLook noticed it' }[t.by];
  add(h, thing(t.icon), add(el('span', 't'), el('h3', '', t.t), el('small', '', t.at ? `${by}, ${when(t.at)}` : `${t.by === 'lookylook' ? by : 'Planned'}, ${when(t.made)}`)));
  if (t.wait === 'do') h.append(btn('ghost', 'It’s done', () => asked('done', t.id, {}, 'Measuring from now on')));
  if (t.at) h.append(btn('ghost', 'Keep it', () => asked('keep', t.id, {}, 'Kept. The result stays under Measured before.'))); h.append(btn('ghost', t.prev ? 'Undo it' : t.at ? 'I undid it' : 'Never mind', () => t.at || t.prev ? undoTrial(t) : asked('forget', t.id))); b.append(h);
  // Until there's something to tell it's one line, so it doesn't push the suggestions off the screen.
  const early = /early|wait/.test(k), fk = 'trial-' + t.id; if (early) { const f = btn('trfold', '', () => { S.tuneOpen.has(fk) ? S.tuneOpen.delete(fk) : S.tuneOpen.add(fk); tuneDraw(); }), on = S.tuneOpen.has(fk); f.setAttribute('aria-expanded', String(on)); f.setAttribute('aria-label', on ? 'Fold away' : 'Show the numbers so far'); f.title = f.getAttribute('aria-label'); f.dataset.tid = fk; f.append(chev(on)); h.append(f); if (!on) { h.classList.add('slim'); h.children[1].after(add(el('span', 'trsay'), el('b', '', word), part != null ? add(el('span', 'hprog'), Object.assign(el('i'), { style: `width:${Math.min(100, part * 100)}%` })) : el('small', '', line))); if (part != null) h.children[2].title = line; return ctx(b, () => trialMenu(t)); } }
  const body = el('div', 'trb'), l = el('div', 'trv'); add(l, el('strong', '', word), el('p', '', line)); if (part != null) { const p = el('div', 'hprog'), i = el('i'); i.style.width = Math.min(100, part * 100) + '%'; l.append(add(p, i)); }
  if ((t.mixed || []).length) l.append(add(el('p', 'mix'), sevIcon(2), `You also changed “${t.mixed[0]}” in this time${t.mixed.length > 1 ? `, and ${t.mixed.length - 1} more` : ''}. What each of them did can’t be told apart.`)); body.append(l);
  if (r && r.say !== 'none' && (r.before || []).length) { const c = el('canvas', 'ab'); c.setAttribute('role', 'img'); c.setAttribute('aria-label', `${r.name}, before and since the change`); c.paint = () => abChart(c, r, t); body.append(add(el('div', 'trc'), el('small', '', r.name + (r.game && t.game ? ', ' + app(t.game).name : '')), c)); requestAnimationFrame(c.paint); }
  b.append(body);
  const rest = (t.results || []).filter(x => x.minsA && x.minsB || x === r).slice(0, 7);
  const shut = S.tuneOpen.has('nums-' + t.id) === !/early|wait/.test(k); // told only when there's something to tell
  if (t.at && rest.length > 1 && shut) { const l = link(`Show all ${rest.length} numbers`, () => { flipNums(t); }); l.classList.add('abmore'); b.append(l); }
  else if (t.at && rest.length > 1) {
    const tab = el('div', 'abt'), hd = el('div', 'row abr hd'); add(hd, add(el('span'), 'Everything measured. ', link('Show less', () => flipNums(t))), el('span', 'r', 'Before'), el('span', 'r', 'Since'), el('span', 'r', 'This second'), el('span', '', 'Difference')); tab.append(hd);
    for (const x of rest) { const w = { better: 'Better', worse: 'Worse', same: 'No real difference', unclear: 'Can’t tell yet', early: 'Too early', none: 'Nothing before' }[x.say], row = el('div', 'row abr ' + x.say), v = liveOf(x.key, S.last), now = el('span', 'w', v == null ? '–' : amt(x.unit, v)); now.dataset.live = x.key; now.dataset.unit = x.unit; add(row, el('span', '', x.name), el('span', 'w', amt(x.unit, x.a)), el('span', 'w', x.minsB ? amt(x.unit, x.b) : '–'), now, add(el('span', 'dif'), el('i'), /better|worse/.test(x.say) ? cap(inWords(x, x.pct)) : w)); tab.append(row); }
    b.append(tab);
  }
  return ctx(b, () => trialMenu(t));
}

const flipNums = t => { const k = 'nums-' + t.id; S.tuneOpen.has(k) ? S.tuneOpen.delete(k) : S.tuneOpen.add(k); tuneDraw(); };

const theApp = w => /^(BIOS|NVIDIA app|Windows power plan|Wi-Fi driver|Network driver|Router page|SSD’s)/.test(w) ? 'the ' + ({ 'Router page': 'router’s own page', 'Wi-Fi driver': 'Wi-Fi card’s settings', 'Network driver': 'network card’s settings', 'Windows power plan': 'Windows power plan' }[w] || w) : w === 'The SSD\'s own app' ? 'the SSD’s own app' : w;
// ---------- one suggestion, opened ----------
function itemBox(i) {
  const o = el('div', 'hdet tdet'), left = el('div'), right = el('div'), acts = el('div', 'acts');
  add(left, el('h3', '', 'Why')); for (const w of i.why) left.append(el('p', 'fine2', w));
  const mt = ((S.tune || {}).metrics || []).find(m => m[0] === i.metric); if (mt && !i.call) left.append(el('p', 'fine2 tnby', 'Judged by: ' + mt[1].charAt(0).toLowerCase() + mt[1].slice(1) + ', before and after.'));
  const n = i.steps.length, ol = el(n > 1 ? 'ol' : 'p', n > 1 ? '' : 'fine2'); if (n > 1) for (const s of i.steps) ol.append(el('li', '', s)); else ol.textContent = i.steps[0]; add(left, el('h3', '', 'How to do it'), ol);
  add(right, el('h3', '', 'What could go wrong'), el('p', 'fine2', i.danger), el('h3', '', 'How to go back'), el('p', 'fine2', i.undo));
  if (i.src) { right.append(el('h3', '', 'Where this comes from')); for (const s of i.src) { const a = el('a', 'lnk', s.t); a.href = s.u; a.target = '_blank'; a.rel = 'noopener noreferrer'; right.append(add(el('p', 'fine2'), a)); } }
  if (i.trial) acts.append(el('span', 'fine2', 'You’re measuring this one now.'));
  else {
    if (i.can) { const b = btn('solid', 'Do it for me', () => { b.disabled = true; asked('switch', i.id).then(v => v && toast(i.restart ? 'Changed. It works from the next restart, and measuring starts then.' : 'Changed. Measuring starts now.', () => { const t = v.trials.find(t => t.item === i.id && !t.end); t && undoTrial(t); })); }); b.title = 'LookyLook remembers how it was, so you can undo it'; acts.append(b); }
    if (i.metric && !i.call) acts.append(btn(i.can ? 'ghost' : 'solid', i.sight ? 'I’ll do it myself' : 'It’s done, start measuring', () => asked('begin', i.id, {}, i.sight ? 'LookyLook watches for it, and measures from that moment' : 'Measuring from now on')));
  }
  if (i.open) acts.append(btn('ghost', i.open === 'devmgr' ? 'Open Device Manager' : 'Open that page in Windows', () => show('page', i.open)));
  acts.append(btn('ghost', 'Ask Claude about it', () => explain(itemAsk(i)))); if (!i.trial) acts.append(btn('ghost', i.hidden ? 'Put it back on the list' : 'Not for me', () => hideItem(i)));
  return add(o, add(el('div', 'hcols'), left, right), acts);
}
function hideItem(i) { const v = i.hidden ? 'show' : 'hide'; asked(v, i.id).then(() => v === 'hide' && toast('Taken off the list', () => asked('show', i.id))); }
const itemAsk = i => { const last = S.last ? S.last.t : Date.now(); return { from: last - 15 * 60e3, to: last, q: `LookyLook suggests: “${i.t}” (now: ${i.now}, could be: ${i.to}, expected: ${i.gain.text}). Is it worth it on this PC, what are the risks, and what should I know first?`.slice(0, 590) }; };
const riskTag = r => el('span', 'risk ' + RISK[r][1], RISK[r][0] + ' risk');
function itemMenu(i) { return { title: { icon: thing(i.icon), text: i.t, sub: RISK[i.risk][0] + ' risk' }, items: [{ t: S.tuneOpen.has(i.id) ? 'Fold away' : 'Show the details', fn: () => foldItem(i) }, { t: 'Open that page in Windows', off: i.open ? '' : 'It isn’t a Windows setting', fn: () => show('page', i.open) }, { t: 'Ask Claude about it', fn: () => explain(itemAsk(i)) }, SEP, { t: i.hidden ? 'Put it back on the list' : 'Not for me', fn: () => hideItem(i) }, { t: 'Copy it', fn: () => copy([i.t, `Now: ${i.now}. Could be: ${i.to}.`, 'Expected: ' + i.gain.text, ...i.why, ...i.steps.map((s, n) => `${n + 1}. ${s}`), 'Risk: ' + i.danger, 'Undo: ' + i.undo].join('\n')) }] }; }
function foldItem(i) { S.tuneOpen.has(i.id) ? S.tuneOpen.delete(i.id) : S.tuneOpen.add(i.id); tuneDraw(); }
function itemRow(i) {
  const open = S.tuneOpen.has(i.id), r = el('button', 'row tn' + (i.hidden ? ' hid' : '')); add(r, thing(i.icon), add(el('span', 't'), el('b', '', i.t), i.trial ? el('small', 'on', 'Being measured') : i.blind ? el('small', '', 'In ' + theApp(i.where)) : el('small', '', 'In ' + theApp(i.where) + (i.can ? ', LookyLook can do it for you' : ''))),
    el('span', 'nowto', i.now), el('span', 'nowto to', i.to), add(el('span', 't gain'), el('b', '', i.gain.text), KINDS[i.gain.kind] ? el('small', '', cap(KINDS[i.gain.kind])) : null), riskTag(i.risk), chev(open));
  r.setAttribute('aria-expanded', String(open)); r.dataset.tid = i.id; r.onclick = () => foldItem(i); return ctx(r, () => itemMenu(i));
}

// ---------- a part of the PC, and how it's set now ----------
function partHead(p) {
  const h = add(el('div', 'tnpart'), thing(p.icon), add(el('span', 't'), el('h3', '', p.name), p.say ? el('small', '', p.say) : null));
  if (p.air === 'ask') { const b = btn('ghost', 'Check the channels around you', () => { b.disabled = true; asked('air', '').then(v => { const r = v && v.parts.find(x => x.k === 'router'); r && !r.air && toast('Done. What it heard is next to the router'); }); }); b.title = 'Compares your channel with the networks nearby. Windows may ask you to allow Location, because nearby networks give away where you are. Nothing leaves this PC.'; h.append(b); }
  if (p.air === 'denied') h.append(add(el('span', 'tnair'), el('small', '', 'Windows hides nearby networks until Location is on for desktop apps.'), btn('ghost', 'Open that page', () => show('page', 'location'))));
  return h;
}

// ---------- the page ----------
let tuneT = 0, tuneSig = '';
async function tunePage() {
  clearTimeout(tuneT); tuneSig = ''; if (S.tune) tuneDraw(); else frame('Tuning', 'Looking at the settings of this PC.', true);
  const tick = async () => { if (!tuning()) return; try { if (!document.hidden) { const v = await api('/api/tune'); if (!tuning()) return; S.tune = v; tuneDraw('poll'); } } catch (e) { if (!S.tune) { frame('Tuning', e.message, true); return; } } clearTimeout(tuneT); tuneT = setTimeout(tick, 15000); }; tick();
}
function tuneLive(t) { // the readings of this second, against what was normal before
  for (const e of $$('#page [data-live]')) { const v = liveOf(e.dataset.live, t), s = v == null ? '–' : amt(e.dataset.unit, v); if (e.textContent !== s) e.textContent = s; } for (const c of $$('#page canvas.ab')) c.paint && c.paint();
}
function tuneDraw(how) {
  const v = S.tune; if (!v || !tuning()) return; const pg = $('#page'), a = document.activeElement, inside = a && pg.contains(a); if (how === 'poll' && (inside && /INPUT|SELECT/.test(a.tagName) || String(getSelection()))) return;
  const sig = JSON.stringify([v, [...S.tuneOpen], S.tuneOwn, S.tuneFine, S.tuneHid]); if (how === 'poll' && sig === tuneSig) return; tuneSig = sig; const top = pg.scrollTop, tid = inside && a.dataset.tid, colF = inside && a.dataset.col;
  const open = v.items.filter(i => !i.hidden && !i.call), run = v.trials.filter(t => !t.end), old = v.trials.filter(t => t.end), hid = v.items.filter(i => i.hidden), call = v.items.filter(i => i.call && !i.hidden), todo = open.filter(i => !i.trial);
  const say = v.why ? v.why : !v.items.length && !v.fine.length ? 'The settings couldn’t be read.' : (todo.length ? `${todo.length} ${todo.length > 1 ? 'things' : 'thing'} worth trying` : 'Nothing left that’s worth changing') + (run.length ? `, and ${run.length} being measured.` : '.');
  const w = frame('Tuning', say, true), bar = el('div', 'bar'), r = v.router, rn = [r.maker, (r.model || '').replace(r.maker || '\0', '').trim()].filter(Boolean).join(' ');
  add(bar, btn('ghost', 'I changed something else', () => { S.tuneOwn = !S.tuneOwn; tuneDraw(); }), el('span', 'fine2', v.back || (rn ? 'Your router: ' + rn + (r.known ? '' : '. Its menus aren’t known, so the steps are general') : 'Your router isn’t known yet')), link(S.tuneRouter ? 'Never mind' : rn ? 'Not right?' : 'Tell which one', () => { S.tuneRouter = !S.tuneRouter; tuneDraw(); })); w.append(bar);
  if (S.tuneRouter) w.append(routerForm(r)); if (S.tuneOwn) w.append(ownForm(v));
  for (const t of run.slice().sort((x, y) => /early|wait/.test(verdictOf(x)[0]) - /early|wait/.test(verdictOf(y)[0]))) w.append(trialBox(t));
  if (open.length) {
    const cols = [{ k: 'what', t: 'Setting', kind: 'text', of: i => i.t }, { t: 'Now' }, { t: 'Could be' }, { k: 'gain', t: 'What to expect', kind: 'num', of: i => i.gain.kind === 'none' ? null : i.gain.hi, tip: 'By the most it could do.' }, { k: 'risk', t: 'Risk', kind: 'num', of: i => i.risk }], b = el('div', 'box'); b.append(el('h2', '', 'Worth trying'), sortHead('tuning', cols, 'row tn hd', () => tuneDraw()));
    const put = i => { b.append(itemRow(i)); if (S.tuneOpen.has(i.id)) b.append(itemBox(i)); }, rows = sorted('tuning', cols, open.slice().sort((x, y) => !!x.trial - !!y.trial));
    if (sortOf('tuning')) rows.forEach(put); else for (const p of v.parts) { const l = rows.filter(i => i.part === p.k); if (l.length || p.air) { b.append(partHead(p)); l.forEach(put); } } b.append(el('p', 'fine', 'Change one thing at a time, and play or work as you normally do. Two changes at once can’t be told apart.')); w.append(b);
  }
  if (call.length) { const b = el('div', 'box'); b.append(add(el('h2'), 'Costs speed, but protects you'), el('p', 'fine capt', 'Not recommended. It’s here so you know what it costs.')); for (const i of call) { b.append(itemRow(i)); if (S.tuneOpen.has(i.id)) b.append(itemBox(i)); } w.append(b); }
  if (old.length) {
    const word = t => verdictOf(t)[1], cols = [{ k: 'what', t: 'Change', kind: 'text', of: t => t.t }, { k: 'res', t: 'What it did', kind: 'num', of: t => { const x = (t.results || [])[0]; return x && /better|worse|same/.test(x.say) ? (x.up ? 1 : -1) * x.pct : null; } }, { t: 'Then' }, { k: 'when', t: 'When', kind: 'time', cls: 'r', of: t => t.at || t.made }], b = el('div', 'box'); b.append(el('h2', '', 'Measured before'), sortHead('measured', cols, 'row od hd', () => tuneDraw()));
    for (const t of sorted('measured', cols, old)) { const k = 'old-' + t.id, on = S.tuneOpen.has(k), x = el('button', 'row od ' + verdictOf(t)[0]); add(x, thing(t.icon), add(el('span', 't'), el('b', '', t.t)), add(el('span', 'dif'), el('i'), word(t)), el('span', 'nowto', t.undone ? 'Undone' : 'Kept'), el('span', 'w', when(t.at || t.made)), chev(on)); x.setAttribute('aria-expanded', String(on)); x.dataset.tid = k; x.onclick = () => { on ? S.tuneOpen.delete(k) : S.tuneOpen.add(k); tuneDraw(); }; ctx(x, () => trialMenu(t)); b.append(x); if (on) b.append(add(el('div', 'tdet hdet'), el('p', 'fine2', verdictOf(t)[2]))); } w.append(b);
  }
  if (v.fine.length) { const b = el('div', 'box'), h = btn('row finer', '', () => { S.tuneFine = !S.tuneFine; tuneDraw(); }); add(h, okIcon(), add(el('span', 't'), el('b', '', `${v.fine.length} ${v.fine.length > 1 ? 'settings are' : 'setting is'} already right`)), chev(S.tuneFine)); h.setAttribute('aria-expanded', String(S.tuneFine)); h.dataset.tid = 'fine'; b.append(h); if (S.tuneFine) { const g = el('dl', 'facts finel'); for (const f of v.fine) add(g, el('dt', '', f.t), el('dd', '', f.say)); b.append(g); } w.append(b); }
  if (hid.length) { const p = el('p', 'fine hfoot'); add(p, `${hid.length} ${hid.length > 1 ? 'suggestions' : 'suggestion'} you didn’t want. `, link(S.tuneHid ? 'Hide' : 'Show', () => { S.tuneHid = !S.tuneHid; tuneDraw(); })); w.append(p); if (S.tuneHid) { const b = el('div', 'box'); for (const i of hid) { b.append(itemRow(i)); if (S.tuneOpen.has(i.id)) b.append(itemBox(i)); } w.append(b); } }
  pg.scrollTop = top; const back = tid ? pg.querySelector(`[data-tid="${CSS.escape(tid)}"]`) : colF ? pg.querySelector(`[data-col="${colF}"]`) : null; back && back.focus({ preventScroll: true });
}
function field(label, ctl, id) { const l = el('label', '', label); ctl.id = id; l.htmlFor = id; return add(el('div', 'fld'), l, ctl); }
function ownForm(v) {
  const b = el('div', 'box ownf'), what = el('input'), m = el('select'), at = el('input'), d = new Date(Date.now() - new Date().getTimezoneOffset() * 6e4), loc = t => new Date(t - new Date().getTimezoneOffset() * 6e4).toISOString().slice(0, 16);
  what.placeholder = 'New network cable'; what.maxLength = 80; at.type = 'datetime-local'; at.max = d.toISOString().slice(0, 16); at.value = at.max; if (v.oldest) at.min = loc(v.oldest);
  for (const [g, n] of [['play', 'In games'], ['net', 'On the network'], ['all', 'On the whole PC']]) { const o = el('optgroup'); o.label = n; for (const [k, name, a] of v.metrics) if (a === g) o.append(new Option(name, k)); m.append(o); }
  const go1 = btn('solid', 'Compare', () => asked('own', m.value, { text: what.value, at: Math.min(Date.now(), +new Date(at.value) || Date.now()) }, 'Added').then(x => { if (x) { S.tuneOwn = false; tuneDraw(); } })); what.onkeydown = e => { if (e.key === 'Enter') go1.click(); };
  setTimeout(() => what.focus({ preventScroll: true }), 0); return add(b, el('h2', '', 'Compare before and after any change'), el('p', 'fine capt', 'It can be something you did days ago: LookyLook already has the time before it on record.'), add(el('div', 'flds'), field('What you changed', what, 'ow'), field('When', at, 'oa'), field('What it should improve', m, 'om'), go1));
}
function routerForm(r) {
  const b = el('div', 'box ownf'), mk = el('input'), mo = el('input'); mk.value = r.maker || ''; mk.placeholder = 'TP-Link'; mo.value = r.model || ''; mo.placeholder = 'Archer AX12'; mk.maxLength = 40; mo.maxLength = 60;
  const save = btn('solid', 'Save', () => asked('router', '', { text: mk.value + '|' + mo.value }, 'Saved').then(x => { if (x) { S.tuneRouter = false; tuneDraw(); } })); mo.onkeydown = e => { if (e.key === 'Enter') save.click(); };
  return add(b, el('h2', '', 'Which router do you have?'), el('p', 'fine capt', 'It’s on the sticker underneath. Only the make and model, never its password.'), add(el('div', 'flds'), field('Make', mk, 'rk'), field('Model', mo, 'rm'), save));
}
