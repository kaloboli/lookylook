'use strict';
// ---------- changing the looks: one panel beside the real Board ----------
// The Board is the preview, so nothing here has to be drawn twice. Five parts,
// one at a time. A window style and a set of chart colours are picked the same
// way: a sheet of dots, one row for each kind. The sliders wait behind Adjust.
S.styling = null; // the part being changed
const PARTS = [['window', 'Window'], ['charts', 'Charts'], ['icons', 'Icons'], ['readings', 'Readings'], ['font', 'Font']], DOTS = new Map(), before = [];
let laneAt = 'c', adjusting = false;

// Every choice as one thing, so Undo takes back whatever was changed last.
const looksNow = () => JSON.stringify({ theme: lookNow(), charts: chartsNow(), mode: modeNow(), icons: iconsNow(), amounts: amountsNow(), font: fontNow(), mine: store('mine') || {}, mycharts: store('mycharts') || {} });
function putLooks(s) {
  const o = JSON.parse(s); for (const k of ['mine', 'mycharts', 'charts', 'icons', 'amounts']) store(k, o[k]); root.dataset.icons = o.icons; root.dataset.amounts = o.amounts;
  store('theme', o.theme); store('mode', o.mode); root.dataset.theme = o.theme; mineCss(); font(o.font); // font ends in theme(), which draws everything again
}
function step(fn) { const was = looksNow(); fn(); if (looksNow() !== was) before.push(was); if (before.length > 60) before.shift(); styler(); }
function undoLooks() { if (before.length) { putLooks(before.pop()); styler(); } }

function restyle(part = 'window', lane) {
  if (!part) { if (!S.styling) return false; S.styling = null; adjusting = false; $('#restyle').hidden = true; document.body.classList.remove('styling'); return true; }
  if (!S.styling) before.length = 0; if (part !== S.styling) adjusting = false; if (lane) laneAt = lane;
  closeExplain(); closePick(); S.styling = part; $('#restyle').hidden = false; document.body.classList.add('styling'); if (S.page !== 'board') go('board'); arrange(false); styler(); return true;
}

// ---------- the sheet of dots ----------
// A dot is painted from the hues it stands for, cheaply, once.
const vis = (h, k, kind) => STYLE.oklch(kind === 'pastel' || kind === 'soft' ? .85 : kind === 'muted' ? .66 : .68, { pastel: .10, soft: .11, muted: .08 }[kind] ?? .19 * k, h);
function dotPaint(kind, hues, k, chart) {
  const key = [kind, k, chart, ...hues].join(); if (DOTS.has(key)) return DOTS.get(key); if (DOTS.size > 200) DOTS.clear(); const [a, b] = hues.map(h => vis(h, k, kind)), dim = STYLE.oklch(.36, .14 * k, hues[0]); let v;
  if (chart && hues.length === 7) { const c = hues.map(h => vis(h, k, kind)); v = `conic-gradient(${c.map((x, i) => `${x} ${i / 7 * 360}deg ${(i + 1) / 7 * 360}deg`).join(',')})`; }
  else if (kind === 'duo') v = `linear-gradient(135deg,${a} 50%,${b} 50%)`;
  else if (kind === 'gradient' || kind === 'blend') v = `linear-gradient(135deg,${a},${b})`;
  else if (kind === 'glass') v = `radial-gradient(circle at 32% 26%,#fffc 0 9%,#fff0 34%),linear-gradient(135deg,${a},${b})`;
  else if (kind === 'metal') v = `linear-gradient(135deg,${STYLE.oklch(.62, .09 * k, hues[0])},${STYLE.oklch(.93, .05 * k, hues[0])} 46%,${STYLE.oklch(.60, .09 * k, hues[0])})`;
  else if (kind === 'mono') v = `linear-gradient(135deg,${a} 50%,${dim} 50%)`; else v = a;
  DOTS.set(key, v); return v;
}
function dotFor(id, name, paint, on, pick) {
  const b = btn('dot', '', () => { if (!on) step(() => pick(id)); }); b.style.setProperty('--dot', paint); b.title = name; b.setAttribute('role', 'radio'); b.setAttribute('aria-label', name); b.setAttribute('aria-checked', String(on)); b.dataset.dot = id; b.tabIndex = on ? 0 : -1; return b;
}
function sheet(name, rows) { // rows: kind, [dots]
  const g = el('div', 'sheet'); g.setAttribute('role', 'radiogroup'); g.setAttribute('aria-label', name); for (const [n, l] of rows) { g.append(el('span', '', n), add(el('div', 'dots'), ...l)); }
  if (!g.querySelector('[tabindex="0"]')) g.querySelector('.dot').tabIndex = 0;
  g.onkeydown = e => { // left and right along a row and on to the next, up and down between the kinds
    const all = [...g.querySelectorAll('.dot')], i = all.indexOf(e.target), rows = [...g.querySelectorAll('.dots')], r = rows.indexOf(e.target.parentNode); if (i < 0) return; const c = [...rows[r].children].indexOf(e.target), hop = d => { const q = rows[(r + d + rows.length) % rows.length].children; return q[Math.min(c, q.length - 1)]; };
    const to = { ArrowRight: () => all[(i + 1) % all.length], ArrowLeft: () => all[(i - 1 + all.length) % all.length], ArrowDown: () => hop(1), ArrowUp: () => hop(-1) }[e.key]; if (!to) return; e.preventDefault(); e.stopPropagation(); const t = to(), id = t.dataset.dot; t.click(); const n = $(`#restyle [data-dot="${id}"]`); if (n) n.focus();
  }; return g;
}
// What is chosen, by name, with its sliders folded away behind Adjust.
function chosen(name, about, sliders) {
  const d = el('div', 'chosen'), h = add(el('div', 'chh'), add(el('span'), el('b', '', name), el('small', '', about))); if (sliders) { const a = btn('ghost', adjusting ? 'Hide' : 'Adjust', () => { adjusting = !adjusting; styler(); }); a.setAttribute('aria-expanded', String(adjusting)); a.dataset.adjust = ''; h.append(a); } d.append(h); if (sliders && adjusting) d.append(sliders()); return d;
}
const NOTE = 'Orange is missing because it always means lag.', keeps = (own, had, name) => (own ? '' : `Dragging makes this your own ${name}${had ? ' and replaces the one you had' : ''}. `) + NOTE;

function windowPart() {
  const now = lookNow(), kind = kindOf(now), mine = store('mine') || {}, own = now.startsWith('mine-'), rows = Object.entries(STYLE.KINDS).map(([k, v]) => [v.name, [
    ...STYLE.PRESETS[k].map(([id, n, a, b, s]) => dotFor(`${k}-${id}`, n, dotPaint(k, v.two ? [a, b] : [a], s), now === `${k}-${id}`, theme)),
    ...(mine[k] ? [ownDot(`mine-${k}`, v.name, dotPaint(k, v.two ? [mineOf(k).a, mineOf(k).b] : [mineOf(k).a], mineOf(k).k), now === `mine-${k}`, id => { mineCss(k); theme(id); })] : [])]]);
  rows.push(['For reading', [dotFor('contrast', 'High contrast', 'linear-gradient(135deg,#fff 50%,#000 50%)', now === 'contrast', theme)]]);
  if (kind === 'contrast') return [sheet('Window style', rows), chosen('High contrast', 'Black and white, as clear as it gets')];
  const p = own ? null : STYLE.PRESETS[kind].find(x => `${kind}-${x[0]}` === now), m = own ? mineOf(kind) : { a: p[2], b: p[3], k: p[4] }, K = STYLE.KINDS[kind], id = 'mine-' + kind;
  const sliders = () => {
    const was = looksNow(), box = el('div', 'diy2'), drag = () => { store('mine', { ...(store('mine') || {}), [kind]: m }); store('theme', id); root.dataset.theme = id; root.dataset.kind = kind; mineCss(kind); dye(root); frameTone(); if (S.page === 'board') paint(); }, done = () => { if (looksNow() !== was) before.push(was); theme(id); };
    add(box, slider(K.two ? 'First colour' : 'Colour', 'a', m, () => m.a, h => { m.a = h; }, drag, done), K.two ? slider('Second colour', 'b', m, () => m.b, h => { m.b = h; }, drag, done) : null, slider('Strength', 'k', m, null, null, drag, done), el('small', '', keeps(own, mine[kind], K.name.toLowerCase()))); return box;
  };
  return [sheet('Window style', rows), chosen(own ? 'Your own' : p[1], K.name, sliders)];
}
const ownDot = (...a) => { const [id, name, paint, on, pick] = a, d = dotFor(id, 'Your own ' + name.toLowerCase(), paint, on, pick); d.classList.add('own'); d.append(svg('M10.300 3.200l2.500 2.500-7 7H3.300v-2.500z', 1.7)); return d; };

function chartsPart() {
  const now = chartsNow(), auto = now === 'auto', mine = store('mycharts') || {}, own = now.startsWith('mine-'), kind = auto ? STYLE.pairFor(kindOf(lookNow())).kind : hueKind(now), sw = el('button', 'sw'); sw.setAttribute('role', 'switch'); sw.setAttribute('aria-checked', String(auto)); sw.setAttribute('aria-label', 'Follow the window');
  sw.onclick = () => step(() => charts(auto ? `${kind}-spectrum` : 'auto')); const follow = add(el('div', 'follow'), add(el('span'), el('b', '', 'Follow the window'), el('small', '', 'Charts change along with the window style')), sw);
  const rows = Object.entries(STYLE.HUES).map(([k, v]) => [v.name, [...STYLE.CHARTS[k].map(([id, n, h, s]) => dotFor(`${k}-${id}`, n, dotPaint(k, h, s, 1), now === `${k}-${id}`, charts)), ...(mine[k] ? [ownDot(`mine-${k}`, v.name, dotPaint(k, myCharts(k).h, myCharts(k).k, 1), now === `mine-${k}`, charts)] : [])]]);
  if (auto) return [follow, sheet('Chart colours', rows)];
  const p = own ? null : STYLE.CHARTS[kind].find(x => `${kind}-${x[0]}` === now), m = own ? myCharts(kind) : { h: p[2].slice(), k: p[3] }, K = STYLE.HUES[kind], id = 'mine-' + kind, seven = K.of === 7;
  const sliders = () => {
    const was = looksNow(), box = el('div', 'diy2'), drag = () => { store('mycharts', { ...(store('mycharts') || {}), [kind]: { h: m.h, k: m.k } }); store('charts', id); dye(root); if (S.page === 'board') { paint(); drawDay(); } }, done = () => { if (looksNow() !== was) before.push(was); theme(lookNow()); };
    if (seven) { // one slider, for the reading that is picked here or clicked on the Board
      const l = el('div', 'which'); l.setAttribute('role', 'group'); l.setAttribute('aria-label', 'Reading'); STYLE.LANE.forEach(([n, what]) => { const b = btn('', what, () => { laneAt = n; styler(); }), i = el('i'); i.style.background = `var(--r-${n})`; b.prepend(i); b.dataset.lane = n; b.setAttribute('aria-pressed', String(n === laneAt)); l.append(b); }); box.append(l);
      const i = STYLE.LANE.findIndex(x => x[0] === laneAt); box.append(slider(STYLE.LANE[i][1], 'h' + i, m, () => m.h[i], h => { m.h[i] = h; }, drag, done));
    } else for (let i = 0; i < K.of; i++) box.append(slider(K.of === 1 ? 'Colour' : i ? 'Second colour' : 'First colour', 'h' + i, m, () => m.h[i], h => { m.h[i] = h; }, drag, done));
    add(box, slider(seven ? 'Strength of all' : 'Strength', 'hk', m, null, null, drag, done), el('small', '', keeps(own, mine[kind], K.name.toLowerCase()))); return box;
  };
  return [follow, sheet('Chart colours', rows), chosen(own ? 'Your own' : p[1], K.name, sliders)];
}
const inStep = fn => v => step(() => fn(v)); // radios() says what was picked in a toast with an undo of its own; here the panel shows both
function tiles(cls, name, list, now, tile, pick) { const g = radios(cls, name, list, now, tile, inStep(pick)); for (const b of g.children) b.onclick = () => { if (b.dataset.pick !== now) step(() => pick(b.dataset.pick)); }; return g; }
function fontPart() {
  const have = S.fonts || [], fl = FONTS.filter(f => !f[0] || f[0] === 'B612' || have.includes(f[0])), now = fontNow(), sel = el('select', 'ftsel'); sel.setAttribute('aria-label', 'Any other font on this PC'); needFonts();
  sel.append(new Option(have.length ? 'Any other on this PC' : 'Reading the fonts on this PC', '')); for (const f of have) if (!fl.some(x => x[0] === f)) sel.append(new Option(f, f, false, f === now)); sel.classList.toggle('on', !!now && !fl.some(f => f[0] === now)); sel.onchange = () => { if (sel.value) step(() => font(sel.value)); };
  return [tiles('ftgrid', 'Font', fl, now, fontTile, font), sel];
}
function needFonts() { if (S.fonts) return; S.fonts = []; api('/api/fonts').then(l => { S.fonts = l || []; if (S.styling === 'font') styler(); }).catch(() => { }); }

// ---------- the panel ----------
function styler() {
  const p = $('#restyle'); if (!S.styling) return; const a = p.contains(document.activeElement) && document.activeElement, at = a && ['dot', 'slide', 'part', 'pick', 'lane', 'mode', 'adjust'].filter(k => a.dataset[k] != null).map(k => `[data-${k}="${a.dataset[k]}"]`)[0], y = $('.rsb') ? $('.rsb').scrollTop : 0;
  const un = btn('ghost', 'Undo', undoLooks), tabs = seg(PARTS, S.styling, v => restyle(v), 'What to change'), day = seg(MODES.map(([k, n]) => [k, k === 'system' ? 'As Windows' : n]), modeNow(), m => step(() => theme(lookNow(), m)), 'Dark or light'); un.disabled = !before.length;
  [...tabs.children].forEach((b, i) => { b.dataset.part = PARTS[i][0]; }); [...day.children].forEach((b, i) => { b.dataset.mode2 = MODES[i][0]; });
  const body = add(el('div', 'rsb'), ...({ window: windowPart, charts: chartsPart, icons: () => [tiles('icgrid', 'Icons', ICONS, iconsNow(), iconTile, icons)], readings: () => [tiles('amgrid', 'Readings', AMOUNTS, amountsNow(), amountTile, amounts)], font: fontPart }[S.styling]()));
  p.replaceChildren(add(el('header'), el('h2', '', 'Looks'), un, btn('solid', 'Done', () => restyle(null))), day, tabs, body, el('small', 'rsh', 'You can also click a chart, an icon or a number on the Board.')); body.scrollTop = y; if (at) { const e = p.querySelector(at); if (e) e.focus({ preventScroll: true }); }
}
// While the panel is open, a click on a chart, an icon or a number on the Board opens its part instead of doing its usual job.
function pointed(t) {
  if (!S.styling || S.page !== 'board' || !t.closest || !t.closest('#grid') || t.closest('#tools,header')) return null; const lane = t.closest('#labels .lane'), ic = t.closest('.ic');
  if (ic && ic.querySelector('svg.art')) return ['icons', ic]; const amt = t.closest('.amt'); if (amt) return ['readings', amt]; if (lane) return ['charts', lane, (LANES[lane.dataset.lane] || {}).res || 'x']; const c = t.closest('#plot,.cplot,#daywrap'); return c ? ['charts', c] : null;
}
for (const k of ['pointerdown', 'pointerup', 'click']) document.addEventListener(k, e => {
  const p = pointed(e.target); if (!p || e.button) return; e.preventDefault(); e.stopPropagation(); if (k !== 'click') return; let lane = p[2];
  if (p[1].id === 'plot') { const y = e.clientY - plot.getBoundingClientRect().top, s = spots.find(s => y >= s.y && y < s.y + s.h); if (s) lane = LANES[s.k].res || 'x'; }
  restyle(p[0], lane); if (lane && chartsNow() !== 'auto') { adjusting = true; styler(); }
}, true);

// Settings, Looks: what is on now, and the way in.
function looksBox() {
  const b = el('div', 'box looks'), l = lookNow(), c = chartsNow(), nameOf = (list, v) => (list.find(x => x[0] === v) || [, 'Your own'])[1], bare = el('button', 'sw'), t = lookTile(l, ''); bare.setAttribute('role', 'switch'); bare.setAttribute('aria-checked', String(!!S.set.bare)); bare.setAttribute('aria-label', 'Bare'); bare.onclick = () => goBare(!S.set.bare);
  t.onclick = () => restyle('window'); t.removeAttribute('role'); t.removeAttribute('aria-checked'); t.tabIndex = 0; t.setAttribute('aria-label', 'Change the looks'); t.lastChild.remove(); const said = { window: nameOf(LOOKS, l), charts: c === 'auto' ? 'Follow the window' : nameOf(ALLCHARTS, c), icons: nameOf(ICONS, iconsNow()), readings: nameOf(AMOUNTS, amountsNow()), font: fontNow() || 'From the theme' };
  const list = el('div', 'nowon'); for (const [k, n] of PARTS) { const r = btn('', '', () => restyle(k)); add(r, el('span', '', n), el('b', '', said[k]), svg(GLYPH.chev, 1.8, 'chev')); list.append(r); }
  return add(b, add(el('div', 'lkh lkmode'), el('h2', '', 'Dark or light'), seg(MODES, modeNow(), setMode, 'Dark or light')), add(el('div', 'nowbox'), t, list), add(el('div', 'lkh lkbare'), el('h2', '', 'Bare'), bare, el('span', 'fine2', 'The Board as plain text, for the least memory. Every other page and your style stay')));
}
