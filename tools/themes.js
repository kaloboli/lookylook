// themes.js: checks every set of colours. Text against every surface it can sit on, the six chart
// colours against each other and against lag, also for colour-blind eyes. Run: node tools/themes.js
const fs = require('fs'), K = require('../ui/style.js'), css = fs.readFileSync(require('path').join(__dirname, '../ui/themes.css'), 'utf8'); let fails = 0, n = 0;
for (const m of css.matchAll(/^\[data-theme=([\w-]+)\]\[data-mode=(\w+)\]\{ \/\*(?: kept by hand,)? behind: ([^*]+) \*\/\n([^}]+)\}/gm)) {
  const t = Object.fromEntries([...m[4].matchAll(/--([\w-]+):([^;]+)/g)].map(d => [d[1], d[2].trim()])), dark = m[2] === 'dark', out = [], low = {}; n++;
  const on = (a, b, s, min) => { const v = K.contrast(t[a], s); low[a] = Math.min(low[a] ?? 99, v); if (v < min - .005) out.push(`${a} on ${b} ${v.toFixed(2)} < ${min} (${s})`); }, lay = (a, b) => K.hex(K.over(K.parse(a), K.parse(b))), mix = (a, b, p) => { const x = K.seen(a), y = K.seen(b), z = x.map((v, i) => v * p + y[i] * (1 - p)); return K.oklch(z[0], Math.hypot(z[1], z[2]), Math.atan2(z[2], z[1]) * 180 / Math.PI); };
  for (const w of m[3].trim().split(' ')) {
    const panel = lay(t.panel, w), raise = lay(t.raise, panel), pop = lay(t.pop, w), hot = lay(t.lagbg, panel), soft = lay(t.soft, panel);
    for (const [a, l, min] of [['ink', [['page', w]], 4.5], ['ink', [['panel', panel], ['raise', raise], ['pop', pop]], 7], ['ink2', [['page', w], ['panel', panel], ['raise', raise], ['pop', pop]], 4.5], ['ink3', [['panel', panel], ['raise', raise], ['pop', pop]], 4.5], ['s1', [['panel', panel], ['raise', raise]], 4.5], ['lag', [['panel', panel]], 3], ['bad', [['panel', panel]], 4.5], ['warn', [['panel', panel]], 4.5], ['ok', [['panel', panel]], 4.5]]) for (const [b, s] of l) on(a, b, s, min);
    on('ink', 'lagbg', hot, 4.5); on('ink', 'soft', soft, 4.5); on('s1', 'soft', soft, 3.4);
    for (const k of 'cgpdnm') { on('r-' + k, 'panel', panel, dark ? 3.5 : 1.95); t.tone = mix(t['r-' + k], t.ink, dark ? .72 : .52); on('tone', 'panel (' + k + ')', panel, 4); }
  }
  for (const [a, b] of [['onwarn', 'warnf'], ['onbad', 'bad'], ['onlag', 'lag'], ['page', 'ink'], ['ons1', 's1'], ['ons1', 's2'], ['onfill', 'fill'], ['onfill', 'fill2']]) on(a, b, t[b], 4.5);
  if (K.apart(t.s1, t.lag) < 8) out.push(`accent looks like lag, ${K.apart(t.s1, t.lag).toFixed(1)}`);
  let near = 99, cvd = 99, any = 99; const r = [...'cgpdnm'].map(k => t['r-' + k]);
  r.forEach((a, i) => { if (K.apart(a, t.lag) < 11) out.push(`${'cgpdnm'[i]} looks like lag, ${K.apart(a, t.lag).toFixed(1)}`); for (let j = i + 1; j < 6; j++) { const d = K.apart(a, r[j]); any = Math.min(any, d); if (j === i + 1) { near = Math.min(near, d); cvd = Math.min(cvd, K.apart(a, r[j], 'protan'), K.apart(a, r[j], 'deutan')); } } });
  const [kind, id] = m[1].split('-'), preset = (K.PRESETS[kind] || []).find(p => p[0] === id), bar = preset ? K.bars(kind, preset[4]) : { near: 15, any: 9, eyes: 6 };
  if (near < bar.near) out.push(`neighbours only ${near.toFixed(1)} apart`); if (any < bar.any) out.push(`two colours only ${any.toFixed(1)} apart`); if (cvd < bar.eyes) out.push(`neighbours only ${cvd.toFixed(1)} apart for colour-blind eyes`);
  fails += out.length; console.log(`${(m[1] + ' ' + m[2]).padEnd(16)} text ${low.ink.toFixed(1)}, second ${low.ink2.toFixed(1)}, third ${low.ink3.toFixed(1)}, readings ${low.tone.toFixed(1)} | charts ${near.toFixed(0)} apart, ${cvd.toFixed(0)} colour-blind, any two ${any.toFixed(0)}`); for (const o of new Set(out)) console.log('   ✗', o);
}
console.log(fails || n !== 62 ? `${fails} to fix, ${n} sets` : '30 presets and high contrast, dark and light: all pass'); process.exitCode = fails || n !== 62 ? 1 : 0;
