'use strict';
// ---------- archiving: off the lists, still on record ----------
// The same small thing everywhere: a mark at the end of a row, Delete on the
// keyboard, "Archive" in the right-click menu, and always an undo.
S.oldLag = null; // what's too far back to be sent at the start, fetched when the Lag page wants it
const put_away = f => !!(f.arch || f.known), allLag = () => S.oldLag ? [...S.oldLag.values(), ...S.inc.values()] : [...S.inc.values()];
const shelves = { lag: () => allLag(), flag: () => [...S.flags.values()], event: () => [...S.events.values()] };
function setArch(what, ids, on) { const want = new Set(ids); for (const x of shelves[what]()) if (want.has(what === 'event' ? x.key : x.id)) x.arch = what === 'flag' ? (on ? Date.now() : 0) : on; }
function relist() {
  lookList(); if (S.page === 'board') { lagList(); rail(); headline(); return; }
  const top = $('#page').scrollTop; if (S.page === 'lag') lagPage(); else if (S.page === 'flags') flagsPage(); else if (S.page === 'log' && S.logDraw) S.logDraw(); $('#page').scrollTop = top;
}
const ARCHN = { lag: ['Archived', 'moments archived'], flag: ['Archived. It comes back if it happens again.', 'flags archived. They come back if they happen again.'], event: ['Archived. It comes back if Windows logs it again.', 'entries archived. They come back if Windows logs them again.'] };
async function archive(what, ids, on = true, quiet) {
  if (!ids.length) return;
  try { const v = await api('/api/archive', { what, ids, on }); if (!v.ids) return toast('That’s no longer on record'); setArch(what, v.ids, on); relist(); if (!quiet) toast(!on ? 'Back on the list' : v.ids.length > 1 ? `${v.ids.length} ${ARCHN[what][1]}` : ARCHN[what][0], () => archive(what, v.ids, !on, true)); } catch (e) { toast(e.message); }
}
async function loadLags() {
  if (S.oldLag) return; S.oldLag = new Map(); try { const l = await api('/api/lags'); for (const i of l) if (!S.inc.has(i.id)) S.oldLag.set(i.id, i); if (S.page === 'lag' && S.oldLag.size) relist(); } catch { S.oldLag = null; }
}
// tuck gives a row its mark. It's for the mouse; keyboards have Delete, and both have the menu.
function tuck(r, what, ids, on = true) {
  const s = el('span', 'tuck'); s.append(svg(on ? GLYPH.box : GLYPH.unbox, 1.5)); s.title = on ? 'Archive (Delete)' : 'Put back on the list'; s.setAttribute('aria-hidden', 'true');
  r.tuck = () => archive(what, ids, on); s.onclick = e => { e.stopPropagation(); r.tuck(); }; r.classList.add('tucks'); r.append(s); return r;
}
function tuckKey(e) {
  const r = e.target.closest && e.target.closest('.tucks'); if (!r) return false; const l = $$('.tucks'), n = l.indexOf(r), box = r.parentNode; r.tuck();
  setTimeout(() => { const a = $$('.tucks'), t = a[Math.min(n, a.length - 1)]; if (t && (document.activeElement === document.body || !document.activeElement)) t.focus({ preventScroll: true }); }, 250); return !!box;
}
const archItem = (what, id, x) => x.old ? { t: 'Put back on the list', off: 'It’s too far back for that' } : x.arch ? { t: 'Put back on the list', fn: () => archive(what, [id], false) } : { t: 'Archive', k: 'Delete', fn: () => archive(what, [id]) };
