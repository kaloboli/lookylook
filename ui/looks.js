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
const modeNow = () => { const m = store('mode'); return MODES.some(x => x[0] === m) ? m : 'dark'; }, isDark = () => root.dataset.mode !== 'light';
function theme(v, m) {
  if (v !== root.dataset.theme) S.kind = kindOf(v) in STYLE.KINDS ? kindOf(v) : S.kind || kindOf(root.dataset.theme); // the picker shows the kind of what's on
  if (m) store('mode', m); m = modeNow(); root.dataset.theme = v; root.dataset.kind = kindOf(v); root.dataset.mode = m === 'system' ? (daylight.matches ? 'light' : 'dark') : m; store('theme', v); { const e = $('meta[name=theme-color]'); if (e) e.content = css('--page'); } frameTone(); optics();
  if (!S.last) return; if (S.page === 'board') { paint(); drawDay(); side(); lagList(); lookList(); } else if (S.page === 'settings') { const y = $('#page').scrollTop, a = document.activeElement, at = a && (a.dataset.look ? `[data-look="${a.dataset.look}"]` : a.dataset.slide && `[data-slide=${a.dataset.slide}]`); settingsPage(); $('#page').scrollTop = y; const e = at && $(at); if (e) e.focus({ preventScroll: true }); } else route(true);
}
function setMode(m) { const was = modeNow(); if (m === was) return; theme(lookNow(), m); toast(m === 'system' ? `Same as Windows, ${isDark() ? 'dark' : 'light'} now` : MODES.find(x => x[0] === m)[1], () => theme(lookNow(), was)); }
const flipMode = () => setMode(isDark() ? 'light' : 'dark');
daylight.addEventListener('change', () => { if (modeNow() === 'system') theme(lookNow()); });
function nextLook(d) { const was = lookNow(), own = was.startsWith('mine-'), i = own ? LOOKS.findLastIndex(l => l[2] === kindOf(was)) + (d < 0) : LOOKS.findIndex(l => l[0] === was), n = LOOKS[(i + d + LOOKS.length) % LOOKS.length]; // your own comes after its kind's five
  theme(n[0]); toast(n[1], () => theme(was)); }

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
  const b = el('button', 'lktile'), p = el('span', 'lkp'), on = k === lookNow(), P = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); p.dataset.theme = k; p.dataset.kind = kindOf(k); p.dataset.mode = root.dataset.mode; if (fontNow()) p.style.setProperty('--font', store('font').css); b.dataset.look = k; b.setAttribute('role', 'radio'); b.setAttribute('aria-checked', String(on)); b.tabIndex = on ? 0 : -1;
  P.setAttribute('viewBox', '0 0 100 48'); P.setAttribute('preserveAspectRatio', 'none'); P.setAttribute('aria-hidden', 'true');
  const wave = (s, a, y) => Array.from({ length: 26 }, (_, i) => `${i ? 'L' : 'M'}${i * 4},${(y - a * (.5 + .5 * Math.sin(i * s + a) * Math.cos(i * .7 + s))).toFixed(1)}`).join('');
  const line = (d, c, w) => { const x = document.createElementNS(P.namespaceURI, 'path'); x.setAttribute('d', d); x.setAttribute('vector-effect', 'non-scaling-stroke'); x.style.cssText = `fill:none;stroke:var(${c});stroke-width:${w}px`; P.append(x); }, bar = document.createElementNS(P.namespaceURI, 'rect'); for (const [a, v] of [['x', 58], ['y', 0], ['width', 5], ['height', 48]]) bar.setAttribute(a, v); bar.style.cssText = 'fill:var(--lag);opacity:.4'; P.append(bar);
  for (const y of [16, 32]) line(`M0,${y}H100`, '--line', 1); line(wave(.9, 7, 13), '--r-c', 1.6); line(wave(1.7, 5, 28), '--r-g', 1.6); line(wave(2.3, 9, 46), '--r-n', 1.6);
  const l = el('span', 'lkl'), s = el('span', 'lks'); for (const [n, c] of [['22%', '--r-c'], ['86%', '--r-g'], ['8 KB/s', '--r-n']]) { const r = el('span'), i = el('i'); i.style.background = `var(${c})`; add(r, i, el('b', '', n)); l.append(r); } for (let i = 0; i < 4; i++) { const r = el('span'), q = el('i'), u = el('u'); q.style.width = [70, 48, 60, 38][i] + '%'; u.style.cssText = `width:${[26, 14, 9, 5][i]}px;background:var(${['--r-g', '--r-c', '--r-m', '--r-p'][i]})`; add(r, q, u); s.append(r); }
  add(p, el('em', '', 'Smooth for 3 min'), add(el('span', 'lkm'), l, P), s); add(b, p, el('b', '', name)); b.onclick = () => { const was = lookNow(); if (was === k) return; theme(k); toast(name, () => theme(was)); }; return b;
}
// Sliders that show what they do: the tile beside them, and the whole window, change as you drag.
function diyTile(kind) {
  mineCss(kind); const id = 'mine-' + kind, m = mineOf(kind), b = lookTile(id, 'Your own'), box = el('div', 'diy'), wheel = Array.from({ length: 25 }, (_, i) => STYLE.oklch(.72, .17, STYLE.atHue(i * 306 / 24))).join(',');
  const slide = (name, key, max, track, now) => { const l = el('label', '', name), i = el('input'); i.type = 'range'; i.dataset.slide = key; i.min = 0; i.max = max; i.value = now; i.style.setProperty('--track', track); const show = () => i.style.setProperty('--knob', key === 'k' ? STYLE.oklch(.72, .17 * m.k, m.a) : STYLE.oklch(.72, .17, m[key])); show(); i.oninput = () => { m[key] = key === 'k' ? i.value / 100 : STYLE.atHue(+i.value); show(); store('mine', { ...(store('mine') || {}), [kind]: m }); cancelAnimationFrame(diyTile.q); diyTile.q = requestAnimationFrame(() => { mineCss(kind); if (lookNow() !== id) store('theme', id); root.dataset.theme = id; root.dataset.kind = kind; frameTone(); b.setAttribute('aria-checked', 'true'); }); }; i.onchange = () => theme(id); return add(l, i); };
  add(box, slide(STYLE.KINDS[kind].two ? 'First colour' : 'Colour', 'a', 306, `linear-gradient(90deg,${wheel})`, STYLE.toPlace(m.a))); if (STYLE.KINDS[kind].two) box.append(slide('Second colour', 'b', 306, `linear-gradient(90deg,${wheel})`, STYLE.toPlace(m.b))); box.append(slide('Strength', 'k', 100, `linear-gradient(90deg,#8a8a8a,${STYLE.oklch(.72, .17, m.a)})`, m.k * 100));
  const f = document.createDocumentFragment(); f.append(b, add(el('div', 'diyw'), box, el('small', '', 'Drag to make your own. There is no orange, because orange always means lag'))); return f;
}
function looksBox() {
  const b = el('div', 'box looks'), g = el('div', 'lkgrid'); b.id = 'looks'; g.setAttribute('role', 'radiogroup'); g.setAttribute('aria-label', 'Theme'); const kind = S.kind || (kindOf(lookNow()) in STYLE.KINDS ? kindOf(lookNow()) : 'mono'), here = LOOKS.filter(l => l[2] === kind); for (const l of here) g.append(lookTile(...l)); g.append(diyTile(kind));
  g.onkeydown = e => { if (e.target.tagName === 'INPUT') return; const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key]; if (!d) return; e.preventDefault(); e.stopPropagation(); const i = here.findIndex(l => l[0] === lookNow()), n = here[(i + d + here.length) % here.length][0]; theme(n); const t = $(`[data-look=${n}]`); t && t.focus({ preventScroll: true }); };
  const have = S.fonts || [], fl = FONTS.filter(f => !f[0] || f[0] === 'B612' || have.includes(f[0])), now = fontNow(), sel = el('select', 'ftsel'), own = now && !fl.some(f => f[0] === now);
  sel.setAttribute('aria-label', 'Any other font on this PC'); sel.append(new Option(have.length ? 'Any other on this PC' : 'Reading the fonts on this PC', '')); for (const f of have) if (!fl.some(x => x[0] === f)) sel.append(new Option(f, f, false, f === now)); sel.classList.toggle('on', !!own); sel.onchange = () => { if (sel.value) font(sel.value); };
  if (!S.fonts) { S.fonts = []; api('/api/fonts').then(l => { S.fonts = l || []; if (S.page === 'settings') { const y = $('#page').scrollTop; settingsPage(); $('#page').scrollTop = y; } }).catch(() => { }); }
  return add(b, add(el('div', 'lkh lkmode'), el('h2', '', 'Dark or light'), seg(MODES, modeNow(), setMode, 'Dark or light'), el('span', 'fine2', 'Every style has both. D switches from anywhere')),
    add(el('div', 'lkh'), el('h2', '', 'Style'), el('span', 'fine2', STYLE.KINDS[kind].note + '. T tries the next one from anywhere')), add(el('div', 'kinds'), seg([...Object.entries(STYLE.KINDS).map(([k, v]) => [k, v.name])], kind, k => { S.kind = k; theme(lookNow()); }, 'Kind of style'), radios('kindx', 'For reading', [['contrast', 'High contrast']], lookNow(), ([, n]) => btn('chip', n), theme)), g,
    add(el('div', 'lkh'), el('h2', '', 'Font'), el('span', 'fine2', 'Each is sized to fit, so nothing gets cut off'), sel), radios('ftgrid', 'Font', fl, now, fontTile, font),
    add(el('div', 'lkh'), el('h2', '', 'Icons')), radios('icgrid', 'Icons', ICONS, iconsNow(), iconTile, icons),
    add(el('div', 'lkh'), el('h2', '', 'Readings'), el('span', 'fine2', 'How a number shows how much it is, in every table')), radios('amgrid', 'Readings', AMOUNTS, amountsNow(), amountTile, amounts));
}

// ---------- the optics of liquid glass ----------
// Light bends at the rounded rim of a sheet of glass and passes straight through
// the flat middle. The map says, for each pixel, how far to the side to look.
// It's drawn once per size, only for things that float over live content.
const GLASS = ['#top', '#menu', '#pop', '#card', '#claude', '#pill']; let watch = null, glint = 0;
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
  f.setAttribute('width', w); f.setAttribute('height', h); const soft = e.id === 'top' ? 3 : e.id === 'claude' ? 9 : 6;
  const [map, rim] = lensMap(w, h, r, b), pic = (href, result) => mk2('feImage', { href, x: 0, y: 0, width: w, height: h, preserveAspectRatio: 'none', result });
  f.replaceChildren(pic(map, 'map'), pic(rim, 'rim'), mk2('feGaussianBlur', { in: 'SourceGraphic', stdDeviation: soft, result: 'soft' }), mk2('feGaussianBlur', { in: 'SourceGraphic', stdDeviation: .5, result: 'clear' }),
    mk2('feDisplacementMap', { in: 'clear', in2: 'map', scale: 84, xChannelSelector: 'R', yChannelSelector: 'G', result: 'bent' }), mk2('feComposite', { in: 'bent', in2: 'rim', operator: 'in', result: 'edge' }), mk2('feMerge', {}), mk2('feColorMatrix', { type: 'saturate', values: 1.45 }));
  f.querySelector('feMerge').append(mk2('feMergeNode', { in: 'soft' }), mk2('feMergeNode', { in: 'edge' }));
  e.style.backdropFilter = `url(#${id})`;
}
function optics() {
  const on = kindOf(lookNow()) === 'glass' && !matchMedia('(prefers-reduced-transparency:reduce)').matches; if (watch) { watch.disconnect(); watch = null; } removeEventListener('pointermove', follow);
  for (const q of GLASS) { const e = $(q); e.style.backdropFilter = ''; e.lens = ''; } $('#optics').replaceChildren(); if (!on) return;
  watch = new ResizeObserver(l => { for (const x of l) lens(x.target); }); for (const q of GLASS) watch.observe($(q)); if (!matchMedia('(prefers-reduced-motion:reduce)').matches) addEventListener('pointermove', follow, { passive: true });
}
// the rim catches the light nearest the pointer
function follow(e) { if (glint) return; glint = setTimeout(() => { glint = 0; for (const x of $$('#strip,#side,.panel,.box,#top')) { x.style.setProperty('--mx', e.clientX + 'px'); x.style.setProperty('--my', e.clientY + 'px'); } }, 33); }
mineCss(); root.dataset.kind = kindOf(root.dataset.theme);
