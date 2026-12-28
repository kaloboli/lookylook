'use strict';
// ---------- icons: one drawing for each thing, painted in four ways ----------
// A drawing is a list of layers on a 32 by 32 sheet: a paint, a path, and a
// width when the layer is a line. icons.css says what each paint looks like in
// each style, so a new style is a set of colours and never a new drawing.
//   b body   s its shaded part   k dark inset   a bright part   l small light on
//   the body   w metal, paper   g gold contacts   y warm light   v screen
//   h shine   m a mark on top   o waves in the air
const box = (x, y, w, h, r = 1.5) => `M${x + r} ${y}h${w - 2 * r}a${r} ${r} 0 0 1 ${r} ${r}v${h - 2 * r}a${r} ${r} 0 0 1 ${-r} ${r}h${2 * r - w}a${r} ${r} 0 0 1 ${-r} ${-r}v${2 * r - h}a${r} ${r} 0 0 1 ${r} ${-r}z`;
const disc = (x, y, r) => `M${x - r} ${y}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0z`;
const legs = (n, from, step, f) => Array.from({ length: n }, (_, i) => f(from + i * step)).join('');
const fan = (x, y, r) => legs(5, 0, 72, a => { const p = (d, l) => [x + l * Math.cos((a + d) * Math.PI / 180), y + l * Math.sin((a + d) * Math.PI / 180)].map(v => v.toFixed(2)).join(' '); return `M${p(0, r * .3)}Q${p(6, r * .7)} ${p(44, r * .86)}`; });
const ART = {
  // inside the PC
  cpu: [['s', legs(4, 8.2, 4.7, v => box(v, 1.6, 1.7, 3.4, .5) + box(v, 27, 1.7, 3.4, .5) + box(1.6, v, 3.4, 1.7, .5) + box(27, v, 3.4, 1.7, .5))], ['b', box(4.4, 4.4, 23.2, 23.2, 2.6)], ['w', box(9, 9, 14, 14, 1.8)], ['h', 'M10.8 9h6.4L9 17.2v-6.4A1.8 1.8 0 0 1 10.8 9z'], ['m', 'M12.5 19.5h7M12.5 16.5h4', 1.5]],
  gpu: [['s', 'M1.5 5.5h2.8v20.5H1.5z'], ['b', box(4.3, 7, 26.2, 16, 2.4)], ['g', 'M8 23h11.5v2.8H8z'], ['k', disc(11.6, 15, 5.7) + disc(23.2, 15, 5.7)], ['a', fan(11.6, 15, 5.7) + fan(23.2, 15, 5.7), 1.6], ['a', disc(11.6, 15, 1.1) + disc(23.2, 15, 1.1)]],
  mem: [['g', legs(5, 4, 2.4, v => box(v, 20, 1.5, 4, .3)) + legs(5, 17.4, 2.4, v => box(v, 20, 1.5, 4, .3))], ['b', 'M2.5 9h27a1 1 0 0 1 1 1v3.2a1.5 1.5 0 0 0 0 3V21H1.5v-4.8a1.5 1.5 0 0 0 0-3V10a1 1 0 0 1 1-1z'], ['k', legs(4, 5, 5.9, v => box(v, 12, 4.3, 6, .7))], ['a', box(3.6, 6.8, 24.8, 2.4, 1)]],
  disk: [['g', legs(5, 9, 3, v => box(v, 25.5, 1.9, 3.5, .3))], ['b', box(4.5, 3.5, 23, 23, 2.6)], ['w', box(8, 7, 16, 11.5, 1.3)], ['m', 'M11 10.8h7M11 14.2h10', 1.5], ['l', disc(22.8, 22.5, 1.3)], ['k', box(8, 21.5, 9, 2, .9)]],
  board: [['b', box(3, 3, 26, 26, 2.4)], ['s', box(2, 6, 4, 9.5, .8)], ['w', box(9, 7.5, 9, 9, 1.2)], ['k', box(11.2, 9.7, 4.6, 4.6, .7)], ['l', box(20.6, 6.8, 1.9, 10.5, .6) + box(24, 6.8, 1.9, 10.5, .6)], ['k', box(8.5, 20, 14, 1.9, .6) + box(8.5, 24, 14, 1.9, .6)], ['g', disc(25.2, 22.9, 1.9)]],
  chip: [['g', legs(4, 8, 4.4, v => box(2, v, 5, 2, .5) + box(25, v, 5, 2, .5))], ['b', box(6.5, 4.5, 19, 23, 2.2)], ['l', disc(10.6, 8.7, 1.3)], ['m', 'M12 15.5h8M12 19.5h5', 1.6]],
  heatsink: [['s', box(4, 18.5, 24, 8.5, 1.8)], ['b', legs(5, 4.8, 4.9, v => box(v, 5, 2.9, 14.5, .8))], ['l', disc(8.2, 22.8, 1.2)], ['m', 'M13 22.8h9', 1.6]],
  jack: [['b', box(3.5, 4, 25, 24, 3)], ['k', 'M8 9h16v9.5h-3v3h-2.5V24h-5v-2.5H11v-3H8z'], ['g', legs(6, 9.7, 2.2, v => box(v, 9, 1.3, 4, .3))], ['l', disc(7.2, 6.5, 1) + disc(24.8, 6.5, 1)]],
  radio: [['b', box(3, 18.5, 26, 9, 2.4)], ['s', box(6, 5, 2.6, 14, 1.2) + box(23.4, 5, 2.6, 14, 1.2)], ['o', 'M12.3 13.6a5.3 5.3 0 0 1 7.4 0M10 10.3a8.7 8.7 0 0 1 12 0', 1.9], ['o', disc(16, 16.2, 1.3)], ['k', box(6.5, 22, 12, 2, .9)], ['l', disc(24.5, 23, 1.2)]],
  audio: [['b', 'M3.5 12a1.5 1.5 0 0 1 1.5-1.5h5L17 4.9a1 1 0 0 1 1.6.8v20.6a1 1 0 0 1-1.6.8l-7-5.6H5A1.5 1.5 0 0 1 3.5 20z'], ['s', 'M10 10.5v11H5A1.5 1.5 0 0 1 3.5 20v-8A1.5 1.5 0 0 1 5 10.5z'], ['o', 'M22 11.5a6.2 6.2 0 0 1 0 9M25 7.8a11.2 11.2 0 0 1 0 16.4', 2]],
  screen: [['s', 'M13 22h6l1 4.5h-8z'], ['s', box(8.5, 25.8, 15, 2.2, 1)], ['b', box(1.5, 4, 29, 19, 2)], ['v', box(3.5, 6, 25, 14.5, .9)], ['h', 'M4.4 6h11L6.8 20.5H4.4a.9.9 0 0 1-.9-.9V6.9a.9.9 0 0 1 .9-.9z']],
  bt: [['b', box(7, 2, 18, 28, 9)], ['m', 'M11.3 11.8l9 8.4-4.3 4V7.8l4.3 4-9 8.4', 2]],
  usb: [['w', box(10.5, 2.5, 11, 11, 1)], ['k', box(12.8, 5.5, 2.2, 2.6, .4) + box(17, 5.5, 2.2, 2.6, .4)], ['b', box(8, 12, 16, 17.5, 3)], ['l', disc(16, 24.5, 1.6)], ['m', 'M12.5 17.5h7', 1.5]],
  // around the home
  router: [['s', box(6, 4, 2.5, 15, 1.2) + box(14.75, 4, 2.5, 15, 1.2) + box(23.5, 4, 2.5, 15, 1.2)], ['b', box(2, 17, 28, 9.5, 2.8)], ['s', box(5.5, 26.2, 4, 2, .6) + box(22.5, 26.2, 4, 2, .6)], ['k', box(5, 20.5, 9, 2.3, 1)], ['l', disc(19, 21.7, 1.2) + disc(22.7, 21.7, 1.2) + disc(26.4, 21.7, 1.2)]],
  wifi: [['b', box(5, 22.5, 22, 6, 2.6)], ['l', disc(16, 25.5, 1.2)], ['o', 'M11.5 17.6a6.5 6.5 0 0 1 9 0M8 13.4a11.5 11.5 0 0 1 16 0M4.6 9.3a16.3 16.3 0 0 1 22.8 0', 2.2]],
  pc: [['b', box(8, 2.5, 16, 27, 2.2)], ['k', box(10.5, 5.5, 11, 3, .7)], ['k', disc(16, 20.5, 5.2)], ['a', fan(16, 20.5, 5.2), 1.5], ['l', disc(20, 11.8, 1)], ['m', 'M11.5 11.8h4', 1.4]],
  laptop: [['b', box(5, 5, 22, 17, 2)], ['v', box(7, 7, 18, 12.5, .8)], ['h', 'M7.8 7h8L9.6 19.5H7.8a.8.8 0 0 1-.8-.8V7.8a.8.8 0 0 1 .8-.8z'], ['s', 'M1.5 22h29v1.3a3 3 0 0 1-3 2.7h-23a3 3 0 0 1-3-2.7z'], ['k', box(13, 22, 6, 1.5, .6)]],
  phone: [['b', box(8.5, 1.8, 15, 28.4, 3.6)], ['v', box(10.3, 3.8, 11.4, 24.4, 2)], ['h', 'M12.3 3.8h6.5l-8.5 15V5.8a2 2 0 0 1 2-2z'], ['m', 'M14 25.8h4', 1.4]],
  tablet: [['b', box(5, 2.5, 22, 27, 2.8)], ['v', box(7.3, 5, 17.4, 22, 1.2)], ['h', 'M8.5 5h9L7.3 21.5V6.2A1.2 1.2 0 0 1 8.5 5z']],
  watch: [['s', 'M11.3 1.8h9.4l1.3 7H10zM10 23.2h12l-1.3 7h-9.4z'], ['b', box(7, 6.8, 18, 18.4, 5.2)], ['v', box(9.2, 9, 13.6, 14, 3.4)], ['m', 'M16 12.2V16l2.8 1.8', 1.7]],
  tv: [['s', 'M9 23.5h2.6l-2 4.3H6.8zM20.4 23.5H23l2.2 4.3h-2.8z'], ['b', box(1.2, 4.5, 29.6, 19.5, 1.6)], ['v', box(2.7, 6, 26.6, 16, .7)], ['h', 'M3.4 6h12L6.2 22H3.4a.7.7 0 0 1-.7-.7V6.7a.7.7 0 0 1 .7-.7z']],
  console: [['b', 'M9.8 8h12.4c3.6 0 5.9 2.6 7 6.6.9 3.4 1.3 6.3 1 8.3-.5 3.4-4 3.9-6 1.4L21 20.3H11l-3.2 4c-2 2.5-5.5 2-6-1.4-.3-2 .1-4.9 1-8.3C3.9 10.6 6.2 8 9.8 8z'], ['k', 'M9.2 10.7h2.4v2.4H14v2.4h-2.4v2.4H9.2v-2.4H6.8v-2.4h2.4z'], ['l', disc(22.3, 11.7, 1.3) + disc(22.3, 16.9, 1.3) + disc(19.7, 14.3, 1.3) + disc(24.9, 14.3, 1.3)]],
  speaker: [['b', box(7, 2, 18, 28, 3)], ['k', disc(16, 9, 3.2) + disc(16, 20.3, 6.4)], ['a', disc(16, 9, 1.2) + disc(16, 20.3, 2.6)]],
  camera: [['s', 'M14 21h4v4.5h-4z'], ['s', box(8.5, 25, 15, 3.4, 1.6)], ['b', disc(16, 12.5, 10)], ['k', disc(16, 12.5, 6)], ['v', disc(16, 12.5, 3.2)], ['h', disc(14.5, 11, 1.1)], ['l', disc(23, 19, 1.1)]],
  printer: [['w', box(8, 2.5, 16, 12, 1)], ['b', box(2.5, 10.5, 27, 13, 2.6)], ['k', box(7, 17.5, 18, 3, .8)], ['w', box(8.5, 19, 15, 10.5, 1)], ['m', 'M11.5 23h9M11.5 26.2h6', 1.4], ['l', disc(25.5, 14.3, 1.2)]],
  nas: [['b', box(4, 3, 24, 26, 2.8)], ['k', box(7, 6.5, 8, 16, 1) + box(17, 6.5, 8, 16, 1)], ['w', box(9.5, 9, 3, 1.7, .6) + box(19.5, 9, 3, 1.7, .6)], ['l', disc(8.5, 25.8, 1.1) + disc(12.2, 25.8, 1.1)], ['m', 'M19 25.8h5', 1.5]],
  home: [['y', 'M16 2.5a9.5 9.5 0 0 0-5.6 17.2c1.1.8 1.6 1.7 1.6 2.8h8c0-1.1.5-2 1.6-2.8A9.5 9.5 0 0 0 16 2.5z'], ['h', 'M11.5 6.7A6.4 6.4 0 0 0 9.5 12.5', 1.8], ['b', box(11.8, 23.5, 8.4, 2.5, 1) + box(13, 26.8, 6, 2.6, 1.2)], ['m', 'M13.5 13.5l2.5 2 2.5-2M16 15.5v6', 1.4]],
  globe: [['b', disc(16, 16, 13.5)], ['m', 'M2.8 16h26.4M4.7 9.5h22.6M4.7 22.5h22.6M16 2.5c-8 7.5-8 19.5 0 27M16 2.5c8 7.5 8 19.5 0 27', 1.5]],
  unknown: [['b', box(3.5, 3.5, 25, 25, 6)], ['m', 'M12 12.3a4 4 0 1 1 6 3.5c-1.3.8-2 1.5-2 3M16 23v.1', 2.6]],
  // what lag is blamed on
  frames: [['b', box(2, 5, 28, 19, 2.4)], ['k', 'M13 10l8 4.5-8 4.5z'], ['b', box(9, 26, 14, 2.3, 1)]],
  net: [['b', 'M10.5 3l7 7.5h-4.3V28H7.8V10.5H3.5zM21.5 29l-7-7.5h4.3V4h5.4v17.5h4.3z']],
  ping: [['b', disc(16, 25, 2.8)], ['b', 'M9.8 18.7a8.9 8.9 0 0 1 12.4 0M4.5 12.8a16.3 16.3 0 0 1 23 0', 3.6]],
  intr: [['b', legs(8, 0, 45, a => { const c = Math.cos(a * Math.PI / 180), s = Math.sin(a * Math.PI / 180), p = (r, t) => `${(16 + r * c - t * s).toFixed(2)} ${(16 + r * s + t * c).toFixed(2)}`; return `M${p(8, 3)}L${p(13.8, 2.1)}L${p(13.8, -2.1)}L${p(8, -3)}z`; }) + disc(16, 16, 10)], ['k', disc(16, 16, 4.2)]],
  power: [['b', 'M18.5 1.5L5.5 18h8.3l-2.3 12.5L26.5 13h-8.7z']],
  temp: [['b', 'M12 5.5a4 4 0 0 1 8 0v12.3a7 7 0 1 1-8 0z'], ['k', 'M14.7 11h2.6v9a3.7 3.7 0 1 1-2.6 0z']],
  win: [['b', box(4, 4, 11, 11, 1) + box(17, 4, 11, 11, 1) + box(4, 17, 11, 11, 1) + box(17, 17, 11, 11, 1)]],
};
// A resource keeps its colour here too. Everything else is plain metal and plastic.
const ARTC = { cpu: '--r-c', gpu: '--r-g', mem: '--r-m', disk: '--r-d', jack: '--r-n', radio: '--r-n' };
const ICONS = [['picture', 'Pictures', 'What it looks like'], ['tile', 'Tiles', 'White on colour'], ['duo', 'Two tones', 'Outline and tint'], ['line', 'Lines', 'As plain as it gets']];
const iconsNow = () => { const v = document.documentElement.dataset.icons; return ICONS.some(i => i[0] === v) ? v : 'picture'; };
function art(k) {
  const NS = 'http://www.w3.org/2000/svg', s = document.createElementNS(NS, 'svg'); s.setAttribute('viewBox', '0 0 32 32'); s.setAttribute('aria-hidden', 'true'); s.setAttribute('class', 'art');
  for (const [paint, d, w] of ART[k] || ART.unknown) { const p = document.createElementNS(NS, 'path'); p.setAttribute('d', d); p.setAttribute('class', paint + (w ? ' ln' : '')); if (w) p.style.strokeWidth = w; s.append(p); }
  return s;
}
// thing is the icon of a piece of hardware or a device at home
function thing(k) { const e = el('span', 'ic dev'); if (ARTC[k]) e.style.setProperty('--ac', `var(${ARTC[k]})`); e.append(art(k)); return e; }
