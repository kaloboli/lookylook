// Real problem, false alarm and archiving, on Programs, Flags and the Windows log.
(async () => {
  const nap = t => new Promise(r => setTimeout(r, t)), out = [], ok = (n, v) => out.push((v ? 'ok   ' : 'FAIL ') + n), say = () => ($('#toast') || {}).textContent, at = async h => { location.hash = '#' + h; await nap(1100); };
  const rows = () => $$('.knowing .insr'), foot = t => $$('.insfoot .lnk').find(b => b.textContent.startsWith(t)), word = (r, t) => [...r.querySelectorAll('.tray>span')].find(s => s.textContent === t).click(), undo = () => $('#toast button').click();
  await at('programs'); const n0 = S.ins.length; out.push('findings: ' + S.ins.map(insText).join(' | ')); ok('nothing archived yet', !foot('Archived'));
  word(rows()[0], 'Archive'); await nap(700); ok('archives one', S.ins.length === n0 - 1 && !!foot('Archived, 1')); out.push(say());
  undo(); await nap(700); ok('undo', S.ins.length === n0 && !foot('Archived'));
  word(rows()[1], 'False alarm'); await nap(700); ok('false alarm leaves the list', S.ins.length === n0 - 1 && S.insAway[0].mark === -1); out.push(say());
  undo(); await nap(900); ok('undo false alarm', S.ins.length === n0 && S.ins.every(i => !i.mark));
  word(rows()[2], 'Real problem'); await nap(700); ok('real goes first and stays', S.ins.length === n0 && S.ins[0].mark === 1 && rows()[0].textContent.includes('You: real problem')); out.push(say());
  word(rows()[1], 'False alarm'); await nap(700); foot('Archived').click(); await nap(200); ok('shelf shows it', rows().length === 1 && rows()[0].textContent.includes('You: false alarm'));
  word(rows()[0], 'Put back'); await nap(700); ok('put back clears it', S.ins.length === n0 && !S.insAway.length);
  const r = rows()[1]; r.focus(); r.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', bubbles: true })); await nap(700); ok('Delete key', S.ins.length === n0 - 1);
  if (foot('Archive all')) { foot('Archive all').click(); await nap(900); }
  ok('archive all', !S.ins.length && $('.insfoot').textContent.includes('Nothing stands out')); takeInsights(await api('/api/insights')); ok('server agrees', !S.ins.length && S.insAway.length >= n0);
  foot('Archived').click(); await nap(200); foot('Put all back').click(); await nap(900); ok('all back', S.ins.length === n0);
  await at('flags'); const fl = () => $$('#page .fl'), f0 = fl().length; if (!$('#page .judge')) { fl()[0].click(); await nap(300); }
  $$('#page .judge button')[0].click(); await nap(700); ok('flag marked real, stays', fl().length === f0 && fl()[0].textContent.includes('You: real problem'));
  $$('#page .judge button')[1].click(); await nap(700); ok('flag marked false, leaves', fl().length === f0 - 1); out.push(say());
  undo(); await nap(900); ok('undo gives back the first mark', fl().length === f0 && fl()[0].textContent.includes('You: real problem'));
  await at('log'); const ev = () => $$('#page .ev:not(.hd)'), e0 = ev().length; ev()[0].click(); await nap(200); $$('#page .judge button')[1].click(); await nap(800); ok('log entry false, leaves', ev().length === e0 - 1); out.push(say());
  return out;
})()
