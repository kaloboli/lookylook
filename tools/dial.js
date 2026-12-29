// dial.js: a script for look.sh: draws the Dial at many panel sizes and checks that every text is whole and none covers another
(async () => {
  const SIZES = [740, 940, 1100, 1300, 1700, 2400].flatMap(w => [250, 330, 400, 560, 700, 860, 1200].map(h => [w, h])).concat([[480, 400], [480, 700], [600, 560], [600, 860]]);
  setLook('dial'); await new Promise(r => setTimeout(r, 1500));
  const c = $('#dial'), P = CanvasRenderingContext2D.prototype, real = P.fillText, bad = [], was = S.pin; let list = null, sizes = 0;
  P.fillText = function (s, x, y, most) { if (list && this.canvas === c) { const m = this.measureText(s), n = Math.min(m.width, most ?? 1e9), h = parseFloat(this.font.match(/([\d.]+)px/)[1]) * .7, l = this.textAlign === 'center' ? x - n / 2 : this.textAlign === 'right' ? x - n : x; list.push({ s, l, r: l + n, t: y - h / 2, b: y + h / 2, squeezed: m.width > n + 1 }); } return real.apply(this, most == null ? [s, x, y] : [s, x, y, most]); };
  try {
    for (const [w, h] of SIZES) for (const pin of [null, S.last.t - 60e3]) for (const calm of [CALM.mode, 'avg']) {
      Object.assign(c.style, { width: w + 'px', height: h + 'px' }); const mode = CALM.mode; for (const on of [null, 'n']) { dialOn = on; S.pin = pin; CALM.mode = calm; list = []; drawDial(); CALM.mode = mode; dialOn = null; sizes++; const at = `${w}x${h}${pin ? ' rewound' : ''}: `;
      for (const a of list) { if (a.l < 0 || a.t < 0 || a.r > w || a.b > h) bad.push(at + a.s + ' is cut off'); if (a.squeezed) bad.push(at + a.s + ' is squeezed'); for (const b of list) if (a !== b && a.l < b.r && b.l < a.r && a.t < b.b && b.t < a.b) bad.push(at + a.s + ' covers ' + b.s); } }
    }
  } finally { P.fillText = real; S.pin = was; c.style.width = c.style.height = ''; list = null; drawDial(); }
  return bad.length ? [...new Set(bad)] : 'all whole at ' + sizes + ' sizes and states';
})()
