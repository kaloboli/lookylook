// New versions: one quiet line above the page, and a row in Settings.
const updateDo = what => api('/api/update', { what }).then(u => { S.up = u; updateBar(); return u; });
const updateBusy = { checking: 'Looking for a new version', fetching: 'Fetching the new version', switching: 'Switching over. Recording pauses for a few seconds.' };

function updateSays() {
  const u = S.up;
  if (updateBusy[u.stage]) return updateBusy[u.stage];
  if (u.err) return u.err;
  if (u.version) return `${u.version} is ready.`;
  return (u.checked ? `This is the newest version, looked up at ${clock(u.checked)}. ` : `This is ${S.version}. `) + 'When on, it asks GitHub at each start and once a day. Nothing about you or this PC is sent.';
}
function updateBtn() {
  const u = S.up, b = btn('ghost', u.version ? 'Update' : 'Look now', () => { b.disabled = true; u.version ? updateGo() : updateDo('check').then(n => { if (!n.version) toast('This is the newest version'); }).catch(e => toast(e.message)); });
  b.disabled = !!updateBusy[u.stage]; return b;
}
function updateGo() {
  // The answer never comes when the switch works: the recorder that would give it has closed.
  updateDo('install').catch(e => { if (!(e instanceof TypeError)) toast(e.message); });
}
function updateBar() {
  const bar = $('#update'), u = S.up, p = bar.querySelector('p'), yes = $('#uyes'), no = $('#uno'); bar.hidden = true;
  const was = store('version'); if (S.version && was !== S.version) { store('version', S.version); if (was) toast('LookyLook is now ' + S.version); }
  if (!u || !u.can || S.demo || !$('#welcome').hidden) return;
  const show = (t, y, yf, n, nf) => { p.textContent = t; yes.hidden = !y; no.hidden = !n; yes.textContent = y; no.textContent = n; yes.onclick = yf; no.onclick = nf; bar.hidden = false; };
  const save = v => { S.set.updates = v; api('/api/settings', { settings: S.set }).catch(e => toast(e.message)); };
  if (u.stage === 'fetching' || u.stage === 'switching') return show(updateBusy[u.stage], '', null, '', null);
  if (u.version && store('skip') !== u.version) return show(`LookyLook ${u.version} is ready. ${(u.notes || []).join(' ')}`, 'Update', updateGo, 'Later', () => { store('skip', u.version); updateBar(); });
  if (!S.set.updates) show('Let LookyLook look for new versions, at each start and once a day? It asks GitHub, and sends nothing about you or this PC.', 'Yes', () => { save('on'); updateBar(); updateDo('check').catch(() => { }); }, 'No', () => { save('off'); updateBar(); toast('You can look for updates in Settings'); });
}
