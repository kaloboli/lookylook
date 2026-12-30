'use strict';
// ---------- styles: six kinds, five presets each and one of your own (style.js, themes.css), dark and light, and the optics of glass ----------
// Styles come in kinds (style.js), five presets each and one to make yourself. High contrast stands apart.
const LOOKS = [...Object.entries(STYLE.PRESETS).flatMap(([kind, l]) => l.map(([id, name]) => [`${kind}-${id}`, name, kind])), ['contrast', 'High contrast', 'contrast']];
const kindOf = v => v === 'contrast' ? v : v.replace(/^mine-/, '').split('-')[0], known = v => v.startsWith('mine-') ? kindOf(v) in STYLE.KINDS : LOOKS.some(l => l[0] === v);
const MODES = [['system', 'Same as Windows'], ['dark', 'Dark'], ['light', 'Light']], root = document.documentElement, daylight = matchMedia('(prefers-color-scheme:light)');
// Our own window has no title bar: the page draws its buttons, and tells the frame which colour to be.
const host = window.chrome && chrome.webview, tell = s => { if (host) host.postMessage(s); }, frameTone = () => tell('tone ' + css('--page').slice(1) + ' ' + root.dataset.mode);
if (host) {
  const f = $('#frame'); f.hidden = false; for (const b of f.querySelectorAll('button')) b.onclick = () => { b.blur(); tell(b.dataset.do); };
  f.firstChild.onpointerdown = e => { if (!e.button) tell('stretch'); };
  host.addEventListener('message', e => { const big = e.data === 'maximised'; root.classList.toggle('filled', big); const b = $('[data-do=maximise]'); b.title = big ? 'Restore' : 'Maximise'; b.setAttribute('aria-label', b.title); }); tell('hello');
}
const lookNow = () => { const v = root.dataset.theme; return known(v) ? v : FIRST; }, FIRST = 'mono-cobalt';
// The one you make yourself: two hues and a strength for each kind, worked out here with the presets' own recipe.
const mineOf = kind => ({ a: STYLE.PRESETS[kind][1][2], b: STYLE.PRESETS[kind][1][3], k: 1, ...(store('mine') || {})[kind] });
function mineCss(only) {
  let e = $('#mine'); if (!e) { e = document.createElement('style'); e.id = 'mine'; document.head.append(e); }
  const now = root.dataset.theme, of = k => { const m = mineOf(k); return [true, false].map(d => STYLE.css('mine-' + k, k, m.a, m.b, m.k, d)).join(''); };
  e.textContent = [...new Set([only, kindOf(now)])].filter(k => k in STYLE.KINDS).map(of).join('');
  if (now.startsWith('mine-')) store('minecss', of(kindOf(now))); // early.js puts it back before anything is drawn
}

// ---------- the colours of the charts and readings ----------
// A choice of their own, whatever the window looks like. 'auto' leaves them to the window's style (themes.css).
const chartsNow = () => { const v = store('charts') || 'auto'; return v === 'auto' || hueKind(v) in STYLE.HUES && (v.startsWith('mine-') || STYLE.chartOf(v)) ? v : 'auto'; }, hueKind = id => id.replace(/^mine-/, '').split('-')[0];
const myCharts = kind => { const p = STYLE.CHARTS[kind][kind === 'mono' ? 1 : 0], m = (store('mycharts') || {})[kind] || {}; return { kind, h: (m.h || p[2]).slice(), k: m.k ?? p[3] }; };
const plain = dark => dark ? { panels: ['#000000'], lag: '#ff7a2b' } : { panels: ['#ffffff'], lag: '#cb4700' }, walls = new Map(); // high contrast's card and its orange
function wallOf(id, dark) {
  const kind = kindOf(id); if (!(kind in STYLE.KINDS)) return plain(dark);
  const own = id.startsWith('mine-'), m = own ? mineOf(kind) : 0, p = own ? [m.a, m.b, m.k] : STYLE.PRESETS[kind].find(x => `${kind}-${x[0]}` === id).slice(2), key = [kind, dark, ...p].join(); let w = walls.get(key);
  if (!w) { const { v, panels } = STYLE.make(kind, ...p, dark); if (walls.size > 40) walls.clear(); walls.set(key, w = { panels, lag: v.lag }); } return w;
}
// Gives an element, the whole page or a preview, the chosen chart colours, worked out for the window style behind them.
function dye(e, look = lookNow(), id = chartsNow()) {
  const c = id === 'auto' ? null : id.startsWith('mine-') ? myCharts(hueKind(id)) : STYLE.chartOf(id), v = c && STYLE.hues(c, wallOf(look, isDark()), isDark());
  for (const [n] of STYLE.LANE) v ? e.style.setProperty('--r-' + n, v['r-' + n]) : e.style.removeProperty('--r-' + n);
}
function charts(id) { store('charts', id); theme(lookNow()); }
const ALLCHARTS = Object.entries(STYLE.CHARTS).flatMap(([kind, l]) => l.map(([id, name]) => [`${kind}-${id}`, name, kind]));
function nextCharts(d) {
  const was = chartsNow(), all = [['auto', 'The style picks the chart colours'], ...ALLCHARTS], own = was.startsWith('mine-'), i = own ? all.findLastIndex(l => l[2] === hueKind(was)) + (d < 0) : all.findIndex(l => l[0] === was), n = all[(i + d + all.length) % all.length];
  charts(n[0]); toast(n[0] === 'auto' ? n[1] : `${STYLE.HUES[n[2]].name}: ${n[1]}`, () => charts(was));
}

const modeNow = () => { const m = store('mode'); return MODES.some(x => x[0] === m) ? m : 'dark'; }, isDark = () => root.dataset.mode !== 'light';
function theme(v, m) {
  if (m) store('mode', m); m = modeNow(); root.dataset.theme = v; root.dataset.kind = kindOf(v); root.dataset.mode = m === 'system' ? (daylight.matches ? 'light' : 'dark') : m; store('theme', v); dye(root); { const e = $('meta[name=theme-color]'); if (e) e.content = css('--page'); } frameTone(); optics(); styler(); dressMini();
  if (!S.last) return; if (S.page === 'board') { paint(); drawDay(); side(); lagList(); lookList(); } else if (S.page === 'settings') { const y = $('#page').scrollTop, a = document.activeElement, at = a && (a.dataset.look ? `[data-look="${a.dataset.look}"]` : a.dataset.hue ? `[data-hue="${a.dataset.hue}"]` : a.dataset.slide && `[data-slide=${a.dataset.slide}]`); settingsPage(); $('#page').scrollTop = y; const e = at && $(at); if (e) e.focus({ preventScroll: true }); } else route(true);
}
function setMode(m) { const was = modeNow(); if (m === was) return; theme(lookNow(), m); toast(m === 'system' ? `Same as Windows, ${isDark() ? 'dark' : 'light'} now` : MODES.find(x => x[0] === m)[1], () => theme(lookNow(), was)); }
const flipMode = () => setMode(isDark() ? 'light' : 'dark');
daylight.addEventListener('change', () => { if (modeNow() === 'system') theme(lookNow()); });
function nextLook(d) { const was = lookNow(), own = was.startsWith('mine-'), i = own ? LOOKS.findLastIndex(l => l[2] === kindOf(was)) + (d < 0) : LOOKS.findIndex(l => l[0] === was), n = LOOKS[(i + d + LOOKS.length) % LOOKS.length]; // your own comes after its kind's five
  theme(n[0]); toast(n[1], () => theme(was)); }

// The mini window is drawn by the recorder, so it's told the colours, as the page really shows them.
let dressQ; const solidOf = (() => { const g = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d', { willReadFrequently: true }); return (...l) => { g.clearRect(0, 0, 1, 1); for (const c of l) { g.fillStyle = c; g.fillRect(0, 0, 1, 1); } return '#' + [...g.getImageData(0, 0, 1, 1).data.slice(0, 3)].map(v => v.toString(16).padStart(2, '0')).join(''); }; })();
function dressMini() { clearTimeout(dressQ); dressQ = setTimeout(() => api('/api/dress', { dyes: Object.fromEntries(['panel', 'ink', 'ink2', 'lag', 'ok', 'r-c', 'r-g', 'r-m', 'r-d', 'r-n', 'r-x'].map(k => [k, solidOf(css('--page'), css('--' + k))])) }).catch(() => { }), 400); }

// ---------- Bare: the Board as text (bare.html) ----------
// Our own window closes and opens again, because Edge only reads how it should draw when it starts.
async function goBare(on) { try { await api('/api/settings', { settings: { ...S.set, bare: on } }); S.set.bare = on; bareLinks(); if (host) toast(on ? 'Opening again, as Bare' : 'Opening again'); else if (on) location.href = '/bare.html'; else { toast('Bare is off'); theme(lookNow()); } } catch (e) { toast(e.message); } }
function bareLinks() { for (const a of $$('.brand, #nav [data-page=board]')) a.href = S.set.bare ? '/bare.html' : '#board'; optics(); }

// ---------- the typeface ----------
// Typefaces differ in how wide and tall they draw at the same size. Each one is
// measured and sized to take no more room than the one LookyLook came with, so
// nothing gets cut off whichever is chosen.
const FONTS = [['', 'From the theme'], ['B612', 'B612'], ['Segoe UI', 'Segoe UI'], ['Bahnschrift', 'Bahnschrift'], ['Verdana', 'Verdana'], ['Calibri', 'Calibri'], ['Cascadia Mono', 'Cascadia Mono'], ['Cambria', 'Cambria']];
const fontNow = () => (store('font') || {}).name || '';
function fontFit(name) {
  const g = document.createElement('canvas').getContext('2d'), say = 'Microsoft Defender kept the disk busy 1,234.5 MB/s 86% 0:47', of = css => { let w = 0; for (const b of [400, 700]) { g.font = `${b} 100px ${css}`; w += g.measureText(say).width; } g.font = '100px ' + css; return [w, g.measureText('x').actualBoundingBoxAscent / 100 || .5]; };
  const own = `"${name}","Segoe UI",system-ui,sans-serif`, [w, x] = of(own), [w0] = of('B612'), fs = Math.max(.74, Math.min(w0 / w, Math.max(1, .5 / x), 1.18)); return { name, css: own, fs: +fs.toFixed(3), fsa: +(fs * x).toFixed(4) };
}
function font(name) {
  const f = name ? fontFit(name) : null, d = document.documentElement; store('font', f); if (f) d.dataset.font = ''; else delete d.dataset.font;
  for (const [k, v] of [['--font', f && f.css], ['--fs', f && f.fs], ['--fsa', f && f.fsa]]) f ? d.style.setProperty(k, v) : d.style.removeProperty(k); theme(lookNow());
}
function icons(v) { document.documentElement.dataset.icons = v; store('icons', v); theme(lookNow()); }
const AMOUNTS = [['bars', 'Bars', 'A line under it'], ['chips', 'Squares', 'Coloured when it counts'], ['gauge', 'Gauges', 'Fill up from the left'], ['heat', 'Heat map', 'Deeper means more'], ['rings', 'Rings', 'A small dial beside it'], ['plain', 'Just numbers', 'Nothing around them']];
const amountsNow = () => { const v = document.documentElement.dataset.amounts; return AMOUNTS.some(a => a[0] === v) ? v : 'bars'; };
function amounts(v) { document.documentElement.dataset.amounts = v; store('amounts', v); theme(lookNow()); }
// a row of choices where the arrow keys move and choose, like any set of radio buttons
function radios(cls, name, list, now, tile, pick) {
  const g = el('div', cls); g.setAttribute('role', 'radiogroup'); g.setAttribute('aria-label', name);
  for (const x of list) { const b = tile(x), on = x[0] === now; b.setAttribute('role', 'radio'); b.setAttribute('aria-checked', String(on)); b.tabIndex = on || !list.some(l => l[0] === now) && x === list[0] ? 0 : -1; b.dataset.pick = x[0]; b.onclick = () => { if (!on) { pick(x[0]); toast(x[1], () => pick(now)); } }; g.append(b); }
  g.onkeydown = e => { const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key]; if (!d) return; e.preventDefault(); e.stopPropagation(); const i = Math.max(0, list.findIndex(l => l[0] === now)), n = list[(i + d + list.length) % list.length][0]; pick(n); const t = $(`.${cls} [data-pick="${n}"]`); t && t.focus({ preventScroll: true }); };
  return g;
}
function fontTile([k, name]) { const b = btn('fttile', ''), s = el('span', 'ftp', 'Lag 86%'); if (k) { const f = fontFit(k); s.style.cssText = `--font:${f.css};--fsa:${f.fsa}`; } else { s.dataset.theme = lookNow(); s.dataset.kind = kindOf(lookNow()); s.dataset.mode = root.dataset.mode; } add(b, s, el('b', '', name)); return b; }
function iconTile([k, name, note]) { const b = btn('ictile', ''), s = el('span', 'icp'); s.dataset.icons = k; for (const t of ['gpu', 'mem', 'router', 'printer']) s.append(thing(t)); add(b, s, el('b', '', name), el('small', '', note)); return b; }
function amountTile([k, name, note]) {
  const b = btn('amtile', ''), s = el('span', 'amp'); s.dataset.amounts = k; for (const [c, g, p] of [[.76, .31, .39], [.12, .06, .22], [0, 0, 0]]) s.append(amount(c ? Math.round(c * 100) + '%' : '0.1%', c, 'c'), amount(g ? Math.round(g * 100) + '%' : '–', g, 'g'), amount(p ? Math.round(p * 200) + ' W' : '0.1 W', p, 'p'));
  add(b, s, el('b', '', name), el('small', '', note)); return b;
}

// A small board drawn with the look's own names, so the picture can't lie.
function lookTile(k, name) {
  const b = el('button', 'lktile'), p = el('span', 'lkp'), on = k === lookNow(), P = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); p.dataset.theme = k; p.dataset.kind = kindOf(k); p.dataset.mode = root.dataset.mode; dye(p, k); if (fontNow()) p.style.setProperty('--font', store('font').css); b.dataset.look = k; b.setAttribute('role', 'radio'); b.setAttribute('aria-checked', String(on)); b.tabIndex = on ? 0 : -1;
  P.setAttribute('viewBox', '0 0 100 48'); P.setAttribute('preserveAspectRatio', 'none'); P.setAttribute('aria-hidden', 'true');
  const wave = (s, a, y) => Array.from({ length: 26 }, (_, i) => `${i ? 'L' : 'M'}${i * 4},${(y - a * (.5 + .5 * Math.sin(i * s + a) * Math.cos(i * .7 + s))).toFixed(1)}`).join('');
  const line = (d, c, w) => { const x = document.createElementNS(P.namespaceURI, 'path'); x.setAttribute('d', d); x.setAttribute('vector-effect', 'non-scaling-stroke'); x.style.cssText = `fill:none;stroke:var(${c});stroke-width:${w}px`; P.append(x); }, bar = document.createElementNS(P.namespaceURI, 'rect'); for (const [a, v] of [['x', 58], ['y', 0], ['width', 5], ['height', 48]]) bar.setAttribute(a, v); bar.style.cssText = 'fill:var(--lag);opacity:.4'; P.append(bar);
  for (const y of [16, 32]) line(`M0,${y}H100`, '--line', 1); line(wave(.9, 7, 13), '--r-c', 1.6); line(wave(1.7, 5, 28), '--r-g', 1.6); line(wave(2.3, 9, 46), '--r-n', 1.6);
  const l = el('span', 'lkl'), s = el('span', 'lks'); for (const [n, c] of [['22%', '--r-c'], ['86%', '--r-g'], ['8 KB/s', '--r-n']]) { const r = el('span'), i = el('i'); i.style.background = `var(${c})`; add(r, i, el('b', '', n)); l.append(r); } for (let i = 0; i < 4; i++) { const r = el('span'), q = el('i'), u = el('u'); q.style.width = [70, 48, 60, 38][i] + '%'; u.style.cssText = `width:${[26, 14, 9, 5][i]}px;background:var(${['--r-g', '--r-c', '--r-m', '--r-p'][i]})`; add(r, q, u); s.append(r); }
  add(p, el('em', '', 'Smooth for 3 min'), add(el('span', 'lkm'), l, P), s); add(b, p, el('b', '', name)); b.onclick = () => { const was = lookNow(); if (was === k) return; theme(k); toast(name, () => theme(was)); }; return b;
}
// Sliders that show what they do: the tile beside them, and the whole window, change as you drag.
const wheel = `linear-gradient(90deg,${Array.from({ length: 25 }, (_, i) => STYLE.oklch(.72, .17, STYLE.atHue(i * 306 / 24))).join(',')})`, swatchOf = (h, k = 1) => STYLE.oklch(.72, .17 * k, h);
function slider(name, key, m, get, set, drag, done) { // get and set a hue, or without them the strength
  const l = el('label', '', name), i = el('input'), hue = !!get, show = () => i.style.setProperty('--knob', hue ? swatchOf(get()) : swatchOf(m.a ?? m.h[0], m.k)); i.type = 'range'; i.dataset.slide = key; i.min = 0; i.max = hue ? 306 : 100; i.value = hue ? STYLE.toPlace(get()) : m.k * 100;
  i.style.setProperty('--track', hue ? wheel : `linear-gradient(90deg,#8a8a8a,${swatchOf(m.a ?? m.h[0])})`); show(); let q; i.oninput = () => { hue ? set(STYLE.atHue(+i.value)) : m.k = i.value / 100; show(); cancelAnimationFrame(q); q = requestAnimationFrame(drag); }; i.onchange = () => { cancelAnimationFrame(q); drag(); done(); }; return add(l, i);
}
// ---------- the optics of liquid glass ----------
// Light bends at the rounded rim of a sheet of glass and passes straight through
// the flat middle. The map says, for each pixel, how far to the side to look.
// It's drawn once per size, only for things that float over live content.
const GLASS = ['#top', '#nav', '#menu', '#pop', '#card', '#pill']; let watch = null, glint = 0;
function lensMap(w, h, r, b) {
  const c = document.createElement('canvas'); c.width = w; c.height = h; const g = c.getContext('2d'), im = g.createImageData(w, h), rim = g.createImageData(w, h), d = im.data, hx = w / 2 - r, hy = h / 2 - r;
  for (let y = 0, i = 0; y < h; y++) for (let x = 0; x < w; x++, i += 4) {
    const px = x + .5 - w / 2, py = y + .5 - h / 2, qx = Math.abs(px) - hx, qy = Math.abs(py) - hy, out = Math.hypot(Math.max(qx, 0), Math.max(qy, 0)), inside = r - out - Math.min(Math.max(qx, qy), 0); let nx = 0, ny = 0;
    if (inside < b) { if (qx > 0 && qy > 0) { nx = qx / out * Math.sign(px); ny = qy / out * Math.sign(py); } else if (qx > qy) nx = Math.sign(px); else ny = Math.sign(py); const t = 1 - Math.max(0, inside) / b, m = 1 - Math.sqrt(1 - t * t); nx *= m; ny *= m; rim.data[i + 3] = 255 * Math.min(1, t * 2.2); }
    d[i] = 128 - nx * 127; d[i + 1] = 128 - ny * 127; d[i + 2] = 128; d[i + 3] = 255;
  }
  g.putImageData(im, 0, 0); const map = c.toDataURL(); g.putImageData(rim, 0, 0); return [map, c.toDataURL()];
}
function lens(e) {
  const w = e.offsetWidth, h = e.offsetHeight, id = 'lens-' + e.id; if (!w || !h || e.lens === w + 'x' + h) return; e.lens = w + 'x' + h;
  const r = Math.min(h / 2, w / 2, parseFloat(getComputedStyle(e).borderTopLeftRadius) || 0), b = Math.min(e.id === 'top' ? 10 : 13, h / 2), NS2 = 'http://www.w3.org/2000/svg', mk2 = (t, a) => { const x = document.createElementNS(NS2, t); for (const k in a) x.setAttribute(k, a[k]); return x; };
  let f = document.getElementById(id); if (!f) { f = mk2('filter', { id, filterUnits: 'userSpaceOnUse', primitiveUnits: 'userSpaceOnUse', 'color-interpolation-filters': 'sRGB', x: 0, y: 0 }); $('#optics').append(f); }
  f.setAttribute('width', w); f.setAttribute('height', h); const soft = e.id === 'top' ? 3 : 6;
  const [map, rim] = lensMap(w, h, r, b), pic = (href, result) => mk2('feImage', { href, x: 0, y: 0, width: w, height: h, preserveAspectRatio: 'none', result });
  f.replaceChildren(pic(map, 'map'), pic(rim, 'rim'), mk2('feGaussianBlur', { in: 'SourceGraphic', stdDeviation: soft, result: 'soft' }), mk2('feGaussianBlur', { in: 'SourceGraphic', stdDeviation: .5, result: 'clear' }),
    mk2('feDisplacementMap', { in: 'clear', in2: 'map', scale: 84, xChannelSelector: 'R', yChannelSelector: 'G', result: 'bent' }), mk2('feComposite', { in: 'bent', in2: 'rim', operator: 'in', result: 'edge' }), mk2('feMerge', {}), mk2('feColorMatrix', { type: 'saturate', values: 1.45 }));
  f.querySelector('feMerge').append(mk2('feMergeNode', { in: 'soft' }), mk2('feMergeNode', { in: 'edge' }));
  e.style.backdropFilter = `url(#${id})`;
}
function optics() {
  const on = kindOf(lookNow()) === 'glass' && !S.set.bare && !matchMedia('(prefers-reduced-transparency:reduce)').matches; if (watch) { watch.disconnect(); watch = null; } removeEventListener('pointermove', follow);
  for (const q of GLASS) { const e = $(q); e.style.backdropFilter = ''; e.lens = ''; } $('#optics').replaceChildren(); if (!on) return;
  watch = new ResizeObserver(l => { for (const x of l) lens(x.target); }); for (const q of GLASS) watch.observe($(q)); if (!matchMedia('(prefers-reduced-motion:reduce)').matches) addEventListener('pointermove', follow, { passive: true });
}
// the rim catches the light nearest the pointer
function follow(e) { if (glint) return; glint = setTimeout(() => { glint = 0; for (const x of $$('#strip,.panel,.box,#top,#nav')) { x.style.setProperty('--mx', e.clientX + 'px'); x.style.setProperty('--my', e.clientY + 'px'); } }, 33); }
mineCss(); root.dataset.kind = kindOf(root.dataset.theme); dye(root);
