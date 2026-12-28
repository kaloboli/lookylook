// colour.js: the colour arithmetic that palettes.js (makes the themes) and themes.js (checks them) share.
// OKLCH throughout: lightness 0 to 1, chroma, hue in degrees.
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
module.exports = { oklch, parse, hex, over, lum, contrast, lch, lin, lab, seen, apart, EYES };
