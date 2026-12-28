// palettes.js: writes the forty sets of colours into ui/themes.css, between its two marks.
// A theme is a handful of hues. What each colour may be follows from them: text is pushed until
// it can be read on everything it sits on, and the six resource colours are searched for the
// brightest set that stays apart, also for colour-blind eyes. Run: node tools/palettes.js
const fs = require('fs'), path = require('path'), K = require('./colour.js'), file = path.join(__dirname, '../ui/themes.css');

// h, c: hue and strength of the surfaces. wall: the colours glowing behind the panels.
// s: the accent, and what it fades into. r: processor, graphics, power, disk, network, memory.
// v: how vivid the charts are. 35 to 65 is left out of r: that is orange, and orange means lag.
const T = {
  slate: { h: 265, c: .040, wall: [258, 295, 225], s: [258, 290], r: [255, 200, 88, 345, 158, 298], v: .19 },
  graphite: { h: 270, c: .005, wall: [], s: [250, 250], r: [248, 178, 92, 12, 142, 300], v: .19 },
  windows: { h: 255, c: .012, wall: [245, 285, 205], s: [245, 230], r: [248, 215, 85, 330, 165, 280], v: .16, solid: 1 },
  glass: { h: 245, c: .05, wall: [205, 262, 45, 285], s: [245, 215], r: [240, 180, 85, 350, 145, 300], v: .19, clear: 1 },
  oled: { h: 260, c: .0, wall: [], s: [262, 300], r: [258, 188, 95, 355, 145, 310], v: .23, black: 1 },
  cobalt: { h: 262, c: .095, wall: [255, 240, 280], s: [235, 215], r: [225, 190, 95, 345, 160, 285], v: .16, deep: 1 },
  fjord: { h: 240, c: .035, wall: [225, 165, 300], s: [225, 190], r: [235, 170, 100, 325, 205, 280], v: .115 },
  ocean: { h: 225, c: .055, wall: [215, 190, 250], s: [205, 185], r: [240, 185, 100, 285, 160, 215], v: .16 },
  mint: { h: 180, c: .038, wall: [175, 150, 215], s: [172, 150], r: [180, 135, 98, 230, 158, 275], v: .15 },
  forest: { h: 148, c: .036, wall: [145, 115, 175], s: [142, 115], r: [145, 105, 78, 18, 190, 120], v: .15 },
  citrus: { h: 115, c: .032, wall: [105, 130, 80], s: [122, 100], sl: [138, 125], r: [125, 95, 160, 0, 200, 80], v: .20 },
  sunset: { h: 345, c: .050, wall: [350, 30, 300], s: [8, 340], r: [345, 85, 300, 15, 325, 275], v: .20 },
  ember: { h: 22, c: .045, wall: [22, 10, 40], s: [14, 0], r: [18, 80, 345, 95, 5, 70], v: .19 },
  sakura: { h: 355, c: .040, wall: [350, 320, 15], s: [355, 330], r: [355, 310, 88, 335, 155, 285], v: .17 },
  dusk: { h: 300, c: .055, wall: [300, 335, 270], s: [300, 340], r: [295, 340, 85, 10, 260, 320], v: .18 },
  espresso: { h: 60, c: .028, wall: [65, 40, 85], s: [75, 60], sl: [82, 74], sf: [82, 74], r: [75, 120, 95, 15, 175, 340], v: .12 },
  royal: { h: 160, c: .042, wall: [160, 95, 180], s: [88, 80], sl: [160, 175], r: [90, 160, 75, 15, 185, 310], v: .14 },
  terminal: { h: 150, c: .030, wall: [150, 170], s: [150, 165], r: [150, 185, 112, 90, 140, 210], v: .19 },
  neon: { h: 290, c: .070, wall: [335, 215, 290], s: [335, 295], r: [205, 330, 105, 5, 145, 295], v: .27 },
  contrast: { h: 0, c: 0, wall: [], s: [95, 95], r: [245, 185, 95, 350, 145, 300], v: .21, hard: 1 },
};

// Yellow is only yellow when it's light; blue and violet hold their colour further down.
const glow = H => { const d = Math.abs(((H - 100 + 540) % 360) - 180); return d < 28 ? .87 : d < 62 ? .82 : .75; };
// On white a yellow has to stay light or it turns brown; greens sit in between.
const ink = H => { const d = Math.abs(((H - 92 + 540) % 360) - 180); return d < 26 ? .76 : d < 75 ? .67 : .61; };
const push = (c, on, min, dir) => { let [L, C, H] = K.lch(c); for (let i = 0; i < 90 && on.some(s => K.contrast(c, s) < min); i++) { L += dir * .007; c = K.oklch(L, C, H); } return c; };
let seed = 7; const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;

// The brightest six that stay apart. Neighbours count most, since that is how they meet in a table.
function six(t, dark, on, lag) {
  const lo = dark ? .64 : .48, hi = dark ? .90 : .78, min = L => dark ? 3.6 : L > .70 ? 2 : 2.6;
  const make = p => p.map(([L, C, H]) => K.oklch(L, C, H));
  const cost = (p, x) => {
    let s = 0; const e = x.map(c => [K.seen(c), K.seen(c, 'protan'), K.seen(c, 'deutan')]), d = (a, b, k) => 100 * Math.hypot(...a[k].map((v, i) => v - b[k][i])), l = [K.seen(lag), K.seen(lag, 'protan'), K.seen(lag, 'deutan')];
    for (let i = 0; i < 6; i++) {
      for (const u of on) s += 60 * Math.max(0, min(p[i][0]) - K.contrast(x[i], u)); s += 1.2 * Math.max(0, 16 - d(e[i], l, 0));
      for (let j = i + 1; j < 6; j++) { const n = j === i + 1; s += (n ? 5 : 1.5) * Math.max(0, (n ? 19 : 14) - d(e[i], e[j], 0)) + (n ? 5 : .7) * Math.max(0, (n ? 9.5 : 6) - Math.min(d(e[i], e[j], 1), d(e[i], e[j], 2))); }
      const h = Math.abs(((p[i][2] - t.r[i] + 540) % 360) - 180); s += .11 * Math.max(0, h - 4) + 40 * Math.max(0, t.v - K.lch(x[i])[1]) + (dark ? 14 * Math.abs(p[i][0] - glow(p[i][2])) : 22 * Math.abs(p[i][0] - ink(p[i][2])));
    } return s;
  };
  let best = null, bc = 1e9;
  for (let run = 0; run < 5; run++) {
    let p = t.r.map((H, i) => [lo + (hi - lo) * (.3 + .4 * ((i + run) % 2)), t.v, H]), x = make(p), c = cost(p, x);
    for (let n = 0; n < 2600; n++) {
      const q = p.map(v => v.slice()), i = Math.floor(rnd() * 6), a = 1 - n / 2600, o = q[i]; o[0] = Math.min(hi, Math.max(lo, o[0] + (rnd() - .5) * .16 * a)); o[1] = Math.min(t.v * 1.2, Math.max(t.v * .7, o[1] + (rnd() - .5) * .06 * a)); o[2] += (rnd() - .5) * 26 * a;
      const H = ((o[2] % 360) + 360) % 360; if (Math.abs(((o[2] - t.r[i] + 540) % 360) - 180) > 16 || H > 33 && H < 68) continue;
      const y = x.slice(); y[i] = K.oklch(...o); const d = cost(q, y); if (d < c || rnd() < Math.exp((c - d) / (3 * a + .01))) { p = q; x = y; c = d; }
      if (c < bc) { bc = c; best = x.slice(); }
    }
  } return best;
}

const rgba = (h, a) => { const p = K.parse(h); return `rgba(${p[0]},${p[1]},${p[2]},${a})`; }, SPOT = [['70% 80%', '0% 0%'], ['65% 85%', '100% 8%'], ['75% 70%', '72% 108%'], ['60% 65%', '8% 104%']];
const H1 = (t, i) => (t.sf || t.s)[i];
function make(name, dark) {
  const t = T[name], { h, c } = t, v = {}, dir = dark ? 1 : -1, O = K.oklch;
  const deep = t.deep && dark ? .06 : 0;
  v.page = t.black || t.hard ? (dark ? '#000000' : '#ffffff') : dark ? O(.185 + deep, c * 1.2, h) : O(.925, c * .75, h);
  const panel = t.black ? (dark ? '#0b0c0f' : '#f5f6f8') : t.hard ? v.page : dark ? O(.245 + deep, c * 1.2, h) : '#ffffff';
  const blob = t.wall.map((w, i) => dark ? O((t.clear ? .44 : .42) + deep * .5, t.clear ? .12 : c < .02 ? .06 : .14, w) : O(t.clear ? .85 : .87, t.clear ? .085 : c < .03 ? .05 : .085, w));
  const alpha = !t.wall.length ? 1 : t.clear ? (dark ? .50 : .62) : t.solid ? (dark ? .82 : .78) : dark ? .74 : .80;
  v.panel = alpha < 1 ? rgba(t.clear && dark ? '#07121f' : panel, alpha) : panel;
  // every backdrop a panel can end up with: bare page, or the middle of any glow
  const behind = [v.page, ...blob.map(b => K.hex(K.over(K.parse(rgba(b, .9)), K.parse(v.page))))], panels = behind.map(b => K.hex(K.over(K.parse(v.panel), K.parse(b))));
  const near = panels.slice().sort((a, b) => K.lum(a) - K.lum(b)), P = dark ? near[near.length - 1] : near[0];
  const pl = K.lch(P);
  v.raise = t.hard ? (dark ? '#1e1e1e' : '#ececec') : t.black ? (dark ? '#191b20' : '#e9ebef') : t.clear ? (dark ? 'rgba(255,255,255,.10)' : 'rgba(18,52,92,.06)') : dark ? O(Math.max(.305 + deep, pl[0] + .045), c * 1.25, h) : O(.945, c * .55, h);
  const raises = panels.map(p => K.hex(K.over(K.parse(v.raise), K.parse(p))));
  v.pop = t.clear ? (dark ? 'rgba(16,34,54,.62)' : 'rgba(250,252,255,.76)') : t.black && dark ? '#15171b' : t.hard ? v.page : dark ? O(.29 + deep, c * 1.1, h) : O(.985, c * .2, h);
  const pops = behind.map(b => K.hex(K.over(K.parse(v.pop), K.parse(b)))), all = [...panels, ...raises, ...pops], out = [...behind];
  const tint = dark ? O(.90, Math.min(.05, c + .012), h) : O(.30, Math.min(.07, c * 1.4), h);
  v.line = t.hard ? (dark ? '#6b6b6b' : '#767676') : rgba(tint, dark ? .10 : .11); v.line2 = t.hard ? (dark ? '#c9c9c9' : '#3a3a3a') : dark ? O(.47 + deep, c * 1.3, h) : O(.80, c * 1.1, h);
  v.ink = t.hard ? (dark ? '#ffffff' : '#000000') : push(dark ? O(.97, c * .25, h) : O(.225, Math.min(.06, c * 1.1), h), [...all, ...out], 7.3, dir);
  v.ink2 = t.hard ? (dark ? '#f0f0f0' : '#161616') : push(dark ? O(.79, Math.min(.05, c * .8), h) : O(.45, Math.min(.07, c * 1.3), h), [...all, ...out], 4.9, dir);
  v.ink3 = t.hard ? (dark ? '#dcdcdc' : '#2b2b2b') : push(dark ? O(.70, Math.min(.05, c * .9), h) : O(.51, Math.min(.07, c * 1.3), h), all, 4.6, dir);
  const vivid = Math.min(.24, t.v * 1.15);
  v.s1 = t.hard ? (dark ? '#ffe100' : '#0040c8') : push(dark ? O(glow(t.s[0]), vivid, t.s[0]) : O(.56, vivid, (t.sl || t.s)[0]), all, 4.55, dir);
  v.s2 = t.hard ? v.s1 : push(dark ? O(glow(t.s[1]), vivid, t.s[1]) : O(.56, vivid, (t.sl || t.s)[1]), all, 4.55, dir);
  const on = dark ? O(.17, .03, t.s[0]) : '#ffffff'; v.ons1 = K.contrast(on, v.s1) >= 4.5 && K.contrast(on, v.s2) >= 4.5 ? on : dark ? '#000000' : '#ffffff';
  // Filled buttons and tabs: on white the readable accent is too dark to shine, so greens, teals and golds get a bright fill with dark text.
  const fresh = !dark && !t.hard && [0, 1].every(i => { const H = (t.sf || t.s)[i]; return H > 40 && H < 235; });
  v.fill = fresh ? O(H1(t, 0) < 115 ? .85 : .80, vivid, H1(t, 0)) : v.s1; v.fill2 = fresh ? O(H1(t, 1) < 115 ? .87 : .82, vivid, H1(t, 1)) : v.s2; v.onfill = fresh ? O(.20, .04, t.s[0]) : v.ons1;
  v.soft = rgba(v.s1, dark ? .18 : .13);
  v.lag = push(dark ? '#ff7a2b' : '#cb4700', [...all, ...out], 3.4, dir); v.bad = push(dark ? '#ff6b6f' : '#d0232f', all, 4.6, dir); v.warn = push(dark ? '#ffbe2e' : '#a06200', all, 4.6, dir); v.ok = push(dark ? '#3ddc84' : '#0a8542', all, 4.55, dir);
  v.lagbg = rgba(v.lag, dark ? .20 : .13); v.sel = rgba(v.s1, dark ? .17 : .13);
  v.onlag = dark ? '#1d0a00' : '#ffffff'; v.onbad = dark ? '#240406' : '#ffffff'; v.onwarn = t.hard && !dark ? '#ffffff' : '#1b1300'; v.warnf = dark || t.hard ? v.warn : '#ffb92e';
  const r = six(t, dark, panels, v.lag); ['c', 'g', 'p', 'd', 'n', 'm'].forEach((k, i) => v['r-' + k] = r[i]);
  v.halo = t.clear ? (dark ? 'rgba(13,30,48,.72)' : 'rgba(255,255,255,.75)') : P;
  if (t.wall.length) v.wall = blob.map((b, i) => `radial-gradient(${SPOT[i][0]} at ${SPOT[i][1]},${rgba(b, .9)},transparent 72%)`).join(',') + `,linear-gradient(${v.page},${v.page})`;
  const sh = dark ? '0,0,0' : K.parse(O(.35, .06, h)).slice(0, 3).join();
  v.edge = t.hard ? `inset 0 0 0 2px ${v.ink}` : t.black ? (dark ? 'inset 0 0 0 1px #1d1f25' : 'none') : name === 'neon' ? `inset 0 0 0 1px ${rgba(v.s1, dark ? .42 : .30)},0 0 34px ${rgba(v.s2, dark ? .20 : .14)}`
    : t.clear ? (dark ? 'inset 0 1px 0 rgba(255,255,255,.22),inset 0 -18px 28px -26px rgba(255,255,255,.45),0 14px 34px rgba(3,10,18,.30)' : 'inset 0 1px 0 rgba(255,255,255,.95),inset 0 -18px 28px -26px rgba(255,255,255,.9),0 12px 28px rgba(40,70,100,.16)')
      : dark ? `inset 0 1px 0 ${rgba(tint, .09)},0 10px 30px rgba(${sh},.24)` : `0 1px 2px rgba(${sh},.06),0 10px 30px rgba(${sh},.09)`;
  if (t.clear) Object.assign(v, dark ? { 'g-top': 'rgba(20,42,66,.36)', 'g-claude': 'rgba(16,34,54,.76)', 'g-help': 'rgba(16,34,54,.88)', 'g-more': 'rgba(40,66,92,.95)', 'g-rim': 'rgba(255,255,255,.80)', 'g-rim2': 'rgba(255,255,255,.17)' } : { 'g-top': 'rgba(255,255,255,.44)', 'g-claude': 'rgba(246,250,255,.82)', 'g-help': 'rgba(246,250,255,.93)', 'g-more': 'rgba(255,255,255,.95)', 'g-rim': 'rgba(255,255,255,1)', 'g-rim2': 'rgba(255,255,255,.62)' });
  v.behind = behind.join(' '); return v;
}
const ROWS = [['page', 'panel', 'raise', 'pop', 'line', 'line2'], ['ink', 'ink2', 'ink3'], ['s1', 's2', 'ons1', 'fill', 'fill2', 'onfill', 'soft', 'sel'], ['r-c', 'r-g', 'r-p', 'r-d', 'r-n', 'r-m'], ['lag', 'lagbg', 'bad', 'warn', 'warnf', 'ok', 'onlag', 'onbad', 'onwarn'], ['halo', 'edge'], ['wall'], ['g-top', 'g-claude', 'g-help', 'g-more', 'g-rim', 'g-rim2']];
if (require.main === module) {
  let css = fs.readFileSync(file, 'utf8'); const only = process.argv.slice(2), out = [];
  for (const n in T) for (const dark of [true, false]) {
    const v = make(n, dark), head = `[data-theme=${n}][data-mode=${dark ? 'dark' : 'light'}]`;
    out.push(`${head}{ /* behind: ${v.behind} */\n` + ROWS.map(r => r.filter(k => v[k]).map(k => `--${k}:${v[k]};`).join('')).filter(Boolean).map(l => '  ' + l).join('\n') + '\n}');
  }
  css = css.replace(/(\/\* palettes: written by tools\/palettes\.js \*\/\n)[\s\S]*?(\/\* palettes end \*\/)/, (_, a, b) => a + out.join('\n') + '\n' + b); fs.writeFileSync(file, css); console.log(out.length + ' sets written');
}
