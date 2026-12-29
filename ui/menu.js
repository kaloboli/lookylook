'use strict';
// Right-click menus, the mouse and the keyboard. A thing that can be right-clicked
// carries a function in .ctx that lists what can be done with it.

const ctx = (e, fn) => { e.ctx = fn; return e; };
const SEP = null;
let menuFrom = null;
function closeMenu() { const m = $('#menu'); if (m.hidden) return false; m.hidden = true; if (menuFrom && menuFrom.isConnected) menuFrom.focus({ preventScroll: true }); menuFrom = null; return true; }

// items: { t: text, k: key hint, fn, on: ticked, off: why it can't be used } or SEP
function openMenu(x, y, title, items, keep) {
  const m = $('#menu'); m.replaceChildren(); menuFrom = keep || null;
  if (title) m.append(add(el('div', 'mhead'), title.icon || null, el('b', '', title.text), title.sub ? el('small', '', title.sub) : null));
  let gap = !!title; const list = items.filter((x, i, a) => x || (i && a[i - 1] && a[i + 1]));
  for (const i of list) {
    if (!i) { gap = true; continue; }
    const b = el('button', 'mi' + (gap ? ' gap' : '')); gap = false; b.setAttribute('role', 'menuitem'); b.tabIndex = -1;
    add(b, i.sub ? add(el('span', 'two'), el('b', '', i.t), el('small', '', i.sub)) : el('span', '', i.t), i.on ? el('small', '', 'on') : i.k ? el('kbd', '', i.k) : null);
    if (i.off) { b.disabled = true; b.title = i.off; } else b.onclick = () => { menuFrom = null; closeMenu(); i.fn(); };
    m.append(b);
  }
  m.hidden = false; const w = m.offsetWidth, h = m.offsetHeight;
  m.style.left = Math.max(6, x + w + 8 > innerWidth ? x - w : x) + 'px'; m.style.top = Math.max(6, y + h + 8 > innerHeight ? Math.max(6, innerHeight - h - 8) : y) + 'px';
  if (keep) { const f = m.querySelector('.mi:not(:disabled)'); f && f.focus(); } else m.focus({ preventScroll: true });
}
$('#menu').addEventListener('keydown', e => {
  const l = $$('#menu .mi:not(:disabled)'), i = l.indexOf(document.activeElement);
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); const n = e.key === 'ArrowDown' ? i + 1 : i < 0 ? l.length - 1 : i - 1; l[(n + l.length) % l.length].focus(); }
  if (e.key === 'Tab') { e.preventDefault(); closeMenu(); }
});
document.addEventListener('pointerdown', e => { if (!e.target.closest('#menu')) closeMenu(); }, true);
addEventListener('blur', () => closeMenu()); addEventListener('resize', () => closeMenu());
document.addEventListener('scroll', () => closeMenu(), true);
document.addEventListener('contextmenu', e => {
  if (e.target.closest('input,textarea,select') || (String(getSelection()) && e.target.closest('.sel,.case,.facts,.open'))) return; // typing and copying keep the ordinary menu
  e.preventDefault(); let n = e.target, r = null;
  while (n && n !== document) { if (n.ctx && (r = n.ctx(e))) break; n = n.parentNode; }
  const byKey = !e.clientX && !e.clientY || e.button !== 2, at = byKey ? e.target.getBoundingClientRect() : null;
  const x = at ? at.left + Math.min(30, at.width / 2) : e.clientX, y = at ? at.top + Math.min(24, at.height / 2) : e.clientY;
  if (r) openMenu(x, y, r.title, r.items, byKey ? e.target : null); else openMenu(x, y, null, general(), byKey ? e.target : null);
});
// the same menu behind a visible button, for anyone who doesn't think of right-clicking
function more(e, fn) { const b = btn('more3', '', ev => { ev.stopPropagation(); const r = b.getBoundingClientRect(), m = fn(ev); openMenu(r.right, r.bottom + 2, m.title, m.items, b); }); b.append(svg('M4 8h.01M8 8h.01M12 8h.01', 2.4)); b.setAttribute('aria-label', 'More actions'); b.title = 'More, also on right-click'; e.append(b); return b; }

// ---------- what can be done with what ----------
async function copy(text, said) { try { await navigator.clipboard.writeText(text); toast(said || 'Copied'); } catch { toast('Copying was blocked by the browser'); } }
function web(q) { window.open('https://www.google.com/search?q=' + encodeURIComponent(q), '_blank', 'noopener'); }
const show = (what, id) => api('/api/open', { what, id }).catch(e => toast(e.message));

function general() {
  const past = !S.live || S.pin != null, out = [];
  if (S.page === 'board') out.push({ t: 'Explain what’s shown with Claude', k: 'E', fn: () => explain(scope()) }, past ? { t: 'Back to live', k: 'Space', fn: () => goLive() } : { t: 'Pause here', k: 'Space', fn: () => pin(S.last.t) }, SEP, { t: 'Arrange the Board', k: 'A', off: stacked() ? 'Make the window wider first' : '', fn: () => arrange(true) }, B.list.length > 1 ? { t: 'Next board', k: 'B', fn: () => toBoard((B.at + 1) % B.list.length) } : SEP, SEP);
  else out.push({ t: 'Go to the board', k: 'Esc', fn: () => go('board') }, SEP);
  out.push({ t: 'Back', k: 'side button', fn: () => history.back() }, { t: 'Forward', k: 'side button', fn: () => history.forward() }, SEP,
    { t: isDark() ? 'Switch to light' : 'Switch to dark', k: 'D', fn: flipMode }, { t: 'Next style', k: 'T', fn: () => nextLook(1) }, { t: 'Next chart colours', k: 'C', fn: () => nextCharts(1) }, { t: 'Change the looks', fn: () => restyle() },
    { t: 'Mouse and keyboard', k: '?', fn: help }, { t: 'Settings', fn: () => go('settings') });
  return out;
}

function appMenu(id, res) {
  if (id === '#win' || !id) return null; const a = app(id), last = S.last ? S.last.t : Date.now();
  return { title: { icon: icon(id), text: a.name, sub: a.exe }, items: [
    { t: 'Open its history', fn: () => go('program', id, res || 'c') },
    { t: 'What is this? Ask Claude', fn: () => explain({ from: last - 30 * 60e3, to: last, focus: id, q: `What is ${a.name} (${a.exe}), why is it running on my PC, and do I need it?` }) },
    { t: 'Explain its last half hour with Claude', fn: () => explain({ from: last - 30 * 60e3, to: last, focus: id }) }, SEP,
    { t: 'Its lag moments', off: [...S.inc.values()].some(i => blamed(i, id)) ? '' : 'It has not been blamed for any', fn: () => { S.lagOf = id; go('lag'); } },
    { t: 'What it talks to', fn: () => go('program', id, 'n') }, SEP,
    { t: 'Open file location', off: a.path ? '' : 'Windows doesn’t say where this file is', fn: () => show('folder', id) },
    { t: 'Search the web for ' + (a.exe || a.name), fn: () => web(`${a.exe || a.name} ${a.co || a.signer || ''} what is it`) },
    { t: 'Programs that start with Windows', fn: () => show('page', 'startup') }, SEP,
    { t: 'Copy its details', fn: () => copy([a.name, a.what, signText(a), a.path || a.exe, a.ver && 'Version ' + a.ver].filter(Boolean).join('\n'), 'Details copied') }] };
}
function timeMenu(t, lane) {
  const l = LANES[lane], items = lagAt(t, 4 / (W || 800) * (S.view[1] - S.view[0])).slice(0, 3).flatMap((i, n, a) => [{ t: 'Why is this orange?', sub: why(i), fn: () => openIncident(i.id) }, n === a.length - 1 ? SEP : 0]).filter(x => x !== 0);
  if (S.sel && t >= S.sel[0] && t <= S.sel[1]) {
    const [a, b] = S.sel;
    return { title: { text: clock(a) + ' to ' + clock(b), sub: dur(b - a) }, items: [{ t: 'Explain this with Claude', k: 'E', fn: () => explain({ from: a, to: b }) }, { t: 'Zoom to it', k: 'Z', fn: () => zoomSel() }, SEP, { t: 'Copy the recording as text', fn: () => copyBrief({ from: a, to: b }) }, { t: 'Windows log around then', fn: () => logAt((a + b) / 2) }, SEP, { t: 'Clear the selection', k: 'Esc', fn: () => goLive() }] };
  }
  items.push({ t: 'Rewind to this second', fn: () => pin(t) }, { t: 'Explain this minute with Claude', fn: () => explain({ from: t - 30e3, to: t + 30e3 }) }, { t: 'Zoom in here', fn: () => goTo(t - Math.max(30e3, S.span * 150), t + Math.max(30e3, S.span * 150)) }, SEP);
  if (l) {
    if (l.res) items.push({ t: S.lens === lane ? 'Back to one line' : 'Split by program', fn: () => setLens(S.lens === lane ? null : lane) });
    items.push({ t: 'Hide this lane', off: shown.length > 1 ? '' : 'Keep at least one lane', fn: () => { const old = shown.slice(); shown = shown.filter(k => k !== lane); saveLanes(); toast(l.name + ' is hidden', () => { shown = old; saveLanes(); }); } }, { t: 'Choose lanes', fn: () => picker() }, SEP);
  }
  items.push({ t: 'Windows log around then', fn: () => logAt(t) }, { t: 'Copy the time', fn: () => copy(new Date(t).toLocaleString('en-GB'), 'Time copied') });
  if (!S.live || S.pin != null) items.push({ t: 'Back to live', k: 'Space', fn: () => goLive() });
  return { title: { text: clock(t), sub: l ? l.name : '' }, items };
}
function lagMenu(i) {
  const c = i.causes[0] || {}, vote = v => api('/api/vote', { id: i.id, vote: v }).then(() => { i.vote = v; toast(v > 0 ? 'Marked as right' : 'Marked as wrong'); if (S.open === i.id) casePanel(); }).catch(e => toast(e.message));
  return { title: { icon: icon(c.app, c.lane), text: c.text || i.title, sub: when(i.t0) }, items: [
    { t: 'Open it', fn: () => openIncident(i.id) }, { t: 'Explain it with Claude', fn: () => explain(aboutLag(i)) }, archItem('lag', i.id, i), SEP,
    { t: 'This verdict was right', on: i.vote > 0, fn: () => vote(i.vote > 0 ? 0 : 1) }, { t: 'This verdict was wrong', on: i.vote < 0, fn: () => vote(i.vote < 0 ? 0 : -1) }, SEP,
    { t: c.app ? app(c.app).name + '’s history' : 'The program’s history', off: c.app ? '' : 'No program was blamed', fn: () => go('program', c.app, 'c') }, { t: 'Windows log around then', fn: () => logAt(i.t0) },
    { t: 'Copy a summary', fn: () => copy(`${i.title}, ${when(i.t0)}\n${i.what}\n${i.causes.map(x => '- ' + x.text + (x.ev && x.ev.length ? ' (' + x.ev.join('; ') + ')' : '')).join('\n')}`, 'Summary copied') }] };
}
function logAt(t) { S.logAt = t; go('log'); }
async function copyBrief(o) { try { const v = await api(`/api/brief?from=${Math.round(o.from)}&to=${Math.round(o.to)}`); copy(v.text, 'Recording copied, without names, addresses or websites'); } catch (e) { toast(e.message); } }
const aboutLag = i => ({ from: i.t0 - 60e3, to: i.t1 + 30e3, about: i.id, q: 'Why did this happen, and how do I stop it?' });
// what the Explain button means right now
function scope() {
  if (S.sel) return { from: S.sel[0], to: S.sel[1] }; const i = S.open && S.inc.get(S.open); if (i) return aboutLag(i);
  if (S.pin != null) return { from: S.pin - 30e3, to: S.pin + 30e3 };
  const end = S.last ? S.last.t + 999 : Date.now(); return { from: S.view[0], to: Math.min(S.view[1], end) };
}

// ---------- mouse: the thumb wheel moves through time, the main wheel zooms ----------
let wheelQ, scrubQ = 0, scrubT = 0;
function pan(px) {
  const now = S.last ? S.last.t + 1000 : Date.now(), n = S.view[1] - S.view[0]; let a = S.view[0] + px / Math.max(300, W) * n;
  if (px > 0 && a + n >= now) { if (!S.live) resume(); return; }
  if (S.live) { S.live = false; S.pts = S.pts.slice(); mode(); }
  S.view = [a, a + n]; settle();
}
function resume() { S.live = true; S.pin = null; S.pinTick = null; S.sel = null; S.open = null; whoT = scoreT = 0; mode(); load(true); side(); netList(); lagList(); mark(); }
function settle() { if (!wheelQ) wheelQ = requestAnimationFrame(() => { wheelQ = 0; if (S.look === 'lanes') { draw(); labels(); rail(); } else if (S.look === 'score') { drawScore(); rail(); } drawCharts(); headline(); dayWindow(); }); clearTimeout(plot.z); plot.z = setTimeout(() => { whoT = 0; scoreT = 0; if (S.look === 'score') S.score = null; load(true); mark(); }, 160); }
function zoom(x, dy) {
  const [a, b] = S.view, n = Math.max(20e3, Math.min(7 * 864e5, (b - a) * Math.exp(Math.max(-400, Math.min(400, dy)) * .003))), c = a + (b - a) * x, now = S.last ? S.last.t + 1000 : Date.now();
  if (S.live && (dy > 0 || x > .9)) { S.span = n / 1000; setView(); mode(); return settle(); } // still live, just more or less of it
  S.live = false; S.view = [c - n * x, c + n * (1 - x)]; if (S.view[1] > now) S.view = [now - n, now]; S.span = n / 1000; mode(); settle();
}
function scrub(d) { // flow and dial show one second, so the wheel steps through seconds
  scrubQ += d; const s = Math.trunc(scrubQ / 25); if (!s) return; scrubQ -= s * 25; const now = S.last ? S.last.t : Date.now(), t = (S.pin ?? now) + s * 1000;
  if (t >= now) { if (!S.live) resume(); return; } S.live = false; S.pin = t; S.sel = null; S.open = null; mode(); headline(); dayWindow(); clearTimeout(scrubT); scrubT = setTimeout(() => pin(S.pin), 70);
}
$('#stage').addEventListener('wheel', e => {
  if (e.ctrlKey && !e.deltaX) return; e.preventDefault(); const k = e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 400 : 1, dx = (e.shiftKey && !e.deltaX ? e.deltaY : e.deltaX) * k, dy = e.shiftKey ? 0 : e.deltaY * k;
  if (S.look === 'flow' || S.look === 'dial') return scrub(Math.abs(dx) >= Math.abs(dy) ? dx : dy);
  if (Math.abs(dx) > Math.abs(dy)) return pan(dx); const r = (S.look === 'score' ? sc.box : plot).getBoundingClientRect(); if (dy) zoom(Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)), dy);
}, { passive: false });
$('#daywrap').addEventListener('wheel', e => { e.preventDefault(); const d = (e.deltaX || e.deltaY) * (e.deltaMode ? 33 : 1); if (S.look === 'flow' || S.look === 'dial') scrub(d * 4); else pan(d); }, { passive: false });
// hold the wheel and drag to pull the timeline along; click it for live
let grab = null;
$('#stage').addEventListener('pointerdown', e => { if (e.button !== 1) return; e.preventDefault(); grab = { x: e.clientX, moved: false }; $('#stage').setPointerCapture(e.pointerId); $('#stage').classList.add('grab'); });
$('#stage').addEventListener('mousedown', e => { if (e.button === 1) e.preventDefault(); });
$('#stage').addEventListener('pointermove', e => { if (!grab) return; const d = grab.x - e.clientX; if (Math.abs(d) > 3) grab.moved = true; if (!grab.moved) return; grab.x = e.clientX; if (S.look === 'flow' || S.look === 'dial') scrub(d); else pan(d); });
addEventListener('pointerup', e => { if (e.button !== 1 || !grab) return; const m = grab.moved; grab = null; $('#stage').classList.remove('grab'); if (!m) goLive(); });
// side buttons walk back and forward through where you've been, zooms and rewinds included
addEventListener('mousedown', e => { if (e.button === 3 || e.button === 4) e.preventDefault(); });
addEventListener('mouseup', e => { if (e.button === 3) { e.preventDefault(); history.back(); } if (e.button === 4) { e.preventDefault(); history.forward(); } });

const snap = () => ({ live: S.live, span: S.span, view: S.live ? null : S.view.map(Math.round), pin: S.pin, sel: S.sel, open: S.open, look: S.look });
let markQ, still = false;
function mark() {
  if (still) return; clearTimeout(markQ); markQ = setTimeout(() => {
    if (S.page !== 'board') return; const s = snap(), old = history.state && history.state.bb; if (old && JSON.stringify(old) === JSON.stringify(s)) return;
    if (!old) history.replaceState({ bb: s }, '', '#board'); else history.pushState({ bb: s }, '', '#board');
  }, 450);
}
async function restore(s) {
  still = true; clearTimeout(markQ);
  try {
    if (s.look !== S.look) setLook(s.look); Object.assign(S, { live: s.live, span: s.span, pin: null, pinTick: null, sel: null, open: null, hover: null, who: null, score: null }); whoT = scoreT = 0; if (s.view) S.view = s.view.slice();
    if (s.open && S.inc.has(s.open)) await openIncident(s.open); else if (s.sel) { mode(); load(true); await select(...s.sel); } else if (s.pin != null) { mode(); load(true); await pin(s.pin); } else { mode(); load(true); side(); netList(); lagList(); }
  } finally { still = false; }
}
addEventListener('popstate', e => { const b = e.state && e.state.bb; if (!b) return; if (S.page === 'board') restore(b); else S.restore = b; });

function zoomSel() { if (!S.sel) return; const [a, b] = S.sel, p = Math.max(5e3, (b - a) * .06); S.sel = null; goTo(a - p, b + p); side(); netList(); }
function stepLag(d) {
  const l = [...S.inc.values()].filter(isLag).sort((a, b) => a.t0 - b.t0); if (!l.length) return toast('No lag recorded yet'); const at = S.open && S.inc.get(S.open) ? S.inc.get(S.open).t0 : S.pin ?? (S.live ? Infinity : (S.view[0] + S.view[1]) / 2);
  const n = d < 0 ? l.filter(i => i.t0 < at).pop() : l.find(i => i.t0 > at); if (!n) return toast(d < 0 ? 'That was the first one recorded' : 'That was the latest one'); openIncident(n.id);
}

const KEYS = [['Mouse', [['Main wheel', 'Zoom in and out where the pointer is'], ['Thumb wheel', 'Move back and forward in time. In Who uses what and Dial it steps through seconds'], ['Column names', 'Sort by that column. Click again to turn it round'], ['Side buttons', 'Back and forward through where you’ve been, zooms and rewinds included'], ['Drag', 'Select a stretch, then explain or zoom'], ['Hold the wheel and drag', 'Pull the timeline along'], ['Click the wheel', 'Back to live'], ['Right-click', 'Everything you can do with the thing under the pointer']]],
  ['Keyboard', [['Hold Ctrl', 'Everything on the Board as a lagging average'], ['Hold Alt', 'Everything on the Board as a percentile'], ['Space', 'Pause, or back to live'], ['E', 'Explain what’s shown with Claude'], ['Z', 'Zoom to the selection'], ['← →', 'Step one second'], ['L, Shift L', 'Previous and next lag moment'], ['+ −', 'Zoom'], ['1 to 4', 'Switch between the four views'], ['D', 'Dark or light'], ['T, Shift T', 'Next style, and the one before'], ['C, Shift C', 'Next chart colours, and the ones before'], ['/', 'Find a program'], ['Esc', 'Close what’s on top, then back to live'], ['Delete', 'Archive the row you’re on'], ['A', 'Arrange the Board: move, resize, add and link panels'], ['B', 'Next board, once there are more'], ['?', 'This list']]]];
function keyList() { return KEYS.map(([n, l]) => { const d = el('div', 'keys2'); d.append(el('h3', '', n)); const t = el('dl'); for (const [a, b] of l) t.append(el('dt', '', a), el('dd', '', b)); d.append(t); return d; }); }
function help() { const h = $('#help'); if (!h.hidden) { h.hidden = true; return; } const b = el('div', 'helpbox'); add(b, add(el('header'), el('h2', '', 'Mouse and keyboard'), btn('ghost', 'Close', () => { h.hidden = true; })), add(el('div', 'helpcols'), ...keyList()), el('p', 'fine', 'On an MX Master, the gesture button and the haptic panel send nothing by themselves. In Logi Options+ you can give them any of these keys.')); h.replaceChildren(b); h.hidden = false; h.onclick = e => { if (e.target === h) h.hidden = true; }; b.querySelector('button').focus(); }

document.addEventListener('keydown', e => {
  if (e.key === 'Escape') {
    if (closeMenu() || closePick()) return; if (S.arranging) return arrange(false); if (!$('#help').hidden) { $('#help').hidden = true; return; } if (closeExplain() || S.page === 'board' && !/INPUT|SELECT/.test(e.target.tagName) && restyle(null)) return;
    if (/INPUT|SELECT|TEXTAREA/.test(e.target.tagName)) return e.target.blur();
    if (S.page !== 'board') go('board'); else if (S.pin != null || S.sel || S.open || !S.live) goLive(); else if (S.lens) setLens(null); else for (const p of panels.values()) if (p.pick) { pick(p, null); if (p.cards) p.cards.clear(); if (p.open) p.open.clear(); renew(p); } return;
  }
  if (S.arranging && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z' && e.target.tagName !== 'INPUT') { e.preventDefault(); return undoBoard(); }
  if (/INPUT|SELECT|TEXTAREA/.test(e.target.tagName) || e.ctrlKey || e.altKey || e.metaKey || !$('#menu').hidden) return; const k = e.key;
  if (k === '?') return help(); if (k === '/') { const f = $('#page:not([hidden]) .filter, #board:not([hidden]) .filter'); if (f) { e.preventDefault(); f.focus(); } return; }
  if (k === 't' || k === 'T') { e.preventDefault(); return nextLook(e.shiftKey ? -1 : 1); }
  if (k === 'c' || k === 'C') { e.preventDefault(); return nextCharts(e.shiftKey ? -1 : 1); }
  if (k === 'Delete' && tuckKey(e)) return e.preventDefault();
  if (k === 'd' || k === 'D') { e.preventDefault(); return flipMode(); }
  if (S.page !== 'board') return; if (k === 'a' || k === 'A') { e.preventDefault(); return arrange(); } if ((k === 'b' || k === 'B') && B.list.length > 1) { e.preventDefault(); return toBoard((B.at + 1) % B.list.length); } if (S.arranging) return; const act = { e: () => explain(scope()), z: () => S.sel ? zoomSel() : 0, l: () => stepLag(e.shiftKey ? 1 : -1), '+': () => zoom(.5, -100), '=': () => zoom(.5, -100), '-': () => zoom(.5, 100), 1: () => setLook('lanes'), 2: () => setLook('score'), 3: () => setLook('flow'), 4: () => setLook('dial') }[k.toLowerCase()];
  if (act) { e.preventDefault(); return act(); }
  if (k === ' ' && e.target.tagName !== 'BUTTON' && e.target.getAttribute('role') !== 'button') { e.preventDefault(); return !S.live || S.pin != null ? goLive() : S.last && pin(S.last.t); }
  if (k === 'ArrowLeft' || k === 'ArrowRight') { if (S.pin != null || document.activeElement === plot) { e.preventDefault(); pin((S.pin ?? S.last.t) + (k === 'ArrowLeft' ? -1000 : 1000)); } }
});
document.addEventListener('click', e => { if (e.detail && e.target.closest('#tools button,#nav a')) document.activeElement.blur(); }); // so Space stays free after a mouse click
ctx(plot, e => { const r = plot.getBoundingClientRect(), y = e.clientY - r.top, s = spots.find(s => y >= s.y && y < s.y + s.h); return timeMenu(Math.floor(T(Math.max(0, Math.min(W, e.clientX - r.left))) / 1000) * 1000, s && s.k); });
ctx($('#daywrap'), e => { const r = $('#daywrap').getBoundingClientRect(), t = Date.now() - 864e5 + (e.clientX - r.left) / r.width * 864e5; return timeMenu(t); });
