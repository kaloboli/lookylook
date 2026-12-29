(async () => {
  const nap = t => new Promise(r => setTimeout(r, t)), out = [], ok = (n, v) => out.push((v ? 'ok   ' : 'FAIL ') + n), say = () => ($('#toast') || {}).textContent, at = async h => { location.hash = '#' + h; await nap(900); };
  const live = () => [...S.inc.values()].filter(i => !i.arch && !normal(i)).length;
  await at('lag'); const n0 = live(), rows = () => $$('#page .inc:not(.hd)');
  const g = rows()[0]; g.click(); await nap(200); ok('group opens', $$('#page .part').length >= 2);
  const p = $('#page .part'); ok('mark hidden until hover', getComputedStyle(p.querySelector('.tuck')).display === 'none'); p.focus(); p.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', bubbles: true })); await nap(700); ok('Delete key archives one: ' + (n0 - live()), live() === n0 - 1); out.push('toast: ' + say() + ' | focus on ' + document.activeElement.className);
  const h = rows().find(r => r.getAttribute('aria-expanded') === 'false'); h.querySelector('.tuck').click(); await nap(700); const n1 = live(); ok('group archives, left ' + n1, n1 < n0 - 5); out.push('toast: ' + say());
  const u = $('#toast button'); ok('undo there', !!u); if (u) u.click(); await nap(700); ok('undo works', live() > n1);
  const f = $('#page .filter'); f.focus(); f.value = 'steam'; f.dispatchEvent(new Event('input')); await nap(200); ok('search keeps focus', document.activeElement === $('#page .filter')); ok('search narrows: ' + rows().length, rows().length === 1); S.lagFind = ''; lagPage();
  $$('#page .bar button').find(b => b.textContent === 'Archive all').click(); await nap(800); ok('archive all, left ' + live(), live() <= 1); out.push('empty: ' + ($('#page .empty') || {}).textContent); ok('offenders gone', !$('#page .off'));
  await at('board'); out.push('headline: ' + ($('#headline') || $('h1').parentNode).textContent.slice(0, 120)); ok('board lag list empty', $('.p-lag .scroll').textContent.includes('All archived'));
  $('.p-look>header>.lnk').click(); await nap(900); out.push('look: ' + $('.p-look .scroll').textContent + ' | ' + say() + ' | badge hidden ' + $('#nflags').hidden);
  await at('flags'); out.push('flags: ' + $('#page').textContent.slice(0, 200)); S.flagShelf = true; flagsPage(); ok('flags on the archive shelf: ' + $$('#page .fl').length, $$('#page .fl').length >= 4);
  await at('log'); $$('#page .seg button').find(b => b.textContent.startsWith('Archived')).click(); await nap(200); out.push('log archived: ' + $('#page .box').textContent.slice(0, 120));
  await at('lag'); S.lagShelf = true; lagPage(); ok('lag on the archive shelf: ' + rows().length, rows().length > 5); rows()[0].dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, clientX: 300, clientY: 400 })); await nap(200); out.push('menu: ' + $$('#menu button, .menu button').map(b => b.textContent).join(' / '));
  return out;
})()
