'use strict';
// ---------- arranging: move, resize, add, remove and link panels ----------
// It's a mode of its own, because dragging on the timeline already selects a
// stretch of time. Every drop shows first where the panel will land, and
// everything can be undone.
const GRID9 = 'M2.500 2.500h4.500v6h-4.500zM9 2.500h4.500v3.500h-4.500zM9 8h4.500v5.500h-4.500zM2.500 10.500h4.500v3h-4.500z', GRIP = 'M6 4h.01M10 4h.01M6 8h.01M10 8h.01M6 12h.01M10 12h.01', CROSS = 'M4.500 4.500l7 7M11.500 4.500l-7 7', COG = 'M2.500 5h6M12 5h1.500M2.500 11h1.500M7.500 11h6M10.200 3.300v3.400M5.800 9.300v3.400';
S.arranging = false;
function arrange(yes = !S.arranging) {
  if (yes && stacked()) return toast('Make the window wider to arrange the Board. In a narrow one the panels sit under each other.'); if (yes === S.arranging) return;
  if (yes && S.page !== 'board') go('board'); if (yes && S.open) goLive(); closePick(); S.arranging = yes; $('#board').classList.toggle('arranging', yes); $('#abar').hidden = !yes; if (yes) past.length = 0;
  if (yes) { place(); dress(); } else { undress(); place(); } boardButton();
}
function undress() { $$('#grid .aov,#grid .drop').forEach(e => e.remove()); const w = $('#wires'); if (w) w.remove(); $$('#grid .pan').forEach(e => { for (const c of e.children) c.inert = false; e.style.transform = ''; e.classList.remove('lifted'); }); }

// ---------- the bar on top ----------
function boardButton() {
  const b = $('#arrange'), n = B.list.length; b.hidden = S.page !== 'board' || stacked() && n < 2; b.setAttribute('aria-pressed', String(S.arranging)); b.replaceChildren(svg(GRID9, 1.4)); b.append(el('span', '', n > 1 ? board().name : 'Arrange')); const s = n > 1 ? `${board().name}. Switch boards (B)` + (stacked() ? '' : ', or arrange this one (A)') : 'Arrange the Board (A)'; b.title = s; b.setAttribute('aria-label', s);
  b.onclick = () => { if (S.arranging || n < 2) return arrange(); const r = b.getBoundingClientRect(); openMenu(r.right, r.bottom + 6, { text: 'Boards' }, [...B.list.map((x, i) => ({ t: x.name, on: i === B.at, fn: () => toBoard(i) })), SEP, { t: 'Arrange this one', k: 'A', off: stacked() ? 'Make the window wider first' : '', fn: () => arrange(true) }], b); };
}
function arrangeBar() {
  const b = $('#abar'), tabs = el('div', 'seg'); B.list.forEach((x, i) => { const t = btn('', x.name, () => i === B.at ? renameBoard(t) : toBoard(i)); t.setAttribute('aria-pressed', String(i === B.at)); if (i === B.at) t.title = 'Click to rename'; tabs.append(ctx(t, () => ({ title: { text: x.name }, items: boardItems(i) }))); });
  const plus = btn('ghost', 'New board', () => { const r = plus.getBoundingClientRect(); openMenu(r.left, r.bottom + 6, { text: 'Start from' }, [{ t: 'A copy of this one', fn: () => newBoard(board().name + ' copy') }, SEP, ...Object.keys(TEMPLATES).map(k => ({ t: k, fn: () => newBoard(k, k) }))], plus); }); if (B.list.length >= 12) plus.disabled = true;
  const addB = btn('ghost', 'Add a panel', () => { const r = addB.getBoundingClientRect(); openMenu(r.left, r.bottom + 6, { text: 'Add a panel' }, addItems(), addB); }), un = btn('ghost', 'Undo', undoBoard); un.disabled = !past.length; un.title = 'Ctrl Z';
  const std = btn('ghost', 'Back to standard', () => { change(fromTemplate('Standard'), 'Back to the standard layout'); }); std.title = 'Put the five standard panels back where they started';
  b.replaceChildren(tabs, plus, el('span', 'ahint', 'Drag a panel to move it, or its border to resize it. Drag the dot on its right to another panel to link them.'), addB, un, std, btn('solid', 'Done', () => arrange(false)));
}
function boardItems(i) { return [{ t: 'Rename', off: i === B.at ? '' : 'Open it first', fn: () => renameBoard($$('#abar .seg button')[i]) }, { t: 'Delete this board', off: B.list.length > 1 ? '' : 'It’s the only one', fn: () => { past.push(JSON.stringify([B.at, B.list, B.gone])); const n = B.list[i].name; B.list.splice(i, 1); toBoard(Math.min(B.at > i ? B.at - 1 : B.at, B.list.length - 1)); toast(n + ' is deleted', undoBoard); } }]; }
function newBoard(name, from) {
  past.push(JSON.stringify([B.at, B.list, B.gone])); let l = from ? fromTemplate(from) : layout(); const ids = new Map(l.map(p => [p.id, p.type === 'time' ? p.id : newId()])); l = l.map(p => ({ ...p, set: { ...p.set }, id: ids.get(p.id), from: p.from ? ids.get(p.from) : null }));
  let n = name, i = 2; while (B.list.some(b => b.name === n)) n = name + ' ' + i++; B.list.push({ name: n.slice(0, 30), panels: l }); toBoard(B.list.length - 1);
}
function renameBoard(t) {
  const i = el('input'); i.value = board().name; i.maxLength = 30; i.setAttribute('aria-label', 'Name of this board'); let done = false; const end = ok => { if (done) return; done = true; const v = i.value.trim(); if (ok && v && v !== board().name) { past.push(JSON.stringify([B.at, B.list, B.gone])); board().name = v; keep(); } arrangeBar(); boardButton(); };
  i.onkeydown = e => { e.stopPropagation(); if (e.key === 'Enter') end(true); if (e.key === 'Escape') end(false); }; i.onblur = () => end(true); t.replaceWith(i); i.focus(); i.select();
}
function addItems() {
  const have = layout(), put = p => () => { const l = added(have, p); if (!l) return toast('The Board is full. Remove a panel first'); change(l); const e = panels.get(p.id).el; e.scrollIntoView({ block: 'nearest' }); e.classList.add('fresh'); setTimeout(() => e.classList.remove('fresh'), 1200); }, gone = B.gone.filter(p => !(TYPES[p.type].one && have.some(q => q.type === p.type))).slice(0, 4);
  return [...Object.keys(TYPES).map(k => ({ t: TYPES[k].name, sub: TYPES[k].about, off: TYPES[k].one && have.some(q => q.type === k) ? 'It’s already on this board' : '', fn: put({ id: k === 'time' ? 'time' : newId(), type: k, set: TYPES[k].tidy ? TYPES[k].tidy({}) : {}, from: null }) })),
    ...(gone.length ? [SEP, ...gone.map(p => ({ t: 'Put back ' + panelTitle(p), fn: put({ ...p, id: p.type === 'time' ? 'time' : newId(), from: have.some(q => q.id === p.from) && !whyNot(have, have.find(q => q.id === p.from), p) ? p.from : null }) }))] : [])];
}
const panelTitle = p => { const t = TYPES[p.type]; return (t.title ? t.title(p) : t.name) + (p.set.app ? ', ' + app(p.set.app).name : ''); };

// ---------- handles on every panel ----------
function dress() {
  if (!S.arranging) return; const focus = document.activeElement && document.activeElement.closest('.aov'), fid = focus && focus.dataset.id; arrangeBar(); boardButton(); $$('#grid .aov').forEach(e => e.remove());
  for (const s of layout()) {
    const p = panels.get(s.id), o = el('div', 'aov'), src = layout().find(q => q.id === s.from), t = TYPES[s.type]; o.dataset.id = s.id; o.tabIndex = 0; o.setAttribute('role', 'group'); o.setAttribute('aria-label', `${panelName(s)}. Arrow keys move it, Shift and arrows resize it, Delete removes it`);
    const top = add(el('div', 'atop'), svg(GRIP, 2), el('b', '', panelName(s))), stop = b => { b.onpointerdown = e => e.stopPropagation(); return b; };
    const x = stop(btn('aic', '', () => dropPanel(s.id))); x.append(svg(CROSS, 1.7)); x.title = 'Remove from the Board'; x.setAttribute('aria-label', `Remove ${panelName(s)}`);
    if (['reading', 'activity'].includes(s.type)) { const c = stop(btn('aic', '', () => { const r = c.getBoundingClientRect(), m = panelMenu(p); openMenu(r.right, r.bottom + 4, m.title, m.items, c); })); c.append(svg(COG, 1.5)); c.title = 'What it shows'; c.setAttribute('aria-label', `What ${panelName(s)} shows`); top.append(c); } top.append(x); o.append(top);
    if (takesOf(s).length) { const f = stop(btn('afol' + (src ? ' on' : ''), '', () => { const r = f.getBoundingClientRect(); openMenu(r.left, r.bottom + 4, { text: `What should ${panelName(s)} follow?` }, followItems(p), f); })); add(f, svg(LINK, 1.5), el('span', '', src ? 'Follows ' + panelName(src) : 'Follows nothing')); o.append(f); }
    for (const d of ['t', 'r', 'b', 'l']) { const h = el('i', 'edge ' + d); h.onpointerdown = e => edge(e, s.id, d); o.append(h); }
    if (t.gives.length) { const k = el('i', 'sock'); k.title = `Drag to a panel that should show only ${t.gives.map(g => KIND4[g].replace(/^an? /, 'the ')).join(' or ')} picked here`; k.onpointerdown = e => draw1(e, s.id); o.append(k); }
    o.onpointerdown = e => lift(e, s.id); o.onkeydown = e => nudge(e, s.id); ctx(o, () => panelMenu(p)); p.el.append(o); for (const c of p.el.children) if (c !== o) c.inert = true;
  }
  if (fid) { const e = $(`.aov[data-id="${fid}"]`); if (e) e.focus({ preventScroll: true }); } wires();
}

const cellAt = e => { const r = $('#grid').getBoundingClientRect(); return [(e.clientX - r.left) / (CELL.w + GAP), (e.clientY - r.top) / (CELL.h + GAP)]; };
const under = e => { const [x, y] = cellAt(e); return layout().find(p => x >= p.x && x < p.x + p.w && y >= p.y && y < p.y + p.h); };
const follow1 = (e, move, end) => { // pointer capture, with Escape as the way out
  const t = e.currentTarget, id = e.pointerId; e.preventDefault(); e.stopPropagation(); t.setPointerCapture(id); const key = k => { if (k.key === 'Escape') { k.preventDefault(); k.stopPropagation(); fin(null); } };
  const fin = x => { t.onpointermove = t.onpointerup = t.onpointercancel = null; removeEventListener('keydown', key, true); end(x); }; addEventListener('keydown', key, true); t.onpointermove = move; t.onpointerup = x => fin(x); t.onpointercancel = () => fin(null);
};
// Where a dragged panel would land: in the middle of another they swap places,
// near a side it takes that half, and in a gap it fills the gap.
function landing(e, id) {
  const l = layout(), p = l.find(q => q.id === id), q = under(e); if (q && q.id === id) return null;
  if (q) {
    const r = panels.get(q.id).el.getBoundingClientRect(), fx = (e.clientX - r.left) / r.width, fy = (e.clientY - r.top) / r.height, near = [['l', fx], ['r', 1 - fx], ['t', fy], ['b', 1 - fy]].sort((a, b) => a[1] - b[1])[0], name = panelName(q), W4 = { l: 'Left of ', r: 'Right of ', t: 'Above ', b: 'Below ' };
    if (near[1] < .28) { const rest = without(l, id), n = beside(rest, p, q.id, near[0]); if (n) return { l: relink(n, l), say: W4[near[0]] + name }; }
    const n = swap(l, id, q.id); return n ? { l: n, say: 'Swap with ' + name } : { bad: `${p.w * p.h > q.w * q.h ? panelName(p) : name} wouldn’t fit there` };
  }
  const [x, y] = cellAt(e).map(Math.floor), rest = l.filter(z => z.id !== id), m = leastOf(p.type), end = deep(rest); if (x < 0 || x >= COLS24) return null;
  if (y >= Math.max(end, SCREEN)) { const n = without(l, id), at = Math.max(SCREEN, deep(n)), h = Math.max(8, m.h); return at + h > DEEP ? null : { l: relink([...n, { ...p, x: 0, y: at, w: COLS24, h }], l), say: 'A row of its own' }; }
  const g = y >= 0 && room(rest, x, y); if (!g || g.w < Math.min(m.w, p.w) || g.h < Math.min(m.h, p.h)) return null; return { l: [...rest, { ...p, ...g }], say: 'Fill this gap' };
}
const relink = (n, l) => n.map(p => ({ ...p, from: l.find(q => q.id === p.id).from })); // moving isn't removing
function ghost(rect, say, bad) {
  let d = $('#grid>.drop'); if (!rect && !bad) { if (d) d.remove(); return; } if (!d) { d = el('div', 'drop'); d.append(el('span')); $('#grid').append(d); } d.classList.toggle('bad', !!bad); d.firstChild.textContent = say; if (rect) { d.style.left = rect.x * (CELL.w + GAP) + 'px'; d.style.top = rect.y * (CELL.h + GAP) + 'px'; d.style.width = pxw(rect.w) + 'px'; d.style.height = pxh(rect.h) + 'px'; }
}
function lift(e, id) {
  if (e.button) return; const box = panels.get(id).el, x0 = e.clientX, y0 = e.clientY, s0 = $('#board').scrollTop; let up = false, to = null; e.currentTarget.focus({ preventScroll: true });
  follow1(e, m => {
    const b = $('#board'), r = b.getBoundingClientRect(); if (!up && Math.hypot(m.clientX - x0, m.clientY - y0) < 5) return; if (!up) { up = true; box.classList.add('lifted'); $('#board').classList.add('moving'); }
    if (m.clientY > r.bottom - 40) b.scrollTop += 12; else if (m.clientY < r.top + 40) b.scrollTop -= 12; box.style.transform = `translate(${m.clientX - x0}px,${m.clientY - y0 + b.scrollTop - s0}px) scale(.97)`;
    to = landing(m, id); if (!to) ghost(); else if (to.bad) { const q = under(m); ghost(q, to.bad, true); } else ghost(to.l.find(p => p.id === id), to.say);
  }, x => { box.style.transform = ''; box.classList.remove('lifted'); $('#board').classList.remove('moving'); ghost(); if (x && up && to) { if (to.l) change(to.l); else toast(to.bad); } });
}
function edge(e, id, side) {
  if (e.button) return; const l0 = layout(), [x0, y0] = cellAt(e), across = side === 'l' || side === 'r'; let l = null, was = 0;
  const show = n => { for (const s of n) panels.get(s.id).el.style.setProperty('--at', `${s.y + 1}/${s.x + 1}/span ${s.h}/span ${s.w}`); $('#grid').style.setProperty('--rows', Math.max(SCREEN, deep(n))); };
  follow1(e, m => { const [x, y] = cellAt(m), d = Math.round(across ? x - x0 : y - y0), k = d + (m.shiftKey ? .5 : 0); if (k === was) return; was = k; l = d ? pull(l0, id, side, d, m.shiftKey) : null; show(l || l0); requestAnimationFrame(() => wires(l || l0)); }, x => { if (x && l) change(l); else { show(l0); wires(); } });
}
function nudge(e, id) {
  if (e.target !== e.currentTarget) return; const s = { ArrowLeft: 'l', ArrowRight: 'r', ArrowUp: 't', ArrowDown: 'b' }[e.key], l = layout(), p = l.find(q => q.id === id);
  if (e.key === 'Delete') { e.preventDefault(); e.stopPropagation(); return dropPanel(id); } if (e.key === 'Enter') { e.preventDefault(); const r = e.currentTarget.getBoundingClientRect(), m = panelMenu(panels.get(id)); return openMenu(r.left + 20, r.top + 40, m.title, m.items, e.currentTarget); } if (!s) return; e.preventDefault(); e.stopPropagation();
  if (e.shiftKey) { const n = pull(l, id, s === 'l' || s === 'r' ? 'r' : 'b', s === 'l' || s === 't' ? -1 : 1) || pull(l, id, s === 'l' || s === 'r' ? 'l' : 't', s === 'l' || s === 't' ? -1 : 1); if (!n) toast('It can’t go further that way'); return change(n); }
  const mid = q => [q.x + q.w / 2, q.y + q.h / 2], [cx, cy] = mid(p), ok = l.filter(q => q !== p && (s === 'l' ? q.x + q.w <= p.x : s === 'r' ? q.x >= p.x + p.w : s === 't' ? q.y + q.h <= p.y : q.y >= p.y + p.h)).sort((a, b) => Math.hypot(mid(a)[0] - cx, mid(a)[1] - cy) - Math.hypot(mid(b)[0] - cx, mid(b)[1] - cy)); if (!ok.length) return toast('It’s at the edge');
  for (const q of ok) { const n = swap(l, id, q.id); if (n) return change(n); } toast('It wouldn’t fit there');
}

// ---------- links, drawn as lines ----------
function tie(from, to) { const l = layout(), b = l.find(q => q.id === to), a = from && l.find(q => q.id === from), why = a ? whyNot(l.map(q => q === b ? { ...q, from: null } : q), a, b) : ''; if (why) return toast(why); if (b.from === from) return; change(l.map(q => q === b ? { ...q, from: a ? a.id : null } : q)); toast(a ? `${panelName(b)} now follows what you pick in ${panelName(a)}` : `${panelName(b)} shows everything again`, undoBoard); }
function wire(a, b) { // between the sides that face each other
  const level = meet(a.y, a.y + a.h, b.y, b.y + b.h) > 40, right = b.x >= a.x + a.w - 20, down = b.y > a.y, out = level ? [right ? 1 : -1, 0] : [0, down ? 1 : -1], end = (r, [dx, dy]) => [r.x + r.w * (1 + dx) / 2, r.y + r.h * (1 + dy) / 2];
  const [x0, y0] = end(a, out), [x1, y1] = end(b, out.map(v => -v)), k = Math.max(24, Math.hypot(x1 - x0, y1 - y0) * .4), [dx, dy] = out.map(v => v * k); return { d: `M${x0} ${y0}C${x0 + dx} ${y0 + dy} ${x1 - dx} ${y1 - dy} ${x1} ${y1}`, mx: (x0 + x1) / 2, my: (y0 + y1) / 2, x1, y1 };
}
const rectOf = p => ({ x: p.x * (CELL.w + GAP), y: p.y * (CELL.h + GAP), w: pxw(p.w), h: pxh(p.h) });
function wires(l = layout()) {
  let w = $('#wires'); if (!S.arranging) return; if (!w) { w = el('div'); w.id = 'wires'; } $('#grid').append(w); w.replaceChildren(); const s = document.createElementNS(NS, 'svg'); w.append(s);
  for (const b of l) { const a = l.find(q => q.id === b.from); if (!a) continue; const v = wire(rectOf(a), rectOf(b)); s.append(path(v.d, ''), dot(v.x1, v.y1)); const kinds = TYPES[a.type].gives.filter(k => takesOf(b).includes(k)).map(k => KIND4[k].replace(/^an? /, '')), c = btn('wcut', '', () => tie(null, b.id)); add(c, el('span', '', cap(kinds.join(' or '))), svg(CROSS, 1.8)); c.title = 'Remove this link'; c.setAttribute('aria-label', `Stop ${panelName(b)} following ${panelName(a)}`); c.style.left = v.mx + 'px'; c.style.top = v.my + 'px'; w.append(c); }
}
function path(d, cls) { const p = document.createElementNS(NS, 'path'); p.setAttribute('d', d); p.setAttribute('class', cls); return p; }
function dot(x, y) { const c = document.createElementNS(NS, 'circle'); c.setAttribute('cx', x); c.setAttribute('cy', y); c.setAttribute('r', 5); return c; }
function draw1(e, id) {
  if (e.button) return; const l = layout(), a = l.find(q => q.id === id), free = b => l.map(q => q.id === b.id ? { ...q, from: null } : q), svgEl = $('#wires svg'), line = path('', 'new'), say = el('span', 'wsay'); svgEl.append(line); $('#wires').append(say); let to = null;
  for (const b of l) if (b.id !== id) panels.get(b.id).el.classList.add(whyNot(free(b), a, b) ? 'cant' : 'can');
  follow1(e, m => { const g = $('#grid').getBoundingClientRect(), x = m.clientX - g.left, y = m.clientY - g.top, r = rectOf(a), x0 = r.x + r.w, y0 = r.y + r.h / 2, k = Math.max(40, Math.abs(x - x0) * .4); line.setAttribute('d', `M${x0} ${y0}C${x0 + k} ${y0} ${x - k} ${y} ${x} ${y}`); const b = under(m); to = b && b.id !== id ? b : null; const why = to && whyNot(free(to), a, to); for (const p of panels.values()) p.el.classList.toggle('aim', !!to && !why && p.id === to.id); say.textContent = !to ? 'Drop it on a panel' : why || `${panelName(to)} will follow ${panelName(a)}`; say.classList.toggle('bad', !!why); say.style.left = x + 16 + 'px'; say.style.top = y + 14 + 'px'; },
    x => { for (const p of panels.values()) p.el.classList.remove('can', 'cant', 'aim'); line.remove(); say.remove(); if (x && to) tie(id, to.id); });
}
