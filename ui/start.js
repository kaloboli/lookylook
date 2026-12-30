'use strict';
// ---------- the welcome screen, and going to and from the mini window ----------
// Two ways to have LookyLook: this window, or a small one on top of everything that
// the recorder draws itself (internal/mini). The server says when to ask.
const starting = on => root.classList.toggle('starting', on);
async function keepMode(what, ask) { await api('/api/mode', { what, on: !!ask }); S.set.mode = what; S.set.ask = !!ask; }
// The mini window shows up by itself as soon as this one is gone.
async function goMini(ask = S.set.ask) { try { await keepMode('mini', ask); if (host) tell('close'); else window.close(); return true; } catch (e) { toast(e.message); return false; } }

const shape = (p, tag, a) => { const e = document.createElementNS('http://www.w3.org/2000/svg', tag); for (const k in a) e.setAttribute(k, a[k]); p.append(e); return e; };
function picture(w, h) { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); s.setAttribute('viewBox', `0 0 ${w} ${h}`); s.setAttribute('aria-hidden', 'true'); return s; }
// the last minute of a reading as a path, from real seconds as soon as there are some
function trail(of, x, y, w, h, top) {
  const l = S.ring.slice(-60).map(t => Math.max(0, of(t) || 0)); if (l.length < 2) return `M${x} ${y + h}h${w}`; const m = top || Math.max(...l) * 1.15 || 1;
  return l.map((v, i) => `${i ? 'L' : 'M'}${(x + i / (l.length - 1) * w).toFixed(1)} ${(y + h * (1 - Math.min(1, v / m))).toFixed(1)}`).join('');
}
function fullPicture() {
  const p = el('span', 'pic'), s = picture(320, 200), rect = (x, y, w, h, r, fill) => shape(s, 'rect', { x, y, width: w, height: h, rx: r, style: `fill:${fill}` }); p.append(s);
  rect(20, 20, 280, 160, 12, 'var(--panel)'); rect(32, 31, 46, 5, 2.5, 'var(--line2)'); shape(s, 'circle', { cx: 287, cy: 33.5, r: 3, style: 'fill:var(--ok)' });
  [['c', t => t.c, 100], ['g', t => t.g, 100], ['n', t => Math.max(t.ni, t.no), 0]].forEach(([c, of, top], i) => {
    const y = 50 + i * 24; rect(32, y + 6, 24, 4, 2, 'var(--line2)'); const d = trail(of, 66, y, 222, 17, top);
    shape(s, 'path', { d: d + `L288 ${y + 17}L66 ${y + 17}Z`, style: `fill:var(--r-${c});opacity:.18` }); shape(s, 'path', { d, style: `fill:none;stroke:var(--r-${c});stroke-width:1.5;stroke-linejoin:round` });
  });
  for (let i = 0; i < 3; i++) { const x = 32 + i * 87.3; rect(x, 128, 81, 40, 8, 'var(--raise)'); for (let j = 0; j < 2; j++) { rect(x + 9, 139 + j * 13, [40, 30, 46, 26, 36, 42][i * 2 + j], 4, 2, 'var(--line2)'); rect(x + 62, 139 + j * 13, 10, 4, 2, `var(--r-${'cgdpnm'[i * 2 + j]})`); } }
  return p;
}
function miniPicture() {
  const p = el('span', 'pic'), s = picture(320, 200), g = shape(shape(s, 'defs', {}), 'linearGradient', { id: 'dusk', x2: 0, y2: 1 }); p.append(s); // somebody else's game
  for (const [o, c] of [[0, '#26345c'], [.55, '#7c5a86'], [1, '#c98a86']]) shape(g, 'stop', { offset: o, 'stop-color': c });
  shape(s, 'rect', { width: 320, height: 200, fill: 'url(#dusk)' }); shape(s, 'circle', { cx: 92, cy: 104, r: 19, fill: '#f3cdb0', opacity: .9 });
  shape(s, 'path', { d: 'M0 142L44 104 78 132 122 90 170 138 214 112 262 146 320 118V200H0Z', fill: '#3d3a63' }); shape(s, 'path', { d: 'M0 172L60 146 118 168 176 144 240 172 320 150V200H0Z', fill: '#23233f' });
  const t = S.last || {}, box = el('span', 'tiny'), pg = t.t ? inet(t) : -2; box.append(add(el('span'), el('i'), 'Smooth'));
  for (const [n, c, v, of, top] of [['CPU', 'c', pct(t.c || 0), x => x.c, 100], ['GPU', 'g', pct(t.g || 0), x => x.g, 100], ['Ping', 'x', pg >= 0 ? ms(pg) : '–', x => inet(x), 0]]) { const l = picture(40, 13); shape(l, 'path', { d: trail(of, 0, 1.5, 40, 10, top), style: `fill:none;stroke:var(--r-${c});stroke-width:1.4;stroke-linejoin:round` }); box.append(add(el('span'), el('span', '', n), l, el('b', '', v))); }
  p.append(box); return p;
}
function welcome() {
  const box = $('#start'), b = el('div', 'greet'), logo = el('img'), ask = el('button', 'sw'), label = add(el('label', 'ask'), ask, 'Ask me every time it starts'), pics = el('div', 'pics'); logo.src = 'icon.png'; logo.alt = ''; logo.width = logo.height = 52;
  ask.setAttribute('role', 'switch'); ask.setAttribute('aria-checked', String(!!S.set.ask)); ask.onclick = () => ask.setAttribute('aria-checked', String(ask.getAttribute('aria-checked') !== 'true')); const often = () => ask.getAttribute('aria-checked') === 'true';
  const way = (pic, name, note, fn) => { const w = btn('way', '', async () => { for (const x of pics.children) x.disabled = true; if (!await fn()) { for (const x of pics.children) x.disabled = false; w.focus(); } }); return add(w, pic, el('b', '', name), el('small', '', note)); };
  add(pics, way(fullPicture(), 'Normal', 'Everything, in a window', async () => {
    try { await keepMode('full', often()); } catch (e) { toast(e.message); return false; }
    starting(false); box.replaceChildren(); history.replaceState(null, '', location.pathname + location.hash); if (S.set.bare) location.href = '/bare.html'; else route(); return true;
  }), way(miniPicture(), 'Mini', 'Key numbers, always on top', () => goMini(often())));
  box.onkeydown = e => { const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: 0, ArrowUp: 0 }[e.key]; if (d != null) { e.preventDefault(); pics.children[d].focus(); } e.stopPropagation(); }; // the Board's own keys wait
  box.replaceChildren(add(b, logo, el('h1', '', 'How do you want LookyLook?'), pics, label)); starting(true); pics.children[S.set.mode === 'mini' ? 1 : 0].focus();
}
{ const b = $('#frame [data-do=mini]'); if (host) b.onclick = () => { b.blur(); goMini(); }; }
