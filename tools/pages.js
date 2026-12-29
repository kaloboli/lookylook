(async () => { const nap = t => new Promise(r => setTimeout(r, t)), out = [];
  for (const [k, m] of [['mono-ink', 'dark'], ['pastel-lilac', 'light']]) { theme(k, m);
  for (const h of ['programs', 'network', 'network/home', 'network/extensions', 'devices', 'lag', 'flags', 'log', 'tuning', 'settings', 'settings/look', 'settings/claude', 'settings/keys', 'settings/data', 'board']) { location.hash = '#' + h; await nap(700); const P = $('#page');
    if (document.documentElement.scrollWidth > innerWidth + 1) out.push([k, m, h, 'page wider by', document.documentElement.scrollWidth - innerWidth].join(' ')); if (P.scrollWidth > P.clientWidth + 1) out.push([k, m, h, 'content wider by', P.scrollWidth - P.clientWidth].join(' '));
    for (const b of $$('#page .box .row,#page .bar,#page .trh')) if (b.offsetWidth && b.scrollWidth > b.clientWidth + 2) { out.push([k, m, h, 'row cut', b.className, b.scrollWidth - b.clientWidth].join(' ')); break; } } }
  theme('mono-ink', 'system'); return out.length ? out : 'all pages fit'; })()
