(async () => {
  const nap = t => new Promise(r => setTimeout(r, t)), out = [];
  for (const [k] of LOOKS) for (const m of ['dark', 'light']) {
    theme(k, m); await nap(350);
    const R = q => { const e = document.querySelector(q); return e && !e.hidden ? e.getBoundingClientRect() : null; }, nav = [...document.querySelectorAll('#nav a')].pop().getBoundingClientRect(), right = R('.right'), bad = [];
    if (nav.right > innerWidth - 8) bad.push('menu wider than the window'); { const low = Math.max(0, ...[...document.querySelectorAll('#grid>.pan')].map(e => e.getBoundingClientRect().bottom)); if (!stacked() && low > R('#nav').top && document.querySelector('#board').scrollHeight <= document.querySelector('#board').clientHeight + 1) bad.push('the menu covers a panel by ' + Math.round(low - R('#nav').top)); } if (document.documentElement.scrollWidth > innerWidth) bad.push('page wider than window by ' + (document.documentElement.scrollWidth - innerWidth));
    const kids = [...document.querySelector('#tools').children].filter(e => e.offsetWidth), tops = new Set(kids.map(e => Math.round((e.getBoundingClientRect().top + e.getBoundingClientRect().bottom) / 20))); if (tops.size > 1) bad.push('toolbar wraps'); for (let i = 1; i < kids.length; i++) { const a = kids[i - 1].getBoundingClientRect(), b = kids[i].getBoundingClientRect(); if (a.right > b.left + 1 && Math.abs(a.top - b.top) < 9) bad.push('toolbar overlaps ' + Math.round(a.right - b.left)); }
    const tb = document.querySelector('#tools'); if (tb.scrollWidth > tb.clientWidth + 1) bad.push('toolbar cut by ' + (tb.scrollWidth - tb.clientWidth));
    for (const l of document.querySelectorAll('.lane')) { const n = l.querySelector('.n'), v = l.querySelector('.v'); if (n && v && n.scrollWidth > n.clientWidth + 1) bad.push('lane name cut: ' + n.textContent + ' by ' + (n.scrollWidth - n.clientWidth)); }
    for (const c of document.querySelectorAll('.p-programs .th button>span,.p-programs .cell')) if (c.scrollWidth > c.clientWidth + 1) { bad.push('column cut: ' + c.textContent); break; }
    for (const h of document.querySelectorAll('.panel>header')) if (h.offsetWidth && h.scrollWidth > h.clientWidth + 1) bad.push('panel heading cut: ' + h.textContent.trim().slice(0, 20));
    { const a = R('#strip'), b = R('.p-programs'), h = document.querySelector('#headline'); if (a && b && b.left > a.right - 1 && Math.abs(a.top - b.top) + Math.abs(a.bottom - b.bottom) > 1) bad.push('the two big panels are uneven'); if (h.parentNode.id === 'top' && h.offsetWidth && (h.getBoundingClientRect().right > right.left || h.getBoundingClientRect().left < R('.brand').right)) bad.push('headline over the header'); }
    if (bad.length) out.push(k + ' ' + m + ': ' + [...new Set(bad)].join('; '));
  }
  return out.length ? out : 'all fit';
})()
