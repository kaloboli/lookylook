// style.js: works out every colour of a style from one or two hues. The presets come from here
// (tools/palettes.js writes them into themes.css), and so does the one you make yourself in Settings.
'use strict';
const STYLE = (() => {
// ---- colour arithmetic, OKLCH throughout: lightness 0 to 1, chroma, hue in degrees ----
const f = v => v <= .0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - .055, inv = v => v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4;
const linOf = (L, C, H) => { const a = C * Math.cos(H * Math.PI / 180), b = C * Math.sin(H * Math.PI / 180), l = (L + .3963377774 * a + .2158037573 * b) ** 3, m = (L - .1055613458 * a - .0638541728 * b) ** 3, s = (L - .0894841775 * a - 1.291485548 * b) ** 3; return [4.0767416621 * l - 3.3077115913 * m + .2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - .3413193965 * s, -.0041960863 * l - .7034186147 * m + 1.707614701 * s]; };
const inside = v => v.every(x => x > -.0005 && x < 1.0005);
// as much of the wanted chroma as a screen can show
const oklch = (L, C, H) => { let r = linOf(L, C, H); while (!inside(r) && C > 0) r = linOf(L, C = Math.max(0, C - .003), H); return '#' + r.map(v => Math.round(f(Math.min(1, Math.max(0, v))) * 255).toString(16).padStart(2, '0')).join(''); };
const parse = c => { let m; if ((m = /^#(..)(..)(..)$/.exec(c))) return [1, 2, 3].map(i => parseInt(m[i], 16)).concat(1); if ((m = /rgba?\(([^)]+)\)/.exec(c))) { const p = m[1].split(',').map(Number); return [p[0], p[1], p[2], p[3] ?? 1]; } throw Error('not a colour: ' + c); };
const hex = c => '#' + c.slice(0, 3).map(v => Math.round(v).toString(16).padStart(2, '0')).join(''), over = (a, b) => [0, 1, 2].map(i => a[i] * a[3] + b[i] * (1 - a[3])).concat(1);
const lin = c => parse(c).slice(0, 3).map(v => inv(v / 255)), lum = c => { const [r, g, b] = lin(c); return .2126 * r + .7152 * g + .0722 * b; }, contrast = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + .05) / (Math.min(x, y) + .05); };
const lab = ([r, g, b]) => { const l = Math.cbrt(.4122214708 * r + .5363325363 * g + .0514459929 * b), m = Math.cbrt(.2119034982 * r + .6806995451 * g + .1073969566 * b), s = Math.cbrt(.0883024619 * r + .2817188376 * g + .6299787005 * b); return [.2104542553 * l + .793617785 * m - .0040720468 * s, 1.9779984951 * l - 2.428592205 * m + .4505937099 * s, .0259040371 * l + .7827717662 * m - .808675766 * s]; };
const lch = c => { const [L, a, b] = lab(lin(c)); return [L, Math.hypot(a, b), (Math.atan2(b, a) * 180 / Math.PI + 360) % 360]; };
// how colour-blind eyes see it: Machado, Oliveira and Fernandes, 2009
const EYES = { protan: [[.152286, 1.052583, -.204868], [.114503, .786281, .099216], [-.003882, -.048116, 1.051998]], deutan: [[.367322, .860646, -.227968], [.280085, .672501, .047413], [-.01182, .04294, .968881]] };
const seen = (c, eye) => { const v = lin(c); return lab(eye ? EYES[eye].map(r => Math.min(1, Math.max(0, r[0] * v[0] + r[1] * v[1] + r[2] * v[2]))) : v); };
const apart = (a, b, eye) => { const x = seen(a, eye), y = seen(b, eye); return 100 * Math.hypot(x[0] - y[0], x[1] - y[1], x[2] - y[2]); };

const O = oklch, wrap = h => ((h % 360) + 360) % 360, off = (a, b) => Math.abs(((a - b + 540) % 360) - 180), rgba = (h, a) => { const p = parse(h); return `rgba(${p[0]},${p[1]},${p[2]},${a})`; }, lay = (a, b) => hex(over(parse(a), parse(b)));
// Orange means lag, so no style may use it: a hue in that band moves to its nearest edge.
const safe = h => { h = wrap(h); return h > 30 && h < 84 ? (h < 57 ? 30 : 84) : h; };
// A place on a colour slider, 0 to 306, is a hue; the slider simply has no orange on it.
const atHue = p => wrap(84 + p), toPlace = h => Math.min(306, wrap(safe(h) - 84));
const between = (a, b, t) => safe(a + (((b - a + 540) % 360) - 180) * t);
// Yellow is only yellow when it's light, blue holds its colour further down.
const glow = h => off(h, 100) < 28 ? .86 : off(h, 100) < 62 ? .81 : .74;
// Makes a colour lighter or darker until it can be read on everything it sits on.
const push = (c, on, min, dir) => { let [L, C, H] = lch(c); for (let i = 0; i < 110 && on.some(s => contrast(c, s) < min); i++) { L += dir * .007; c = O(Math.min(1, Math.max(0, L)), C, H); } return c; };

// The kinds of style, and what can be chosen in each. a and b are hues, k is how strong the colour is.
const KINDS = {
  mono: { name: 'Monochrome', note: 'One colour in many shades', two: false },
  duo: { name: 'Two-tone', note: 'Two colours that share the work', two: true },
  pastel: { name: 'Pastel', note: 'Soft and light', two: false },
  gradient: { name: 'Gradient', note: 'Bold colour that runs from one into the other', two: true },
  metal: { name: 'Metal', note: 'A brushed sheen', two: false },
  glass: { name: 'Glass', note: 'Bends what’s behind it', two: true },
};
const PRESETS = {
  mono: [['ink', 'Ink', 260, 0, 0], ['cobalt', 'Cobalt', 264, 0, 1], ['emerald', 'Emerald', 160, 0, .9], ['violet', 'Violet', 296, 0, 1], ['rose', 'Rose', 5, 0, .95]],
  duo: [['volt', 'Violet and lime', 290, 122, 1], ['reef', 'Navy and aqua', 262, 188, 1], ['arcade', 'Blue and pink', 258, 350, 1], ['casino', 'Emerald and gold', 162, 92, .9], ['berry', 'Plum and mint', 335, 165, .9]],
  pastel: [['lilac', 'Lilac', 300, 0, 1], ['sky', 'Sky', 235, 0, 1], ['pistachio', 'Pistachio', 145, 0, 1], ['blush', 'Blush', 5, 0, 1], ['butter', 'Butter', 95, 0, 1]],
  gradient: [['aurora', 'Aurora', 285, 195, 1], ['ultraviolet', 'Ultraviolet', 268, 325, 1], ['lagoon', 'Lagoon', 250, 165, 1], ['cherry', 'Cherry', 345, 15, 1], ['midnight', 'Midnight', 268, 235, .9]],
  metal: [['steel', 'Steel', 250, 0, .35], ['gold', 'Gold', 88, 0, 1], ['rosegold', 'Rose gold', 20, 0, .8], ['space', 'Space grey', 270, 0, .1], ['lavender', 'Lavender', 300, 0, .9]],
  glass: [['clear', 'Clear', 205, 262, 1], ['dusk', 'Dusk', 300, 345, 1], ['meadow', 'Meadow', 150, 185, 1], ['deep', 'Deep sea', 250, 215, 1], ['smoke', 'Smoke', 260, 260, .12]],
};

// The colours of the charts and readings are a choice of their own, so a grey window can have bright lanes.
// Seven of them, in the order of the lanes: h holds one hue for each, or the one or two that all are made from.
const LANE = [['c', 'Processor'], ['g', 'Graphics'], ['p', 'Power'], ['d', 'Disk'], ['n', 'Network'], ['m', 'Memory'], ['x', 'Frames and ping']];
const HUES = {
  vivid: { name: 'Vivid', note: 'A clear colour for each reading', of: 7 },
  soft: { name: 'Pastel', note: 'A light colour for each reading', of: 7 },
  muted: { name: 'Muted', note: 'A calm colour for each reading', of: 7 },
  duo: { name: 'Two-tone', note: 'Two colours that take turns', of: 2 },
  blend: { name: 'Gradient', note: 'Colours that run from one into the other', of: 2 },
  mono: { name: 'Monochrome', note: 'One colour in many shades', of: 1 },
};
const CHARTS = {
  vivid: [['spectrum', 'Spectrum', [252, 148, 96, 325, 212, 292, 178], .9], ['neon', 'Neon', [195, 128, 335, 100, 285, 160, 255], 1], ['tropic', 'Tropic', [178, 100, 355, 232, 135, 310, 205], .9], ['candy', 'Candy', [335, 215, 95, 295, 165, 10, 262], .9], ['deep', 'Deep sea', [235, 172, 280, 120, 205, 320, 150], .8]],
  soft: [['spectrum', 'Spectrum', [252, 148, 96, 325, 212, 292, 178], 1], ['sherbet', 'Sherbet', [345, 175, 96, 290, 220, 140, 10], 1], ['meadow', 'Meadow', [145, 95, 235, 340, 185, 295, 120], 1], ['dawn', 'Dawn', [300, 95, 215, 5, 165, 262, 335], 1], ['mist', 'Mist', [240, 165, 300, 95, 205, 345, 270], .75]],
  muted: [['slate', 'Slate', [245, 150, 90, 330, 200, 290, 175], 1], ['garden', 'Garden', [140, 95, 230, 350, 175, 300, 120], 1], ['harbour', 'Harbour', [225, 90, 180, 10, 255, 135, 205], 1], ['heather', 'Heather', [305, 160, 265, 95, 340, 210, 285], 1], ['clay', 'Clay', [15, 100, 195, 340, 125, 250, 88], 1]],
  duo: [['volt', 'Violet and lime', [290, 122], 1], ['reef', 'Blue and aqua', [262, 185], 1], ['arcade', 'Blue and pink', [255, 350], 1], ['casino', 'Emerald and gold', [160, 94], .95], ['berry', 'Pink and mint', [340, 165], .9]],
  blend: [['aurora', 'Aurora', [290, 165], 1], ['ultraviolet', 'Ultraviolet', [250, 345], 1], ['lagoon', 'Lagoon', [262, 145], 1], ['orchid', 'Orchid', [225, 10], 1], ['meadow', 'Lime and teal', [105, 215], 1]],
  mono: [['ink', 'Ink', [260], 0], ['cobalt', 'Cobalt', [264], 1], ['emerald', 'Emerald', [160], .9], ['violet', 'Violet', [296], 1], ['rose', 'Rose', [5], .95]],
};
// What a window style starts with: bright lanes, except that a pastel window gets pastel ones.
const pairOf = kind => kind === 'pastel' ? 'soft' : 'vivid';
function shades({ kind, h, k }, dark) {
  const a = safe(h[0]), b = safe(h[1] ?? h[0]), up = dark ? [.78, .58, .93, .66, .84, .54, .72] : [.50, .70, .36, .62, .43, .74, .56], c = .17 * k;
  if (kind === 'mono') return up.map((L, i) => O(L, dark ? c * (L > .9 ? .45 : 1) : c * 1.15, a + (i % 2 ? 6 : -4) * k));
  if (kind === 'duo') return [[a, .72, .60], [b, .82, .68], [a, .87, .42], [b, .64, .52], [a, .62, .70], [b, .91, .42], [a, .80, .50]].map(([x, d, l]) => O(dark ? d : l, .18 * k, x));
  if (kind === 'blend') return [[0, .70, .52], [1, .84, .67], [.5, .90, .42], [.85, .66, .55], [.2, .84, .66], [.65, .62, .48], [.35, .76, .60]].map(([t, d, l]) => O(dark ? d : l, .19 * k, between(a, b, t)));
  const step = [0, .05, -.03, .02, .05, -.04, .04], C = { vivid: .19, soft: .10, muted: .075 }[kind] * k, lift = { vivid: 0, soft: .06, muted: -.03 }[kind];
  return h.map((x, i) => O(Math.min(.93, (dark ? glow(x) : off(x, 100) < 30 ? .68 : .56) + (dark ? lift : lift * .6) + step[i]), C, safe(x)));
}

// How far apart the chart colours must be. One hue in many shades can only differ in lightness; every lane is named and none cross.
const bars = (kind, k) => kind === 'mono' || k < .3 ? { near: 7, any: 1.8, eyes: 5 } : kind === 'duo' || kind === 'blend' ? { near: 13, any: 5, eyes: 6 } : kind === 'muted' ? { near: 10, any: 4.5, eyes: 5 } : { near: 13, any: 6, eyes: 6 };
// Nudges the chart colours until they're readable, clear of each other and clear of lag, also for colour-blind eyes. Moves as little as it can.
function settle(list, kind, k, panels, lag, dark) {
  const bar = bars(kind, k), free = kind in HUES && HUES[kind].of === 7 ? 4 : 1.5, start = list.map(lch), now = start.map(x => x.slice()), least = dark ? 3.55 : 2.1, over0 = panels.map(lum);
  const facts = x => { const c = O(...x), l = lum(c); return { c, eyes: [null, 'protan', 'deutan'].map(e => seen(c, e)), read: Math.min(...over0.map(p => (Math.max(l, p) + .05) / (Math.min(l, p) + .05))) }; }, lagAt = seen(lag), gap = (x, y) => 100 * Math.hypot(x[0] - y[0], x[1] - y[1], x[2] - y[2]), miss = (v, min) => v < min ? min - v : 0;
  const cost = (i, x, fx, all) => { let n = miss(fx.read, least) * 30 + miss(gap(fx.eyes[0], lagAt), 11.3) + Math.abs(x[0] - start[i][0]) * 2 + off(x[2], start[i][2]) * .012; for (let j = 0; j < 7; j++) if (j !== i) { n += miss(gap(fx.eyes[0], all[j].eyes[0]), bar.any + .3); if (Math.abs(i - j) % 5 === 1) for (const e of [0, 1, 2]) n += miss(gap(fx.eyes[e], all[j].eyes[e]), (e ? bar.eyes : bar.near) + .3); } return n; };
  const all = now.map(facts);
  for (let round = 0, moved = true; moved && round < 40; round++) { moved = false; for (let i = 0; i < 7; i++) { let best = cost(i, now[i], all[i], all), to = null; for (const dl of [-.06, -.02, 0, .02, .06]) for (const dh of [-free * 3, -free, 0, free, free * 3]) { const x = [Math.min(.96, Math.max(.3, now[i][0] + dl)), now[i][1], wrap(now[i][2] + dh)], fx = facts(x), n = cost(i, x, fx, all); if (n < best - .01) { best = n; to = [x, fx]; } } if (to) { [now[i], all[i]] = to; moved = true; } } }
  return all.map(x => x.c);
}

// The colours of a chart style on a given window: { 'r-c': '#…', … }
function hues(chart, { panels, lag }, dark) { const l = settle(shades(chart, dark), chart.kind, chart.k, panels, lag, dark); return Object.fromEntries(LANE.map(([n], i) => ['r-' + n, l[i]])); }
const chartOf = id => { const [kind, name] = id.split('-'), p = (CHARTS[kind] || []).find(x => x[0] === name); return p && { kind, h: p[2], k: p[3] }; }, pairFor = kind => chartOf(pairOf(kind) + '-spectrum');

function make(kind, a, b, k, dark) {
  a = safe(a); b = KINDS[kind].two ? safe(b) : a; const v = {}, dir = dark ? 1 : -1, P = (l, c, h) => O(l, c, h ?? a);
  const S = { // page, card, how much of the wall shows through a card
    mono: dark ? [P(.135, .022 * k), P(.215, .034 * k), 1] : [P(.945, .022 * k), '#ffffff', 1],
    duo: dark ? [P(.175, .065 * k), P(.245, .075 * k), 1] : [P(.905, .055 * k), P(.985, .008 * k), 1],
    pastel: dark ? [P(.235, .032 * k), P(.305, .040 * k), .94] : [P(.915, .050 * k), '#ffffff', .80],
    gradient: dark ? [P(.105, .025 * k), P(.185, .030 * k), .80] : [P(.955, .018 * k), '#ffffff', .90],
    metal: dark ? [P(.155, .012 * k), P(.245, .018 * k), 1] : [P(.865, .022 * k), P(.965, .010 * k), 1],
    glass: dark ? [P(.185, .05 * k), '#07121f', .50] : [P(.925, .035 * k), '#ffffff', .62],
  }[kind];
  v.page = S[0]; v.panel = S[2] < 1 ? rgba(S[1], S[2]) : S[1];
  const glows = kind === 'gradient' ? (dark ? [P(.48, .23 * k), P(.46, .22 * k, between(a, b, .5)), P(.50, .20 * k, b)] : [P(.76, .15 * k), P(.78, .14 * k, between(a, b, .5)), P(.80, .14 * k, b)])
    : kind === 'glass' ? [a, b, wrap(a - 160), wrap(b + 40)].map((h, i) => P(dark ? .44 : .85, (dark ? .12 : .085) * k * (i === 2 ? .8 : 1), h))
      : kind === 'pastel' ? [P(dark ? .36 : .87, (dark ? .06 : .085) * k), P(dark ? .34 : .90, (dark ? .055 : .07) * k, a + 55)]
        : kind === 'duo' ? [P(dark ? .33 : .84, (dark ? .13 : .10) * k), P(dark ? .30 : .90, (dark ? .06 : .06) * k, b)] : kind === 'mono' && k ? [P(dark ? .26 : .89, (dark ? .09 : .06) * k)] : [];
  const behind = [v.page, ...glows], panels = behind.map(x => lay(v.panel, x)), sort = panels.slice().sort((x, y) => lum(x) - lum(y)), near = dark ? sort.at(-1) : sort[0], L0 = lch(near)[0], cs = { mono: .034, duo: .08, pastel: .045, gradient: .035, metal: .02, glass: .05 }[kind] * k;
  v.raise = kind === 'glass' ? (dark ? 'rgba(255,255,255,.10)' : 'rgba(18,52,92,.06)') : dark ? P(L0 + .062, cs) : P(.945 - (kind === 'metal' ? .03 : 0), cs * .55); const raises = panels.map(x => lay(v.raise, x));
  v.pop = kind === 'glass' ? (dark ? 'rgba(16,34,54,.62)' : 'rgba(250,252,255,.76)') : dark ? P(lch(S[1])[0] + .045, cs) : P(.992, .004 * k); const pops = behind.map(x => lay(v.pop, x)), all = [...panels, ...raises, ...pops], every = [...all, ...behind];
  const tint = dark ? P(.92, .03 * k) : P(.28, .05 * k); v.line = rgba(tint, dark ? .09 : .10); v.line2 = dark ? P(L0 + .20, cs) : P(.80, cs);
  v.ink = push(dark ? P(.975, .010 * k) : P(.20, .035 * k), every, 7.2, dir); v.ink2 = push(dark ? P(.78, .03 * k) : P(.45, .045 * k), every, 4.7, dir); v.ink3 = push(dark ? P(.70, .03 * k) : P(.52, .045 * k), all, 4.55, dir);
  // The accent: the second colour of a two-tone style, plain white or black in a colourless one.
  const h1 = kind === 'duo' ? b : a, h2 = kind === 'gradient' || kind === 'glass' ? b : kind === 'pastel' ? wrap(a + 30) : h1, cc = { mono: .19, duo: .20, pastel: .11, gradient: .22, metal: .09, glass: .17 }[kind] * k, grey = cc < .02;
  const lit = (h, i) => grey ? (dark ? .96 : .22) : kind === 'metal' ? (i ? .70 : .88) : kind === 'pastel' ? .84 : glow(h);
  v.s1 = push(dark ? P(lit(h1, 0), cc, h1) : P(grey ? .22 : .55, cc, h1), all, 4.55, dir); v.s2 = push(dark ? P(kind === 'metal' ? .80 : lit(h2, 1), cc, h2) : P(grey ? .22 : .55, cc, h2), all, 4.55, dir);
  const onDark = P(.19, .03 * k, h1), rich = kind === 'gradient' && dark, fresh = !dark && !grey && (kind === 'pastel' || kind === 'metal' || off(h1, 145) < 90 && off(h2, 145) < 90);
  v.fill = rich ? P(.53, .24 * k, h1) : dark ? v.s1 : fresh ? P(kind === 'pastel' ? .82 : kind === 'metal' ? .80 : .84, cc * 1.05, h1) : v.s1;
  v.fill2 = rich ? P(.55, .22 * k, h2) : dark ? (kind === 'metal' ? P(.72, cc, h1) : v.s2) : fresh ? P(kind === 'metal' ? .90 : .86, cc, h2) : v.s2;
  const best = [onDark, '#000000', '#ffffff'].map(x => [Math.min(contrast(x, v.fill), contrast(x, v.fill2)), x]).sort((x, y) => y[0] - x[0]); v.onfill = contrast(onDark, v.fill) >= 4.6 && contrast(onDark, v.fill2) >= 4.6 ? onDark : best[0][1];
  if (best[0][0] < 4.5) { const d = best[0][1] === '#ffffff' ? -1 : 1; v.fill = push(v.fill, [v.onfill], 4.55, d); v.fill2 = push(v.fill2, [v.onfill], 4.55, d); }
  v.ons1 = [onDark, '#ffffff', '#000000'].find(x => contrast(x, v.s1) >= 4.5 && contrast(x, v.s2) >= 4.5) || '#000000';
  v.soft = rgba(v.s1, dark ? .17 : .12); v.sel = rgba(v.s1, dark ? .16 : .12);
  v.lag = push(dark ? '#ff7a2b' : '#cb4700', panels, 3.2, dir); v.bad = push(dark ? '#ff6b6f' : '#d0232f', all, 4.55, dir); v.warn = push(dark ? '#ffbe2e' : '#a06200', all, 4.55, dir); v.ok = push(dark ? '#3ddc84' : '#0a8542', all, 4.55, dir);
  v.warnf = dark ? v.warn : '#ffb92e'; v.onwarn = '#1b1300'; v.lagbg = rgba(v.lag, dark ? .20 : .13); v.onlag = dark ? '#1d0a00' : '#ffffff'; v.onbad = dark ? '#240406' : '#ffffff';
  Object.assign(v, hues(pairFor(kind), { panels, lag: v.lag }, dark));
  v.halo = kind === 'glass' ? (dark ? 'rgba(13,30,48,.72)' : 'rgba(255,255,255,.75)') : near;
  const spot = [['70% 80%', '0% 0%'], ['65% 85%', '100% 8%'], ['75% 70%', '72% 108%'], ['60% 65%', '8% 104%']], blobs = glows.map((g, i) => `radial-gradient(${spot[i][0]} at ${spot[i][1]},${rgba(g, .9)},transparent 72%)`).join(',');
  v.wall = kind === 'gradient' ? `linear-gradient(180deg,${rgba(v.page, 0)} 0%,${rgba(v.page, .35)} 30%,${v.page} 78%),linear-gradient(105deg,${glows.join(',')})`
    : kind === 'metal' ? `linear-gradient(100deg,transparent 8%,rgba(255,255,255,${dark ? .075 : .55}) 26%,transparent 44%,rgba(255,255,255,${dark ? .05 : .40}) 68%,transparent 90%),repeating-linear-gradient(90deg,rgba(${dark ? '255,255,255' : '0,0,0'},.016) 0 1px,transparent 1px 3px),linear-gradient(${v.page},${v.page})`
      : kind === 'mono' && k ? `linear-gradient(180deg,${glows[0]},${v.page} 60%)` : blobs ? `${blobs},linear-gradient(${v.page},${v.page})` : `linear-gradient(${v.page},${v.page})`;
  const sh = dark ? '0,0,0' : parse(P(.35, .06 * k)).slice(0, 3).join();
  v.sheen = kind === 'metal' ? `linear-gradient(118deg,rgba(255,255,255,${dark ? .085 : .9}),transparent 34%,rgba(255,255,255,${dark ? .045 : .7}) 58%,transparent 86%)` : 'none';
  v.edge = kind === 'glass' ? (dark ? 'inset 0 1px 0 rgba(255,255,255,.22),inset 0 -18px 28px -26px rgba(255,255,255,.45),0 14px 34px rgba(3,10,18,.30)' : 'inset 0 1px 0 rgba(255,255,255,.95),inset 0 -18px 28px -26px rgba(255,255,255,.9),0 12px 28px rgba(40,70,100,.16)')
    : kind === 'metal' ? (dark ? `inset 0 1px 0 rgba(255,255,255,.20),inset 0 0 0 1px ${rgba(tint, .08)}` : `inset 0 1px 0 #ffffff,0 1px 3px rgba(${sh},.22)`) : dark || kind !== 'gradient' ? 'none' : `0 8px 26px rgba(${sh},.10)`;
  if (kind === 'glass') Object.assign(v, dark ? { 'g-top': 'rgba(20,42,66,.36)', 'g-claude': 'rgba(16,34,54,.76)', 'g-help': 'rgba(16,34,54,.88)', 'g-more': 'rgba(40,66,92,.95)', 'g-rim': 'rgba(255,255,255,.80)', 'g-rim2': 'rgba(255,255,255,.17)' } : { 'g-top': 'rgba(255,255,255,.44)', 'g-claude': 'rgba(246,250,255,.82)', 'g-help': 'rgba(246,250,255,.93)', 'g-more': 'rgba(255,255,255,.95)', 'g-rim': 'rgba(255,255,255,1)', 'g-rim2': 'rgba(255,255,255,.62)' });
  return { v, behind, panels };
}
const css = (id, kind, a, b, k, dark) => { const { v, behind } = make(kind, a, b, k, dark); return `[data-theme=${id}][data-mode=${dark ? 'dark' : 'light'}]{ /* behind: ${behind.join(' ')} */\n  ${Object.entries(v).map(([n, c]) => `--${n}:${c};`).join('')}\n}`; };
return { bars, LANE, HUES, CHARTS, hues, chartOf, pairFor, atHue, toPlace, KINDS, PRESETS, make, css, safe, oklch, parse, hex, over, lum, contrast, lch, lin, lab, seen, apart, EYES };
})();
if (typeof module !== 'undefined') module.exports = STYLE;
