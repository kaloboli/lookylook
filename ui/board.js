'use strict';
// ---------- the Board: which panels it has, where they are, who follows whom ----------
// 24 columns, and 24 rows to a screen. An arrangement is a plain list of
// { id, type, x, y, w, h, set, from }. The functions down to "the page" take a
// list and give back a new one, or null when it can't be done, so undo is
// keeping the old list and tools/layout.js can try them without a page.
const COLS24 = 24, SCREEN = 24, DEEP = 72, GAP = 14;
const STANDARD = [['time', 0, 0, 14, 16], ['programs', 14, 0, 10, 16], ['lag', 0, 16, 7, 8], ['net', 7, 16, 7, 8], ['look', 14, 16, 10, 8]];
const TEMPLATES = {
  'Standard': STANDARD,
  'Gaming': [['reading', 0, 0, 12, 9, { lane: 'frames' }], ['reading', 12, 0, 6, 9, { lane: 'gpu' }], ['reading', 18, 0, 6, 9, { lane: 'cpu' }], ['reading', 0, 9, 8, 7, { lane: 'ping' }], ['reading', 8, 9, 8, 7, { lane: 'temp' }], ['reading', 16, 9, 8, 7, { lane: 'intr' }], ['lag', 0, 16, 12, 8], ['programs', 12, 16, 12, 8]],
  'Network': [['net', 0, 0, 9, 14, null, 'home'], ['activity', 9, 0, 15, 14, null, 'net'], ['home', 0, 14, 9, 10], ['reading', 9, 14, 8, 10, { lane: 'net' }], ['reading', 17, 14, 7, 10, { lane: 'ping' }]],
};
const CELL = { w: 65, h: 28 };                                     // one square in pixels, without the gap
const pxw = n => n * CELL.w + (n - 1) * GAP, pxh = n => n * CELL.h + (n - 1) * GAP;
const leastOf = type => { const [w, h] = TYPES[type].least, up = (px, c) => Math.max(2, Math.ceil((px + GAP - 1) / (c + GAP))); return { w: Math.min(COLS24, up(w, CELL.w)), h: Math.min(SCREEN, up(h, CELL.h)) }; };
const meet = (a0, a1, b0, b1) => Math.min(a1, b1) - Math.max(a0, b0);
const over = (a, b) => meet(a.x, a.x + a.w, b.x, b.x + b.w) > 0 && meet(a.y, a.y + a.h, b.y, b.y + b.h) > 0;
const onGrid = p => p.x >= 0 && p.y >= 0 && p.w > 0 && p.h > 0 && p.x + p.w <= COLS24 && p.y + p.h <= DEEP;
const deep = l => Math.max(0, ...l.map(p => p.y + p.h));

// Nothing on top of anything else, and nothing smaller than it can be read at,
// unless it already was: a small window must not lock the whole Board.
function sound(l, old) {
  for (let i = 0; i < l.length; i++) { if (!onGrid(l[i])) return false; for (let j = 0; j < i; j++) if (over(l[i], l[j])) return false; }
  return l.every(p => { const m = leastOf(p.type), o = old && old.find(q => q.id === p.id); return (p.w >= m.w || (o && p.w >= o.w)) && (p.h >= m.h || (o && p.h >= o.h)); });
}
// The neighbours of a hole move in, from the side where they fill it exactly.
function heal(l, hole) {
  const sides = [
    [p => p.x + p.w === hole.x, 'y', 'h', p => ({ w: p.w + hole.w })], [p => p.x === hole.x + hole.w, 'y', 'h', p => ({ x: hole.x, w: p.w + hole.w })],
    [p => p.y + p.h === hole.y, 'x', 'w', p => ({ h: p.h + hole.h })], [p => p.y === hole.y + hole.h, 'x', 'w', p => ({ y: hole.y, h: p.h + hole.h })]];
  let best = null;
  for (const [touch, at, len, grow] of sides) {
    const n = l.filter(p => touch(p) && p[at] >= hole[at] && p[at] + p[len] <= hole[at] + hole[len]); if (!n.length || n.reduce((s, p) => s + p[len], 0) !== hole[len]) continue;
    if (!best || n.length < best.n.length) best = { n, grow };
  }
  return best ? l.map(p => best.n.includes(p) ? { ...p, ...best.grow(p) } : p) : l;
}
function without(l, id) { const p = l.find(q => q.id === id); return heal(l.filter(q => q.id !== id), p).map(q => q.from === id ? { ...q, from: null } : q); }
function swap(l, a, b) {
  const p = l.find(q => q.id === a), q = l.find(x => x.id === b); if (!p || !q || a === b) return null; const at = ({ x, y, w, h }) => ({ x, y, w, h });
  const n = l.map(z => z === p ? { ...z, ...at(q) } : z === q ? { ...z, ...at(p) } : z); return sound(n, null) || sound(n, l) ? n : null;
}
// Put panel p in one half of another: 'l', 'r', 't' or 'b'.
function beside(l, p, id, side) {
  const q = l.find(z => z.id === id); if (!q) return null; const across = side === 'l' || side === 'r', len = across ? 'w' : 'h', at = across ? 'x' : 'y', half = Math.floor(q[len] / 2), first = side === 'l' || side === 't'; if (!half) return null;
  const mine = { ...p, x: q.x, y: q.y, w: q.w, h: q.h }, its = { ...q }; mine[len] = half; its[len] = q[len] - half; if (first) its[at] = q[at] + half; else mine[at] = q[at] + q[len] - half;
  const n = [...l.map(z => z === q ? its : z), mine]; return sound(n, l) ? n : null;
}
// The largest empty rectangle around one square, or around any
function room(l, cx, cy, down = Math.max(SCREEN, deep(l))) {
  const free = (x, y) => x >= 0 && y >= 0 && x < COLS24 && y < down && !l.some(p => x >= p.x && x < p.x + p.w && y >= p.y && y < p.y + p.h); let best = null;
  for (let y0 = 0; y0 < down; y0++) for (let x0 = 0; x0 < COLS24; x0++) {
    if (!free(x0, y0) || (free(x0 - 1, y0) && free(x0, y0 - 1) && free(x0 - 1, y0 - 1))) continue; let wide = COLS24;
    for (let y = y0; y < down; y++) { let w = 0; while (w < wide && free(x0 + w, y)) w++; if (!w) break; wide = w; const r = { x: x0, y: y0, w, h: y - y0 + 1 }; if (cx != null && !(cx >= r.x && cx < r.x + r.w && cy >= r.y && cy < r.y + r.h)) continue; if (!best || r.w * r.h > best.w * best.h) best = r; }
  }
  return best;
}
// A new panel takes the largest gap that suits it. Without one it joins the row
// under the first screen, which is shared out evenly.
function added(l, p) {
  const m = leastOf(p.type), gap = room(l); if (gap && gap.w >= m.w && gap.h >= m.h) return [...l, { ...p, ...gap }];
  const end = deep(l), row = l.filter(q => q.y + q.h === end && q.y >= SCREEN), n = row.length + 1;
  if (row.length && COLS24 % n === 0 && row.every(q => q.y === row[0].y) && row.reduce((s, q) => s + q.w, 0) === COLS24) {
    const w = COLS24 / n; row.sort((a, b) => a.x - b.x); const out = [...l.map(q => row.includes(q) ? { ...q, x: row.indexOf(q) * w, w } : q), { ...p, x: (n - 1) * w, y: row[0].y, w, h: row[0].h }]; if (sound(out, null)) return out;
  }
  const y = Math.max(SCREEN, end), h = Math.max(8, m.h); return y + h > DEEP ? null : [...l, { ...p, x: 0, y, w: COLS24, h }];
}
// Pull a border: everything that ends or starts on that line moves with it, so
// neighbours keep touching and rows stay level. alone moves one panel's edge.
function pull(l, id, side, d, alone) {
  const p = l.find(q => q.id === id), across = side === 'l' || side === 'r', at = across ? 'x' : 'y', len = across ? 'w' : 'h', o = across ? 'y' : 'x', ol = across ? 'h' : 'w'; if (!p || !d) return null;
  const line = side === 'r' || side === 'b' ? p[at] + p[len] : p[at]; if (line === 0) return null; const ends = q => q[at] + q[len] === line, starts = q => q[at] === line, set = new Set([p]);
  if (!(alone && !l.some(q => q !== p && (ends(p) ? starts(q) : ends(q)) && meet(p[o], p[o] + p[ol], q[o], q[o] + q[ol]) > 0))) for (let more = true; more;) {
    more = false; for (const q of l) if (!set.has(q) && (ends(q) || starts(q))) for (const z of set) { const m = meet(q[o], q[o] + q[ol], z[o], z[o] + z[ol]); if (m > 0 || (!alone && m === 0)) { set.add(q); more = true; break; } }
  }
  for (let n = d; n; n -= Math.sign(n)) { const out = l.map(q => !set.has(q) ? q : ends(q) ? { ...q, [len]: q[len] + n } : { ...q, [at]: q[at] + n, [len]: q[len] - n }); if (sound(out, l)) return out; }
  return null;
}
// Why one panel can't follow another, or '' when it can
const KIND4 = { app: 'a program', time: 'a stretch of time', dev: 'a device', site: 'a service' };
const takesOf = p => { const t = TYPES[p.type].takes; return typeof t === 'function' ? t(p) : t; };
function whyNot(l, a, b) { // b wants to follow a
  if (a.id === b.id) return 'A panel can’t follow itself'; const g = TYPES[a.type].gives, t = takesOf(b);
  if (!g.length) return `There’s nothing to pick in ${panelName(a)}`; if (!t.length) return TYPES[b.type].never || `${panelName(b)} can’t be filtered`;
  if (!g.some(k => t.includes(k))) return `${panelName(b)} can only follow ${t.map(k => KIND4[k]).join(' or ')}, and ${panelName(a)} gives ${g.map(k => KIND4[k]).join(' or ')}`;
  for (let q = a, n = 0; q && n < 99; n++) { q = l.find(z => z.id === q.from); if (q && q.id === b.id) return 'That would go round in a circle'; } return '';
}
// What comes back from disk is checked like anything else from outside.
function checked(v) {
  const list = v && Array.isArray(v.list) ? v.list.slice(0, 12) : [], out = { at: 0, list: [], gone: [] }, ids = new Set();
  const clean = p => { if (!p || !TYPES[p.type] || ![p.x, p.y, p.w, p.h].every(Number.isInteger)) return null; const id = /^[a-z0-9]{1,12}$/.test(p.id) ? p.id : newId(); return { id, type: p.type, x: p.x, y: p.y, w: p.w, h: p.h, set: TYPES[p.type].tidy ? TYPES[p.type].tidy(p.set || {}) : {}, from: typeof p.from === 'string' ? p.from : null }; };
  for (const b of list) {
    if (!b || !Array.isArray(b.panels)) continue; let l = []; ids.clear();
    for (const raw of b.panels.slice(0, 40)) { const p = clean(raw); if (!p || ids.has(p.id) || (TYPES[p.type].one && l.some(q => q.type === p.type))) continue; ids.add(p.id); if (onGrid(p) && !l.some(q => over(p, q))) l.push(p); else l = added(l, p) || l; }
    l = l.map(p => ({ ...p, from: null })).map((p, _, all) => { const raw = b.panels.find(q => q && q.id === p.id); p.want = raw && raw.from; return p; });
    for (const p of l) { const a = p.want && l.find(q => q.id === p.want); delete p.want; if (a && !whyNot(l, a, p)) p.from = a.id; }
    if (l.length) out.list.push({ name: String(b.name || 'Board').slice(0, 30), panels: l });
  }
  if (!out.list.length) out.list.push({ name: 'Standard', panels: fromTemplate('Standard') });
  out.at = Number.isInteger(v && v.at) && out.list[v.at] ? v.at : 0; out.gone = (v && Array.isArray(v.gone) ? v.gone : []).map(clean).filter(Boolean).slice(0, 20); return out;
}
let idN = 0; const newId = () => 'p' + Date.now().toString(36).slice(-5) + (idN++).toString(36);
function fromTemplate(name) { const ids = {}; return TEMPLATES[name].map(([type, x, y, w, h, set, from]) => { const id = ids[type] ? newId() : type; ids[type] = id; return { id, type, x, y, w, h, set: TYPES[type].tidy ? TYPES[type].tidy(set || {}) : {}, from: from || null }; }); }

// ---------- the page ----------
const B = { list: [{ name: 'Standard', panels: [] }], at: 0, gone: [] }, panels = new Map();
const board = () => B.list[B.at], layout = () => board().panels;
const on = type => { const l = []; for (const p of layout()) if (p.type === type && panels.has(p.id)) l.push(panels.get(p.id)); return l; };
const stacked = () => innerWidth <= 1400;
function panelName(p) {
  const t = TYPES[p.type], n = t.title ? t.title(p) : t.name, same = layout().filter(q => q.type === p.type && (t.title ? t.title(q) : t.name) === n), i = same.findIndex(q => q.id === p.id); return n + (same.length > 1 && i > 0 ? ' ' + (i + 1) : '');
}
const watcher = new IntersectionObserver(l => { for (const e of l) { const p = [...panels.values()].find(q => q.el === e.target); if (!p) continue; const was = p.seen; p.seen = e.isIntersecting; if (!was && p.seen) renew(p); } }, { root: null });
const sizer = new ResizeObserver(l => { for (const e of l) for (const p of panels.values()) if (p.el === e.target && p.seen && TYPES[p.type].chart) TYPES[p.type].draw(p); });

// Bring the page in line with the arrangement.
function setBoard() {
  const l = layout(), want = new Set(l.map(p => p.id)), grid = $('#grid'); $('#strip').hidden = !l.some(p => p.type === 'time');
  for (const [id, p] of panels) if (!want.has(id) || l.find(q => q.id === id).type !== p.type) { watcher.unobserve(p.el); sizer.unobserve(p.el); if (p.type !== 'time') p.el.remove(); panels.delete(id); }
  for (const s of l) {
    let p = panels.get(s.id);
    if (!p) { p = { seen: true, pick: null }; Object.assign(p, s); if (s.type === 'time') { p.el = $('#strip'); } else { p.el = el('section', 'pan panel p-' + s.type); p.el.setAttribute('aria-label', TYPES[s.type].name); TYPES[s.type].make(p); grid.append(p.el); ctx(p.el, e => e.target.closest('header') ? panelMenu(p) : null); } p.el.dataset.pid = s.id; panels.set(s.id, p); watcher.observe(p.el); sizer.observe(p.el); }
    Object.assign(p, { x: s.x, y: s.y, w: s.w, h: s.h, set: s.set, from: s.from });
  }
  for (const p of panels.values()) if (p.pick && !feeding(p)) p.pick = null;
  place(); $('#board').dataset.links = l.some(p => p.from) ? '1' : ''; if (S.open && S.page === 'board') casePanel(); for (const p of panels.values()) renew(p);
}
function place() {
  const l = layout().slice().sort((a, b) => a.y - b.y || a.x - b.x), grid = $('#grid'), rows = Math.max(SCREEN, deep(l)); measure(); grid.style.setProperty('--rows', rows); grid.style.setProperty('--rh', CELL.h + 'px');
  let half = 0; l.forEach((s, i) => {
    const e = panels.get(s.id).el; e.style.setProperty('--at', `${s.y + 1}/${s.x + 1}/span ${s.h}/span ${s.w}`);
    const small = s.w < 9, next = l[i + 1] && l[i + 1].w < 9; half = small ? half + 1 : 0; e.classList.toggle('half', small && (half % 2 === 0 || !!next)); // two small ones share a row in a narrow window
    if (grid.children[i] !== e) grid.insertBefore(e, grid.children[i]);
  });
}
// A board with more rows than a screen is drawn a little lower, so that it still
// fits. It scrolls when that would leave a panel too low to read, or when it's
// more than a screen and a half, which nobody ends up with by accident.
function rowHeight(l, high) {
  const of = n => (high - (n - 1) * GAP) / n, full = Math.max(15, of(SCREEN)), rows = deep(l), fit = of(rows), tall = (p, h) => p.h * (h + GAP) - GAP;
  return rows > SCREEN && rows <= SCREEN * 1.5 && fit > 0 && l.every(p => tall(p, fit) >= Math.min(TYPES[p.type].least[1], tall(p, full))) ? fit : full;
}
const scrolls = () => { const b = stacked() ? document.scrollingElement : $('#board'); return b.scrollHeight > b.clientHeight + 1; };
function measure() { // the room the rows have
  const b = $('#board'), g = $('#grid'); if (!b.clientHeight || stacked()) return; const c = getComputedStyle(b), used = [...b.children].reduce((n, e) => e !== g && e.offsetHeight && getComputedStyle(e).position !== 'fixed' ? n + e.offsetHeight + GAP : n, 0);
  const high = b.clientHeight - parseFloat(c.paddingTop) - parseFloat(c.paddingBottom) - used; CELL.h = rowHeight(layout(), high); CELL.w = (g.clientWidth - (COLS24 - 1) * GAP) / COLS24;
}
new ResizeObserver(() => { if (S.page === 'board' && panels.size) { place(); if (S.arranging) stacked() ? arrange(false) : wires(); boardButton(); } }).observe($('#board'));

let keepT; function keep() { clearTimeout(keepT); keepT = setTimeout(() => { keepT = 0; api('/api/boards', { boards: { at: B.at, list: B.list, gone: B.gone } }).catch(e => toast(e.message)); }, 300); }
function useBoards(v) { if (keepT || S.arranging) return; Object.assign(B, checked(v)); if (S.page === 'board') setBoard(); }
// change is the one way an arrangement changes, so that undo knows about it.
const past = [];
function change(l, said) {
  if (!l) return false; past.push(JSON.stringify([B.at, B.list, B.gone])); if (past.length > 50) past.shift();
  const now = layout(); for (const p of now) if (!l.some(q => q.id === p.id)) { B.gone = [p, ...B.gone.filter(q => q.type !== p.type || JSON.stringify(q.set) !== JSON.stringify(p.set))].slice(0, 20); }
  board().panels = l; setBoard(); keep(); if (S.arranging) dress(); if (said) toast(said, undoBoard); return true;
}
function undoBoard() { const s = past.pop(); if (!s) return; [B.at, B.list, B.gone] = JSON.parse(s); setBoard(); keep(); if (S.arranging) dress(); }
function toBoard(i) { if (!B.list[i]) return; B.at = i; panels.forEach(p => { p.pick = null; }); setBoard(); keep(); if (S.arranging) dress(); boardButton(); }

// ---------- links: what's picked in one panel filters the ones that follow it ----------
const followers = p => layout().filter(q => q.from === p.id).map(q => panels.get(q.id)).filter(Boolean), feeding = p => layout().some(q => q.from === p.id);
const picked = (p, kind, k) => !!p.pick && (kind === 'time' ? !!p.pick.time && p.pick.time[0] === k : p.pick[kind] === k);
function given(p) {
  const a = p.from && panels.get(p.from); if (!a) return null; const v = a.type === 'time' ? S.sel && { time: S.sel } : a.pick; if (!v) return null;
  const out = {}; for (const k of takesOf(p)) if (v[k]) out[k] = v[k]; if (out.site) delete out.app; if (!Object.keys(out).length) return null;
  out.name = out.site || (out.dev ? v.name : out.app ? app(out.app).name : clock(out.time[0]) + ' to ' + clock(out.time[1])); if (out.site) out.talk = new Set(connsNow().filter(c => siteOf(c) === out.site).map(c => c.k)); return out;
}
function pick(p, v) { if (!feeding(p)) { p.pick = null; return; } p.pick = v; for (const f of followers(p)) renew(f); }
function unpick(p) { const a = panels.get(p.from); if (!a) return; if (a.type === 'time') return goLive(); pick(a, null); if (a.cards) a.cards.clear(); if (a.open) a.open.clear(); renew(a); }
function renew(p) { if (!p.seen || S.page !== 'board') return; if (p.type === 'programs') p.orderAt = 0; TYPES[p.type].draw(p, true); chipOf(p); }
// The small label in a panel's heading: what it's filtered to, or whom it follows
function chipOf(p) {
  const e = p.chip; if (!e) return; const a = p.from && panels.get(p.from), g = a && given(p), t = !a ? '' : g ? (p.type === 'activity' && !g.time ? 'Picked in ' + panelName(a) : g.name) : 'Follows ' + panelName(a); if (e.said === t) return; e.said = t; e.replaceChildren(); e.className = 'from' + (g ? ' on' : ''); if (!t) return;
  if (!g) { e.append(svg(LINK, 1.5), el('span', '', t)); e.title = `Pick ${takesOf(p).filter(k => TYPES[a.type].gives.includes(k)).map(k => KIND4[k]).join(' or ')} in ${panelName(a)} to filter this`; return; }
  const b = btn('', '', () => unpick(p)); add(b, el('span', '', t), svg('M4.5 4.5l7 7M11.5 4.5l-7 7', 1.7)); b.title = `${g.name}, picked in ${panelName(a)}. Click to let go of it`; b.setAttribute('aria-label', `${g.name}, picked in ${panelName(a)}. Let go of it`); e.title = ''; e.append(b);
}
const LINK = 'M6.500 9.500l3-3M7 4.500l1.300-1.300a3 3 0 0 1 4.300 4.300L11.300 8.800M9 11.500l-1.300 1.300a3 3 0 0 1-4.300-4.300L4.700 7.200';
