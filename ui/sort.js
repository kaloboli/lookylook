'use strict';
// ---------- sorting: one way to do it, in every table ----------
// Click a column name for the direction people usually want first (highest,
// newest, worst, A to Z), and again to turn it round. The mark on the left
// brings back the order LookyLook chose. Rows without a value always go last.
const sorts = store('sorts') || {};
const SAY = { num: ['highest first', 'lowest first'], text: ['A to Z', 'Z to A'], time: ['newest first', 'oldest first'], state: ['worst first', 'best first'] };
const sortOf = t => sorts[t] || null;
function sortTo(t, k, dir) { if (k) sorts[t] = [k, dir]; else delete sorts[t]; store('sorts', sorts); }

// cols: { k: key, t: words, kind: num text time state, of: row => value, cls, sw: colour mark, tip }; one without `of` can't be sorted
function sortHead(t, cols, cls, redraw, room = true) {
  const h = el('div', cls), now = sortOf(t), act = (k, d) => { sortTo(t, k, d); const from = document.activeElement && document.activeElement.dataset.col; redraw(); if (from) { const b = document.querySelector(`[data-table="${t}"] [data-col="${from}"]`); b && b.focus({ preventScroll: true }); } };
  h.dataset.table = t; const back = btn('sback', '', () => act(null)); back.append(svg(GLYPH.back, 1.7)); back.title = 'Back to the usual order'; back.setAttribute('aria-label', back.title); back.hidden = !now;
  if (room) h.append(add(el('span', 'sroom'), back));
  for (const c of cols) {
    if (!c.of) { const s = el('span', c.cls || '', c.t); if (c.tip) s.title = c.tip; h.append(s); continue; }
    const on = now && now[0] === c.k ? now[1] : 0, say = SAY[c.kind], b = btn('scol ' + (c.cls || '') + (on ? ' on' : ''), '', () => act(c.k, on ? -on : 1)), name = c.t.charAt(0) + c.t.slice(1);
    b.dataset.col = c.k; if (c.sw) b.append(swatch(c.sw)); const arrow = svg(GLYPH.up, 1.9, 'sarr' + ((c.kind === 'text') === (on >= 0) ? '' : ' dn')); add(b, el('span', '', name), arrow);
    b.title = (c.tip ? c.tip + ' ' : '') + 'Sort ' + say[on === 1 ? 1 : 0]; b.setAttribute('aria-label', name + (on ? ', sorted ' + say[on === 1 ? 0 : 1] : '') + '. Sort ' + say[on === 1 ? 1 : 0]);
    ctx(b, () => ({ title: { text: name }, items: [{ t: cap(say[0]), on: on === 1, fn: () => act(c.k, 1) }, { t: cap(say[1]), on: on === -1, fn: () => act(c.k, -1) }, SEP, { t: 'Back to the usual order', off: now ? '' : 'It’s in the usual order', fn: () => act(null) }, SEP, { t: 'Change how readings look', fn: () => go('settings', 'look') }] }));
    if (!room && c === cols[0]) h.append(add(el('span', 'scell'), b, back)); else h.append(b);
  }
  return h;
}
// sorted gives the rows in the chosen order, or as they came
function sorted(t, cols, list) {
  const now = sortOf(t), c = now && cols.find(x => x.k === now[0] && x.of); if (!c) return list;
  const none = v => v == null || v === '' || Number.isNaN(v), d = c.kind === 'text' ? now[1] : -now[1], word = new Intl.Collator('en', { numeric: true, sensitivity: 'base' });
  return list.map((x, i) => [c.of(x), i, x]).sort((a, b) => none(a[0]) || none(b[0]) ? none(a[0]) - none(b[0]) || a[1] - b[1] : d * (c.kind === 'text' ? word.compare(a[0], b[0]) : a[0] - b[0]) || a[1] - b[1]).map(x => x[2]);
}
