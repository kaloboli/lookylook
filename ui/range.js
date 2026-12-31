'use strict';
// ---------- which stretch of time is shown ----------
// One button says it, on the Board and on Programs, Network and a program's own
// page. Behind it: a slider for how much, the moments worth going to, and a
// field that reads what you type. The arrows go back and forward by as much as
// is shown.
//
// A stretch is { span } in seconds up to now, { since } from a moment up to now,
// or { from, to } in the past.
const HOUR = 36e5, DAY = 864e5, MOST = 30 * 86400; // the minutes are kept for 30 days
const STOPS = [60, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400, 172800, 259200, 604800, 1209600, MOST];
const spanText = s => s < 100 ? Math.round(s) + ' s' : s < 5940 ? Math.round(s / 60) + ' min' : s < 172800 ? ago(Math.round(s / 60) * 6e4) : ago(s * 1000);
const lastText = s => 'Last ' + (Math.round(s) === 86400 ? '24 h' : Math.round(s) === 3600 ? 'hour' : spanText(s));
const midnight = (t, plus = 0) => { const d = new Date(t); d.setHours(0, 0, 0, 0); d.setDate(d.getDate() + plus); return d.getTime(); }; // by the calendar, so a day of 23 or 25 hours is still a day
const dayText = t => midnight(t) === midnight(Date.now()) ? 'Today' : midnight(t) === midnight(Date.now(), -1) ? 'Yesterday' : new Date(t).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
function stretchText(a, b) {
  const d0 = midnight(a), d1 = midnight(b), fine = b - a < 12e4;
  if (a === d0 && b === d1 && b > a) return d1 === midnight(a, 1) ? dayText(a) : dayText(a) + ' to ' + dayText(midnight(b, -1));
  return (d0 === midnight(Date.now()) ? '' : dayText(a) + ', ') + clock(a, fine) + ' to ' + (d0 === d1 || b === midnight(a, 1) ? '' : dayText(b) + ', ') + clock(b, fine);
}
const timeText = r => r.span ? lastText(r.span) : r.since ? r.since === midnight(Date.now()) ? 'Today' : 'Since ' + (sameDay(r.since, Date.now()) ? '' : dayText(r.since) + ', ') + clock(r.since, false) : stretchText(r.from, r.to);
const rangeEnds = (r, now = Date.now()) => r.span ? [now - r.span * 1000, now] : r.since ? [r.since, now] : [r.from, r.to];
// The same length, one step back or forward. Whole days stay whole days.
function stepRange(r, d) {
  const now = Date.now(), [a, b] = rangeEnds(r, now), whole = a === midnight(a) && (r.since || b === midnight(b)); let f, t;
  if (whole) { const n = Math.max(1, Math.round((midnight(b - 1, 1) - a) / DAY)); f = midnight(a, d * n); t = midnight(f, n); if (t > now) return n === 1 ? { since: f } : { span: n * 86400 }; }
  else { f = a + d * (b - a); t = b + d * (b - a); if (t >= now - 1000) return { span: (b - a) / 1000 }; }
  return { from: f, to: t };
}

// ---------- reading what was typed ----------
const UNITS = { s: 1, sec: 1, secs: 1, second: 1, seconds: 1, m: 60, min: 60, mins: 60, minute: 60, minutes: 60, h: 3600, hr: 3600, hrs: 3600, hour: 3600, hours: 3600, d: 86400, day: 86400, days: 86400, w: 604800, week: 604800, weeks: 604800 };
const WEEK = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'], MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'];
function readLength(s) {
  if (UNITS[s] >= 60 && s.length > 1) return UNITS[s]; // "last hour"
  let n = 0; const rest = s.replace(/(\d+(?:[.,]\d+)?)\s*([a-z]+)/g, (all, v, u) => UNITS[u] ? (n += parseFloat(v.replace(',', '.')) * UNITS[u], '') : all); return n && !rest.replace(/and|\s/g, '') ? n : 0;
}
function readDay(s, now) { // a day's midnight, the latest one that isn't still to come
  if (s === 'today') return midnight(now); if (s === 'yesterday') return midnight(now, -1);
  const w = /^(sun|mon|tue|wed|thu|fri|sat)[a-z]*$/.exec(s); if (w) return midnight(now, -((new Date(now).getDay() - WEEK.indexOf(w[1]) + 7) % 7));
  let d, m, x; if ((x = /^(\d{1,2})(?:st|nd|rd|th)?\s+([a-z]{3})[a-z]*$/.exec(s))) { d = +x[1]; m = MONTHS.indexOf(x[2]); } else if ((x = /^([a-z]{3})[a-z]*\s+(\d{1,2})(?:st|nd|rd|th)?$/.exec(s))) { d = +x[2]; m = MONTHS.indexOf(x[1]); } else if ((x = /^(\d{1,2})[/.](\d{1,2})\.?$/.exec(s))) { d = +x[1]; m = x[2] - 1; } else return null;
  if (!(m >= 0 && m < 12)) return null; const y = new Date(now).getFullYear(), at = n => new Date(n, m, d), v = at(y) > now ? at(y - 1) : at(y); return v.getDate() === d && v.getMonth() === m ? v.getTime() : null;
}
function readClock(s) { // minutes after midnight
  if (s === 'midnight') return 0; if (s === 'noon') return 720; const x = /^(\d{1,2})(?:[:.](\d{2}))?\s*(am|pm)?$/.exec(s); if (!x) return null;
  let h = +x[1]; const m = +(x[2] || 0); if (x[3]) { if (h < 1 || h > 12) return null; h = h % 12 + (x[3] === 'pm' ? 12 : 0); } return h > 24 || m > 59 || h === 24 && m ? null : h * 60 + m;
}
function readPoint(s, now) { // { day, min }, either of which can be missing
  s = s.trim().replace(/^(at|on)\s+/, ''); if (s === 'now') return { now: true }; const day = readDay(s, now); if (day != null) return { day }; const min = readClock(s); if (min != null) return { min };
  for (const x of s.matchAll(/,?\s+(?:at\s+)?/g)) { const a = s.slice(0, x.index), b = s.slice(x.index + x[0].length), d = readDay(a, now), m = readClock(b); if (d != null && m != null) return { day: d, min: m }; const d2 = readDay(b, now), m2 = readClock(a); if (d2 != null && m2 != null) return { day: d2, min: m2 }; }
  return null;
}
const onClock = (day, min) => { const d = new Date(day); d.setHours(0, min, 0, 0); return d.getTime(); };
function readRange(text, now = Date.now()) { // a stretch, or { say } with what is wrong
  const s = text.toLowerCase().replace(/[–—]/g, '-').replace(/\s+/g, ' ').trim(), no = say => ({ say }); if (!s) return null;
  const n = readLength(s.replace(/^(the )?(last|past) /, '')); if (n) return n < 20 ? no('That’s under 20 seconds') : n > MOST ? no('30 days is the most that’s kept') : { span: Math.round(n) };
  if (s === 'this week') return { since: midnight(now, -((new Date(now).getDay() + 6) % 7)) };
  const since = /^since (.+)$/.exec(s), two = since ? null : /^(?:from |between )?(.+?)(?: to | until | till | and |\s?-\s?)(.+)$/.exec(s), a = readPoint(since ? since[1] : two ? two[1] : s, now), b = two && readPoint(two[2], now), ahead = no('That’s still to come');
  if (!a || a.now || two && !b) return no('Try 45 min, yesterday, or 20:00 to 23:00');
  const today = midnight(now), start = a.day != null ? onClock(a.day, a.min || 0) : onClock(today, a.min) > now ? onClock(midnight(now, -1), a.min) : onClock(today, a.min); if (start >= now) return ahead;
  if (since || b && b.now) return now - start > MOST * 1000 ? no('30 days is the most that’s kept') : { since: start };
  let end;
  if (!two) { if (a.min == null) end = midnight(start, 1); else return { from: start - 3e5, to: Math.min(now, start + 3e5) }; } // one time on its own: ten minutes around it
  else if (b.day != null) end = b.min == null ? midnight(b.day, 1) : onClock(b.day, b.min); else { end = onClock(midnight(start), b.min); if (end <= start) end = onClock(midnight(start, 1), b.min); }
  if (end <= start) return no('The end is before the start'); if (end - start > MOST * 1000) return no('30 days is the most that’s kept'); return end >= now ? { since: start } : { from: start, to: end };
}

// ---------- moments worth going to ----------
function moments(board) {
  const now = Date.now(), out = [{ t: 'Today', r: { since: midnight(now) } }], y = midnight(now, -1); if ((S.since || now) < midnight(now)) out.push({ t: 'Yesterday', r: { from: y, to: midnight(now) } });
  let on = null, game = null; S.day.forEach((p, i) => { if (i && p.t - S.day[i - 1].t > 6e5) on = p.t; if (!p.gm) return; if (game && game.id === p.gm && p.t - game.b < 6e5) game.b = p.t; else game = { id: p.gm, a: p.t, b: p.t }; });
  if (on && now - on > 6e4) out.push({ t: 'Since the PC came on', r: { since: on } });
  if (game && game.b - game.a > 3e5 && game.a > S.day[0].t) { // one that runs since before the day read here has no known start
    const still = now - game.b < 4e5; out.push({ t: still ? 'This game' : 'Last game', sub: app(game.id).name, r: still ? { since: game.a } : { from: game.a, to: Math.min(now, game.b + 12e4) } }); }
  const l = [...S.inc.values()].filter(i => isLag(i) && !i.arch).sort((a, b) => b.t0 - a.t0)[0]; if (l) out.push({ t: 'Last lag', sub: why(l), at: l.t0, r: { from: l.t0 - 3e5, to: Math.min(now, l.t1 + 3e5) }, open: board ? l.id : null });
  return out;
}
const typed = () => (store('typed') || []).filter(x => typeof x === 'string').slice(0, 3);

// ---------- the button ----------
function rangeButton(who) { // who: get, set, and slide while the slider is moving
  const w = el('div', 'when-is'), arrow = (d, say) => { const b = btn('step', '', () => { closePick(); who.set(stepRange(who.get(), d)); }); b.append(svg(d < 0 ? 'M10 3L5 8l5 5' : 'M6 3l5 5-5 5', 1.8)); b.title = say; b.setAttribute('aria-label', say); return b; };
  const back = arrow(-1, 'The same length before this'), on = arrow(1, 'The same length after this'), b = btn('when', '', e => { if (popBy === b && closePick()) return; closePick(); rangePick(b, who); if (!e.detail) $('#pop input').focus(); }), t = el('span'); b.setAttribute('aria-haspopup', 'dialog'); b.setAttribute('aria-expanded', 'false'); add(b, el('i'), t);
  add(w, back, b, on); w.show = () => {
    const r = who.get(), now = Date.now(), s = timeText(r), live = !r.to; if (t.textContent !== s) { t.textContent = s; b.setAttribute('aria-label', 'Time shown: ' + s); b.title = 'Change the time shown. The wheel makes it longer or shorter'; }
    b.classList.toggle('live', live); on.disabled = live; back.disabled = rangeEnds(r, now)[0] <= (S.since || 0);
  };
  b.addEventListener('wheel', e => { if (e.ctrlKey || !e.deltaY) return; e.preventDefault(); const t = Date.now(); if (t - (b.at || 0) < 90) return; b.at = t; const r = who.get(); if (!r.to) who.set({ span: nextStop(r, e.deltaY > 0 ? 1 : -1) }); }, { passive: false });
  ctx(w, () => ({ title: { text: 'Time shown', sub: timeText(who.get()) }, items: [...moments(who.board).map(m => ({ t: m.t, sub: m.sub, fn: () => m.open ? openIncident(m.open) : who.set(m.r) })), SEP, { t: 'Choose another', k: who.board ? 'R' : '', fn: () => rangePick(b, who) }] }));
  w.open = () => rangePick(b, who); w.b = b; w.show(); return w;
}
// The slider ends where the recording does, so no place on it is empty.
const stopsNow = () => { const have = (Date.now() - (S.since || Date.now())) / 1000, i = STOPS.findIndex(s => s >= Math.max(have, 3600)); return i < 0 ? STOPS : STOPS.slice(0, i + 1); };
const nearStop = (l, s) => l.reduce((n, v, i) => Math.abs(Math.log(v / s)) < Math.abs(Math.log(l[n] / s)) ? i : n, 0);
function nextStop(r, d) { const l = stopsNow(), [a, b] = rangeEnds(r), s = (b - a) / 1000; return d > 0 ? l.find(v => v > s * 1.01) || l[l.length - 1] : l.slice().reverse().find(v => v < s * .99) || l[0]; }

function rangePick(b, who) {
  const p = $('#pop'), l = stopsNow(), r = who.get(), now = Date.now(), [a, z] = rangeEnds(r, now); p.replaceChildren(); p.className = 'times'; p.setAttribute('aria-label', 'Time shown'); popBy = b; b.setAttribute('aria-expanded', 'true');
  const say = el('b', '', r.span ? lastText(r.span) : timeText(r)), s = el('input'), ticks = el('div', 'ticks'), at = i => i / (l.length - 1); s.type = 'range'; s.min = 0; s.max = l.length - 1; s.step = 1; s.value = nearStop(l, (z - a) / 1000); s.setAttribute('aria-label', 'How much time');
  const show = () => { const v = l[s.value]; s.style.setProperty('--at', at(s.value)); s.setAttribute('aria-valuetext', lastText(v)); }; show(); let wait, sent = 0;
  const send = v => { sent = v; who.set({ span: v }, true); };
  s.oninput = () => { show(); const v = l[s.value]; say.textContent = lastText(v); if (who.slide) { clearTimeout(wait); wait = setTimeout(() => send(v), 70); } };
  s.onchange = () => { clearTimeout(wait); if (sent !== l[s.value]) send(l[s.value]); };
  for (const [v, t] of [[300, '5 min'], [3600, '1 h'], [86400, '24 h'], [604800, '7 days'], [MOST, '30 days']]) { const i = l.indexOf(v); if (i < 0) continue; const x = btn('', t, () => { s.value = i; show(); say.textContent = lastText(v); send(v); }); x.style.setProperty('--at', at(i)); ticks.append(x); }
  add(p, add(el('div', 'much'), say, s, ticks));
  const box = el('div', 'moments'), row = (m, forget) => { const e = btn('', '', () => { closePick(); m.open ? openIncident(m.open) : who.set(m.r); }), n = add(el('span'), m.t); if (m.sub) n.append(el('small', '', m.sub)); const w = m.at ? when(m.at) : m.w ?? (m.r.to ? stretchText(m.r.from, m.r.to) : 'since ' + timeText(m.r).replace(/^Since /, '').replace('Today', '00:00').replace(/^Yesterday/, 'yesterday')); add(e, n, el('em', '', w === m.t ? '' : w)); if (forget) ctx(e, () => ({ title: { text: m.t }, items: [{ t: 'Take it off this list', fn: forget }] })); box.append(e); };
  for (const m of moments(who.board)) row(m);
  for (const t of typed()) { const v = readRange(t); if (v && !v.say) { const w = timeText(v); row({ t: cap(t), r: v, w: w.toLowerCase().replace(/,/g, '') === t || v.span ? '' : w }, () => { store('typed', typed().filter(x => x !== t)); toast('Off the list'); }); } }
  const f = el('input'), hint = el('small', 'hint'), form = el('form'); f.type = 'text'; f.maxLength = 60; f.placeholder = 'Or type: 45 min, mon 20:00 to 23:00'; f.autocomplete = 'off'; f.spellcheck = false; f.setAttribute('aria-label', 'Type a time'); hint.setAttribute('role', 'status');
  const old = v => v && !v.say && rangeEnds(v)[1] < (S.since || 0) ? { say: 'The recording starts ' + when(S.since) } : v;
  f.oninput = () => { const v = old(readRange(f.value)); hint.textContent = !v ? '' : v.say || timeText(v); hint.classList.toggle('no', !!(v && v.say)); };
  form.onsubmit = e => { e.preventDefault(); const v = old(readRange(f.value)), t = f.value.trim().toLowerCase(); if (!v) return; if (v.say) { hint.textContent = v.say; hint.classList.add('no'); return; } if (!(v.span ? STOPS.includes(v.span) : moments().some(m => timeText(m.r) === timeText(v)))) store('typed', [t, ...typed().filter(x => x !== t)].slice(0, 3)); closePick(); who.set(v); };
  add(p, box, add(form, f, hint)); p.hidden = false;
  const q = b.getBoundingClientRect(); p.style.maxHeight = innerHeight - q.bottom - 20 + 'px'; p.style.left = Math.max(8, Math.min(innerWidth - p.offsetWidth - 8, q.left + q.width / 2 - p.offsetWidth / 2)) + 'px'; p.style.top = q.bottom + 8 + 'px';
}
