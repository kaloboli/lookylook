'use strict';
// ---------- archiving: off the lists, still on record ----------
// The same small thing everywhere: a mark at the end of a row, Delete on the
// keyboard, "Archive" in the right-click menu, and always an undo.
S.oldLag = null; // what's too far back to be sent at the start, fetched when the Lag page wants it
const put_away = f => !!(f.arch || f.known || f.mark < 0), allLag = () => S.oldLag ? [...S.oldLag.values(), ...S.inc.values()] : [...S.inc.values()];
const shelves = { lag: () => allLag(), flag: () => [...S.flags.values()], event: () => [...S.events.values()], finding: () => [...S.ins, ...S.insAway], beat: () => [...S.beats.values()] };
S.beats = new Map();
const idOf = (what, x) => what === 'event' || what === 'finding' ? x.key : x.id;
function setArch(what, ids, on) {
  const want = new Set(ids); for (const x of shelves[what]()) if (want.has(idOf(what, x))) { x.arch = what === 'flag' ? (on ? Date.now() : 0) : on; if (!on && x.mark < 0) x.mark = 0; }
  if (what === 'finding') resort();
}
// a false alarm is put away too, and comes back when it's no longer called that
function setMark(what, ids, v) {
  const want = new Set(ids); for (const x of shelves[what]()) if (want.has(idOf(what, x))) { if (v < 0 || x.mark < 0) x.arch = v < 0 ? (what === 'flag' ? Date.now() : true) : what === 'flag' ? 0 : false; x.mark = v; }
  if (what === 'finding') resort();
}
S.insAway = []; S.insDraw = null;
function takeInsights(l) { S.ins = l.filter(i => !i.arch); S.insAway = l.filter(i => i.arch); }
function resort() { const l = [...S.ins, ...S.insAway]; takeInsights([...l.filter(i => i.mark > 0), ...l.filter(i => !(i.mark > 0)).sort((a, b) => b.score - a.score)]); if (S.page === 'programs' && S.insDraw) S.insDraw(); for (const p of S.page === 'board' ? on('programs') : []) programs(p); }
function relist() {
  lookList(); if (S.page === 'board') { lagList(); rail(); headline(); return; }
  const top = $('#page').scrollTop; if (S.page === 'lag') lagPage(); else if (S.page === 'flags') flagsPage(); else if (S.page === 'log' && S.logDraw) S.logDraw(); $('#page').scrollTop = top;
}
const ARCHN = { lag: ['Archived', 'moments archived'], flag: ['Archived. It comes back if it happens again.', 'flags archived. They come back if they happen again.'], beat: ['Archived. It comes back if it starts again another time.'], event: ['Archived. It comes back if Windows logs it again.', 'entries archived. They come back if Windows logs them again.'], finding: ['Archived', 'findings archived. Each comes back when it has something new to say.'] };
// when a finding on the Programs page speaks up again; internal/hub/marks.go decides
const BACK = { unsigned: 'if the file changes', new: '', blame: 'with its next lag moment', hang: 'if it stops responding again' }, backWhen = i => i.kind in BACK ? BACK[i.kind] : 'if it’s still so tomorrow';
const FALSE_SAYS = { flag: f => f.file ? 'It stays quiet unless the file changes.' : 'It won’t be raised again.', event: () => 'It stays quiet, also when Windows logs it again.', finding: i => i.kind === 'unsigned' ? 'It stays quiet unless the file changes.' : i.kind === 'new' ? '' : 'It stays quiet unless it gets twice as bad.' };
async function archive(what, ids, on = true, quiet) {
  if (!ids.length) return; const one = what === 'finding' && ids.length === 1 && shelves.finding().find(x => x.key === ids[0]), back = one ? backWhen(one) : '';
  try { const v = await api('/api/archive', { what, ids, on }); if (!v.ids) return toast('That’s no longer on record'); setArch(what, v.ids, on); relist(); if (!quiet) toast(!on ? 'Back on the list' : v.ids.length > 1 && what !== 'beat' ? `${v.ids.length} ${ARCHN[what][1]}` : back ? `Archived. It comes back ${back}.` : ARCHN[what][0], () => archive(what, v.ids, !on, true)); } catch (e) { toast(e.message); }
}
// judge keeps whether something was a real problem (1) or a false alarm (-1). Pressing the same one again takes it back.
async function judge(what, x, v, quiet) {
  const id = idOf(what, x), was = x.mark || 0, away = !!x.arch; if (v === was) v = 0;
  try {
    const r = await api('/api/mark', { what, ids: [id], vote: v }); if (!r.ids) return toast('That’s no longer on record'); setMark(what, [id], v); relist(); if (quiet) return;
    toast([v > 0 ? 'Marked as a real problem.' : v < 0 ? 'Marked as a false alarm.' : 'Mark taken off.', v < 0 ? FALSE_SAYS[what](x) : ''].filter(Boolean).join(' '), async () => { const now = shelves[what]().find(y => idOf(what, y) === id) || x; await judge(what, now, was || now.mark, true); if (!!now.arch !== away) await archive(what, [id], away, true); });
  } catch (e) { toast(e.message); }
}
const judgeItems = (what, x) => [{ t: 'A real problem', on: x.mark > 0, fn: () => judge(what, x, 1) }, { t: 'A false alarm', on: x.mark < 0, fn: () => judge(what, x, -1) }];
const markText = x => x.mark > 0 ? 'You: real problem' : x.mark < 0 ? 'You: false alarm' : '';
function judgeBox(what, x) {
  const d = el('div', 'rate judge'), b = (t, v) => { const k = btn('ghost', t, e => { e.stopPropagation(); judge(what, x, v); }); k.setAttribute('aria-pressed', String((x.mark || 0) === v)); return k; };
  return add(d, el('span', '', 'Is this a real problem?'), b('Real problem', 1), b('False alarm', -1));
}
// The same choices in words, for the rows on the Programs page, where nothing opens in place
function tray(r, i) {
  const s = el('span', 'tuck tray'), b = (t, on, fn, title) => { const k = el('span', on ? 'on' : '', t); if (title) k.title = title; k.onclick = e => { e.stopPropagation(); fn(); }; s.append(k); };
  s.setAttribute('aria-hidden', 'true'); r.tuck = () => archive('finding', [i.key], !i.arch); b('Real problem', i.mark > 0, () => judge('finding', i, 1)); b('False alarm', i.mark < 0, () => judge('finding', i, -1)); b(i.arch ? 'Put back' : 'Archive', false, r.tuck, i.arch ? '' : 'Delete');
  r.classList.add('tucks'); r.append(s); return r;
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
