'use strict';
// ---------- the home network: what's on it, and is each device fine ----------
const HOMEK = { router: 'Router', wifi: 'Network box', pc: 'Computer', laptop: 'Laptop', phone: 'Phone', tablet: 'Tablet', watch: 'Watch', tv: 'TV or streaming box', console: 'Games console', speaker: 'Speaker', printer: 'Printer', camera: 'Camera', nas: 'Network drive', home: 'Smart home' };
S.home = null; S.homeOpen = new Set(); S.homeSum = null; S.homeFind = '';
const homeOn = () => S.page === 'network' && S.netview === 'home';
const homeIcon = k => thing(ART[k] ? k : 'unknown');
const mbit = v => v >= 1e9 ? (v / 1e9).toFixed(1).replace('.0', '') + ' Gbit/s' : Math.round(v / 1e6) + ' Mbit/s';
const people = 'Phones, tablets, watches and laptops only show whether they’re connected now. LookyLook keeps no record of when they come and go.';

function homeBadge(s, quiet) {
  const old = S.homeSum; S.homeSum = s; const n = s.on ? s.look + s.new : 0, b = $('#nnet'), a = $('#nethome');
  b.hidden = !n; b.textContent = n; b.title = [s.look && `${s.look} not doing well`, s.new && `${s.new} new`].filter(Boolean).join(', ');
  a.textContent = s.on ? `${s.count} ${s.count === 1 ? 'device' : 'devices'} at home` + (s.look ? `, ${s.look} ${s.look > 1 ? 'need' : 'needs'} a look` : s.new ? `, ${s.new} new` : '') : 'See devices at home'; a.hidden = !s.can && !s.on;
  if (old && !quiet) for (const g of s.gone || []) if (!(old.gone || []).includes(g)) toast(g + ' stopped answering');
}
async function loadHome(watch) { const v = await api('/api/net' + (watch ? '?watch=1' : '')); S.home = v; homeBadge(v.sum, true); return v; }
const homeDo = (what, d, x) => api('/api/net', { what, id: d ? d.id : '', ...x }).then(v => { S.home = v; homeBadge(v.sum, true); if (homeOn()) homeDraw(); return v; });
const homeTry = (what, d, x, said) => homeDo(what, d, x).then(() => said && toast(said)).catch(e => toast(e.message));

// ---------- this PC, the router, the internet: where is the weak link? ----------
function way() { // the numbers and the verdict on each half come from the recorder, which judges lag by the same rule
  const v = S.home || {}, l = v.link, g = (v.way || {}).router || { n: 0 }, i = (v.way || {}).inet || { n: 0 }, wifi = l && l.wifi, out = { a: { s: 'ok' }, b: { s: 'ok' }, say: '', todo: '' };
  const off = x => x.n < 10, none = x => x.lost >= x.n, lost = x => `losing ${Math.max(1, Math.round(x.lost / x.n * 100))}% of checks`;
  out.a.t = off(g) ? 'Not measured' : none(g) ? (none(i) ? 'No answer' : 'Ignores pings') : 'Answers in ' + ms(g.mid); out.b.t = off(i) ? 'Not measured' : none(i) ? 'No answer' : 'Answers in ' + ms(i.mid);
  const fix = wifi ? 'Move closer to the router, use its 5 GHz network, or use a cable.' : 'Try another cable, then another port on the router.', explains = !none(g) && (g.mid > 25 || g.lost / g.n >= i.lost / Math.max(1, i.n) / 2);
  if (!off(g) && none(g) && none(i)) { out.a.s = 'cut'; out.say = 'This PC can’t reach your router.'; out.todo = wifi ? 'Check that you’re on the right Wi-Fi, then restart the router.' : 'Check the cable at both ends, then restart the router.'; return out; }
  if (!off(g) && g.bad && explains) { out.a.s = 'weak'; if (g.lost) { out.a.t = cap(lost(g)); out.say = `The weak point is between this PC and your router: it’s ${lost(g)}. Everything behind it suffers too.`; } else out.say = `The weak point is between this PC and your router: it takes ${ms(g.mid)} to answer, and under 10 ms is normal.`; out.todo = fix; }
  else if (!off(i) && none(i)) { out.b.s = 'cut'; out.say = 'Your router answers, but the internet doesn’t.'; out.todo = 'Restart the router. If that doesn’t help, it’s your provider.'; }
  else if (!off(i) && i.bad) { out.b.s = 'weak'; out.b.t = cap(lost(i)); out.say = `The weak point is beyond your router: the internet side is ${lost(i)}, while the router itself answers.`; out.todo = 'Restart the modem once. If it stays this way, send your provider the times from the Lag page.'; }
  else if (l && !wifi && l.speed > 0 && l.speed <= 1e8) { out.a.s = 'weak'; out.say = `Your cable is running at only ${mbit(l.speed)}. Nearly all routers and PCs manage ten times that.`; out.todo = 'Usually a damaged or old cable. Swap it, then try another port on the router.'; }
  return out;
}
function wayBox(v, w) {
  const l = v.link, g = v.gate, r = v.router, box = el('div', 'box way'), open = r && S.homeOpen.has(r.id);
  const node = (k, name, sub, fn) => { const e = fn ? btn('wnode', '', fn) : el('div', 'wnode'); add(e, homeIcon(k), add(el('span', 't'), el('b', '', name), el('small', '', sub))); return e; };
  const line = (x, under) => add(el('div', 'wline ' + x.s), el('span', 'wt', x.t), el('i'), el('small', '', under));
  const rn = node('router', r ? r.name : 'Router', l ? l.router : 'Not connected', r ? () => { open ? S.homeOpen.delete(r.id) : S.homeOpen.add(r.id); homeDraw(); } : null); if (r) { rn.append(chev(open)); rn.setAttribute('aria-expanded', String(open)); ctx(rn, () => homeMenu(r)); }
  const mine = S.last ? S.last.ni : 0, all = g && g.rated ? Math.max(g.inRate || 0, mine) : 0;
  add(box, node('screen', 'This PC', l ? l.me : ''), line(w.a, l ? (l.wifi ? 'Wi-Fi' : 'Cable') + (l.speed ? ' at ' + mbit(l.speed) : '') : ''), rn, line(w.b, g && g.rated ? `Everyone at home ↓ ${rate(all)}, this PC ↓ ${rate(mine)}` : g && g.maxDown ? 'Line of ' + mbit(g.maxDown) : ''), node('globe', 'Internet', g && g.online === 'no' ? 'Router says it’s down' : g && g.uptime ? 'Up for ' + ago(g.uptime * 1000) : S.set.pingHost || ''));
  return box;
}

// ---------- one device ----------
function dayStrip(d) {
  const w = el('span', 'strip24'), c = el('canvas'), tip = el('span', 'tip'); tip.hidden = true; add(w, c, tip);
  const slot = Math.floor(Date.now() / 9e5), h = v => .22 + .78 * Math.min(1, Math.log10(Math.max(1, v)) / 3), slow = v => d.usual && v > 60 && v > 5 * d.usual;
  requestAnimationFrame(() => {
    const f = fit(c); if (!f) return; const bw = f.w / 96;
    d.day.forEach((v, i) => {
      if (v === -1) return; const x = i * bw, ww = Math.max(1, bw - (bw > 3 ? 1 : 0));
      if (v === -2) { f.g.fillStyle = css(d.always ? '--bad' : '--ink3'); f.g.fillRect(x, f.h - 2, bw + .5, 2); return; }
      const y = Math.round((v === 0 ? .4 : h(v)) * f.h); f.g.fillStyle = css(slow(v) ? '--warn' : '--ink3'); f.g.globalAlpha = slow(v) ? 1 : .8; f.g.fillRect(x, f.h - y, ww, y); f.g.globalAlpha = 1;
    });
  });
  w.onpointermove = e => {
    const r = c.getBoundingClientRect(), i = Math.max(0, Math.min(95, Math.floor((e.clientX - r.left) / r.width * 96))), v = d.day[i], t = (slot - 95 + i) * 9e5;
    tip.textContent = clock(t, false) + ': ' + (v === -1 ? 'nothing recorded' : v === -2 ? 'no answer' : v === 0 ? 'there' : ms(v)); tip.hidden = false; tip.style.left = Math.min(r.width - tip.offsetWidth, Math.max(0, e.clientX - r.left - tip.offsetWidth / 2)) + 'px';
  };
  w.onpointerleave = () => { tip.hidden = true; }; return w;
}
const homeState = d => d.v.state === 'gone' ? sevIcon(3) : d.v.state === 'look' ? sevIcon(2) : d.new ? sevIcon(1) : d.v.state === 'away' ? sevIcon(0) : okIcon();
const homeWhat = d => [d.kind ? HOMEK[d.kind] : 'Not identified', d.maker && !d.name.toLowerCase().includes(d.maker.toLowerCase().split(' ')[0]) ? d.maker : ''].filter(Boolean).join(', ');
function homeRow(d, out) {
  const open = S.homeOpen.has(d.id), name = S.renaming === d.id, r = el(name ? 'div' : 'button', 'row nd ' + d.v.state), st = el('span', 't stt');
  add(st, el('b', '', (d.new && ['look', 'gone'].includes(d.v.state) ? 'New. ' : '') + d.v.say), d.v.todo || d.v.why || d.new ? el('small', '', d.v.todo || d.v.why || 'First seen ' + when(d.first)) : null);
  let who; if (name) { who = el('input', 'nmin'); who.value = d.mine ? d.name : ''; who.placeholder = d.name; who.maxLength = 40; who.setAttribute('aria-label', 'Name for ' + d.name); let done = false; const end = ok => { if (done) return; done = true; S.renaming = null; const t = who.value.trim(); ok && t !== (d.mine ? d.name : '') ? homeTry('name', d, { text: t }, t ? 'Renamed' : 'Back to its own name') : homeDraw(); }; who.onkeydown = e => { e.stopPropagation(); if (e.key === 'Enter') end(true); if (e.key === 'Escape') end(false); }; who.onblur = () => end(true); setTimeout(() => { who.focus(); who.select(); }, 0); }
  else who = add(el('span', 't'), el('b', '', d.name), el('small', '', homeWhat(d)));
  add(r, homeIcon(d.kind), who, add(el('span', 'state'), homeState(d), st), d.personal ? el('span', 'nolog', 'No history is kept') : dayStrip(d), add(el('span', 'nms'), el('b', '', d.up && d.mid ? ms(d.mid) : ''), el('small', '', d.up && d.mid ? (d.usual ? 'usually ' + ms(d.usual) : d.personal || d.asked < 5 ? '' : 'worst ' + ms(d.worst)) : '')), chev(open));
  r.dataset.hid = d.id; if (d.personal) r.querySelector('.nolog').title = people; ctx(r, () => homeMenu(d));
  if (!name) { r.setAttribute('aria-expanded', String(open)); r.onclick = () => { open ? S.homeOpen.delete(d.id) : S.homeOpen.add(d.id); homeDraw(); }; } out.push(r); if (open) out.push(homeDetail(d));
}
function weekGrid(d) {
  const w = el('div', 'heat wk'), h0 = Math.floor(Date.now() / 36e5) - 167; w.append(el('span')); for (let h = 0; h < 24; h++) w.append(el('i', 'hh', h % 6 ? '' : two(h)));
  const at = new Map(d.week.map((v, i) => { const t = new Date((h0 + i) * 36e5); return [t.toDateString() + t.getHours(), v]; }));
  for (let k = 6; k >= 0; k--) { const t = new Date(); t.setDate(t.getDate() - k); w.append(el('span', '', t.toLocaleDateString('en-GB', { weekday: 'short' }))); for (let h = 0; h < 24; h++) { const v = at.get(t.toDateString() + h), i = el('i', v == null || v < 0 ? 'nil' : v < 1 ? 'none' : ''); if (v > 0) i.style.opacity = (.25 + .75 * v / 100).toFixed(2); i.title = `${t.toLocaleDateString('en-GB', { weekday: 'long' })} ${two(h)}:00, ` + (v == null || v < 0 ? 'nothing recorded' : v < 1 ? 'no answer' : `answered ${v}% of checks`); w.append(i); } }
  return w;
}
const doorSay = (p, v) => { const d = v.devs.find(x => x.ip === p.to); return `Port ${p.out} (${p.proto}) leads to ${p.to === (v.link || {}).me ? 'this PC' : d ? d.name : p.to}${p.what ? `, for “${p.what}”` : ''}`; };
const webOf = d => ['router', 'nas', 'printer', 'wifi', 'camera'].includes(d.kind) ? () => window.open('http://' + d.ip, '_blank', 'noopener') : null;
function homeAsk(d) { const t = S.last ? S.last.t : Date.now(), k = d ? (HOMEK[d.kind] || 'unidentified device').replace(/^(?!TV)./, c => c.toLowerCase()) : ''; return { from: t - 15 * 60e3, to: t, home: d ? d.id : 'all', kind: d ? d.kind : 'router', name: d ? d.name : 'Home network', q: !d ? 'Is my home network healthy, and what should I fix first?' : !d.kind || d.new ? 'What could this device on my home network be, and how do I find out?' : ['look', 'gone'].includes(d.v.state) ? `What’s wrong with this ${k} on my network, and how do I fix it?` : `Is this ${k} on my network doing fine?` }; }
function homeMenu(d) {
  const router = d.kind === 'router' && S.home.router && S.home.router.id === d.id, open = S.homeOpen.has(d.id);
  return { title: { icon: homeIcon(d.kind), text: d.name, sub: homeWhat(d) }, items: [{ t: open ? 'Fold away' : 'Show details', fn: () => { open ? S.homeOpen.delete(d.id) : S.homeOpen.add(d.id); homeDraw(); } }, { t: 'Rename', off: router ? 'The router keeps its own name' : '', fn: () => { S.renaming = d.id; homeDraw(); } }, { t: d.new ? 'I know this device' : 'Known device', on: !d.new, off: router ? 'It’s your router' : '', fn: () => homeTry('known', d, { n: d.new ? 1 : 0 }, d.new ? 'Marked as known' : 'It counts as new again') }, SEP,
    { t: 'Tell me when it drops', on: d.always, off: d.personal ? 'Not for phones and other things people carry' : router ? 'LookyLook always tells you' : '', fn: () => homeTry('tell', d, { n: d.always ? -1 : 1 }, d.always ? 'It can drop off quietly now' : 'You’ll hear when it drops') }, { t: 'Ask Claude about it', fn: () => explain(homeAsk(d)) }, { t: router ? 'Open the router’s own page' : 'Open its own page', off: webOf(d) ? '' : 'This kind of device has none', fn: webOf(d) }, { t: 'Search the web for its model', off: d.model || d.maker ? '' : 'It gives no model or maker', fn: () => web([d.maker, d.model].filter(Boolean).join(' ')) }, SEP,
    { t: 'Copy its details', fn: () => copy([d.name, homeWhat(d), d.v.say, d.model, d.ip, d.mac].filter(Boolean).join('\n'), 'Details copied') }, { t: 'Forget it', off: router ? 'You’re connected to it' : '', fn: () => homeTry('forget', d, {}, d.up ? 'Forgotten. It’s still connected, so it comes back as new.' : 'Forgotten') }] };
}
function homeDetail(d) {
  const v = S.home, router = v.router && v.router.id === d.id, o = el('div', 'ddet hdet'), f = el('dl', 'facts'), fact = (k, x) => { if (x) add(f, el('dt', '', k), typeof x === 'string' ? el('dd', '', x) : add(el('dd'), x)); };
  if (!router && (d.v.why || d.v.todo)) o.append(add(el('p', 'hwhy'), [d.v.why, d.v.todo].filter(Boolean).join(' ')));
  if (router) {
    const g = v.gate;
    if (g) { fact('Internet', g.online === 'no' ? 'Down, according to the router' : [g.uptime ? 'Up for ' + ago(g.uptime * 1000) : 'Up', g.maxDown ? `line of ${mbit(g.maxDown)} down${g.maxUp ? ' and ' + mbit(g.maxUp) + ' up' : ''}` : ''].filter(Boolean).join(', ')); if (g.behind) fact('In front of it', 'Another router, or your provider, sits between this one and the internet. Games may call that a strict connection.');
      fact('Open to the internet', !g.portsOK ? 'The router doesn’t say' : !g.ports.length ? 'Nothing. No device has opened a port.' : add(el('span', 'doors'), ...g.ports.map(p => el('span', '', doorSay(p, v))))); }
    else if (v.noGate) fact('Its own status', 'Your router doesn’t share it without a login, so LookyLook shows what it can measure itself. Many routers do share it once UPnP is on, though that also lets devices open ports to the internet.');
  } else {
    const s = el('select'); s.setAttribute('aria-label', 'What it is'); for (const [k, t] of [['', d.chosen ? 'Let LookyLook decide' : d.kind ? HOMEK[d.kind] : 'Not identified'], ...Object.entries(HOMEK).filter(([k]) => k !== 'router' && (d.chosen || k !== d.kind))]) { const x = el('option', '', t); x.value = k; s.append(x); } s.value = d.chosen ? d.kind : ''; s.onchange = () => homeTry('kind', d, { text: s.value }, 'Changed'); fact('What it is', s);
  }
  fact('Model', d.model); fact('Maker', d.maker || (d.private ? 'Hidden, it uses a private address' : 'Not in the public register')); for (const [k, x] of (d.heard || []).slice(0, 5)) if (x !== d.name || d.mine) fact(k, x);
  fact('Address', d.ip + (d.more ? ' and ' + d.more.join(', ') : '')); if (d.more && d.more.length > 1) fact('', 'It answers for several addresses, as Wi-Fi extenders do for what’s behind them.'); fact('Hardware address', d.mac + (d.private ? ' (private)' : ''));
  if (!router) { fact(d.new ? 'First seen' : 'On this list since', when(d.first)); if (!d.up) fact('Last answer', when(d.seen)); if (d.up && d.asked) fact('Last half hour', d.pings ? `${d.asked} ${d.asked > 1 ? 'checks' : 'check'}, ${d.lost ? d.lost + ' missed' : 'none missed'}${d.worst ? ', slowest ' + ms(d.worst) : ''}` : 'There at every check. It ignores pings, so there’s no answer time.'); }
  for (const p of !router && d.ports || []) fact('Open to the internet', doorSay(p, v));
  const a = el('div', 'acts'); if (d.new) a.append(btn('solid', 'I know this device', () => homeTry('known', d, { n: 1 }, 'Marked as known')));
  if (!router) a.append(btn('ghost', 'Rename', () => { S.renaming = d.id; homeDraw(); })); if (webOf(d)) a.append(btn('ghost', router ? 'Open the router’s own page' : 'Open its own page', webOf(d))); a.append(btn('ghost', 'Ask Claude about it', () => explain(homeAsk(router ? null : d)))); if (!router && !d.up) a.append(btn('ghost', 'Forget it', () => homeTry('forget', d, {}, 'Forgotten')));
  const left = add(el('div'), f); let right = null;
  if (d.personal) right = add(el('div'), el('p', 'fine2', people));
  else if (!router || d.week.some(x => x >= 0)) {
    right = el('div'); if (!router) { const sw = el('button', 'sw'); sw.setAttribute('role', 'switch'); sw.setAttribute('aria-checked', String(!!d.always)); sw.setAttribute('aria-label', 'Tell me when it drops'); sw.onclick = () => homeTry('tell', d, { n: d.always ? -1 : 1 }); right.append(add(el('div', 'htell'), add(el('span', 't'), el('b', '', 'Tell me when it drops'), el('small', '', d.tell ? 'You chose this' : d.always ? 'On by itself, since it answers around the clock' : d.young ? 'Off for now. Turns itself on if it answers around the clock for a few days.' : 'Off by itself, since it’s often switched off')), sw)); }
    add(right, el('h3', '', 'When it answered, this week'), weekGrid(d)); const dr = d.drops || []; if (dr.length) right.append(add(el('p', 'fine2'), 'Lately: ' + dr.slice(0, 4).map(t => (t < 0 ? 'gone ' : 'back ') + when(Math.abs(t))).join(', ') + '.'));
  }
  add(o, add(el('div', 'hcols'), left, right), a); return ctx(o, () => homeMenu(d));
}

// ---------- the page ----------
const netSeg = v => seg([['programs', 'Programs on this PC'], ['home', 'Devices at home']], v, k => go('network', k), 'What to show');
let homeT = 0, homeSig = '';
async function homePage() {
  clearTimeout(homeT); homeSig = ''; if (!S.home) frame('Network', 'Asking your network.', true); else homeDraw(true);
  const tick = async () => { if (!homeOn()) return; try { const first = !S.home; if (!document.hidden) { await loadHome(true); if (homeOn()) homeDraw(first || 'poll'); } } catch (e) { if (!S.home) { frame('Network', e.message, true); return; } } if (homeOn()) { clearTimeout(homeT); homeT = setTimeout(tick, S.home && S.home.busy ? 1000 : 4000); } }; tick();
}
function homeDraw(how) {
  const v = S.home, force = how === true; if (!v || !homeOn()) return; const pg = $('#page'), a = document.activeElement, inside = a && pg.contains(a);
  if (how === 'poll' && (S.renaming || inside && a.tagName === 'SELECT' || String(getSelection()))) return; // never pull the page out from under someone typing, choosing or copying
  const w = way(), sig = JSON.stringify([v, w, [...S.homeOpen], S.renaming, S.homeFind, S.homeAway]); if (!force && sig === homeSig) return; homeSig = sig;
  const top = pg.scrollTop, focusFind = inside && a.matches('.filter'), hid = inside && a.dataset.hid, colF = inside && a.dataset.col, n = v.devs.filter(d => d.up).length, gone = v.devs.filter(d => d.v.state === 'gone'), look = v.devs.filter(d => d.v.state === 'look'), fresh = v.devs.filter(d => d.new);
  const say = w.say || (!v.sum.on ? (/measured/.test(w.a.t + w.b.t) ? '' : 'Your own connection is fine. ') + 'LookyLook can also watch everything else on your network.' : gone.length ? `${gone[0].name} isn’t answering. It last did ${ago(Date.now() - gone[0].seen)} ago.` + (gone.length + look.length > 1 ? ` ${gone.length + look.length - 1} more ${gone.length + look.length > 2 ? 'need' : 'needs'} a look.` : '') : look.length ? (look.length > 1 ? `${look.length} devices aren’t doing well.` : `${look[0].name} isn’t doing well. Everything else answers.`) : fresh.length ? (fresh.length > 1 ? `${fresh.length} devices are new here.` : 'One device is new here. Do you know it?') : v.since ? 'Everything that should answer does.' : 'Looking for the first time.');
  const f = frame('Network', say, true); if (w.todo) f.querySelector('.lead').append(' ' + w.todo); const bar = add(el('div', 'bar'), netSeg('home')); f.append(bar);
  if (!v.link) { add(f, add(el('div', 'box'), el('p', 'empty', v.why || 'This PC isn’t connected to a router right now.'))); return; }
  f.append(wayBox(v, w)); if (v.router && S.homeOpen.has(v.router.id)) f.append(add(el('div', 'box'), homeDetail(v.router)));
  if (!v.sum.on) { f.append(homeStart(v)); pg.scrollTop = top; return; }
  const find = el('input', 'filter'); find.type = 'search'; find.placeholder = 'Find a device'; find.setAttribute('aria-label', find.placeholder); find.value = S.homeFind; find.oninput = () => { S.homeFind = find.value; homeDraw(); };
  const again = btn('ghost', v.busy ? 'Looking' : 'Look again', () => homeTry('look')); again.disabled = v.busy;
  add(bar, el('span', 'fine2', v.busy ? (v.naming ? `Asking ${n} devices for their names` : `Asking address ${v.done} of ${v.total}`) : v.last ? `All addresses last asked ${ago(Date.now() - v.last)} ago` : ''), find, again, btn('ghost', 'Ask Claude', () => explain(homeAsk())));
  if (v.busy && !v.since) { const p = el('div', 'hprog'), i = el('i'); i.style.width = (v.naming ? 100 : v.done / Math.max(1, v.total) * 100) + '%'; f.append(add(p, i)); }
  if (v.relay) f.append(add(el('div', 'box'), el('p', 'empty', 'Your router answers for every address itself, so devices can’t be told apart from here. That’s common on guest networks: join the main one.')));
  const box = el('div', 'box'), q = S.homeFind.trim().toLowerCase(), hit = d => !q || [d.name, homeWhat(d), d.ip, d.mac, d.model].join(' ').toLowerCase().includes(q), bad = d => ['gone', 'look'].includes(d.v.state);
  const cols = [{ k: 'name', t: 'Device', kind: 'text', of: d => d.name }, { k: 'state', t: 'How it’s doing', kind: 'state', of: d => d.v.state === 'gone' ? 4 : d.v.state === 'look' ? 3 : d.new ? 2 : d.up ? 1 : 0 }, { t: 'Last 24 hours', tip: 'Taller means slower to answer. A flat line means no answer. Blank means nothing was recorded.' }, { k: 'ms', t: 'Answers in', kind: 'num', cls: 'r', of: d => d.up && d.mid ? d.mid : null }], out = [sortHead('home', cols, 'row nd hd', () => homeDraw(true))];
  const sets = sortOf('home') ? [['', sorted('home', cols, v.devs)]] : [['Needs a look', v.devs.filter(d => bad(d))], ['New here', v.devs.filter(d => d.new && !bad(d))], ['Connected', v.devs.filter(d => d.up && !d.new && !bad(d))], ['Not connected', v.devs.filter(d => !d.up && !d.new && !bad(d))]];
  for (const [t, l0] of sets) { const l = l0.filter(hit); if (!l.length) continue; if (t) out.push(add(el('div', 'hgrp'), t, el('small', '', String(l.length)), t === 'New here' && l.length > 1 ? link('I know them all', () => homeTry('known', null, {}, 'All marked as known')) : null)); const cut = t === 'Not connected' && !S.homeAway && !q && l.length > 5 ? 4 : l.length; l.slice(0, cut).forEach(d => homeRow(d, out)); if (cut < l.length) out.push(btn('row moreaway', `Show ${l.length - cut} more`, () => { S.homeAway = true; homeDraw(); })); }
  if (out.length === 1) out.push(el('p', 'empty', q ? 'Nothing matches.' : v.busy || !v.since ? 'Devices appear here as they answer.' : 'Nothing else answered. On a guest network, devices are hidden from each other.'));
  add(box, ...out); add(f, box, add(el('p', 'fine hfoot'), 'How much each device downloads can’t be seen from a PC, only by the router. Guest networks and anything behind a second router stay hidden too. ', link('Stop looking on this network', () => homeTry('off', null, {}, 'Stopped. Names are kept for when you turn it on again.')), ' or ', link('forget everything about it', () => homeTry('wipe', null, {}, 'Forgotten')), '.'));
  if (colF) { const c = pg.querySelector(`[data-col="${colF}"]`); c && c.focus({ preventScroll: true }); }
  pg.scrollTop = top; if (hid) { const r = pg.querySelector(`[data-hid="${hid}"]`); r && r.focus({ preventScroll: true }); } if (focusFind) { find.focus(); find.setSelectionRange(find.value.length, find.value.length); }
}
function homeStart(v) {
  const b = el('div', 'box hstart'), go1 = btn('solid', 'Look for devices', async () => { go1.disabled = true; try { await homeDo('on'); homePage(); } catch (e) { toast(e.message); go1.disabled = false; } });
  return add(b, el('h2', '', 'See what else is on your network'), el('p', '', `LookyLook asks each address on ${v.link.name} whether anything is there, now and every five minutes, then checks what it found once a minute.`),
    add(el('ul'), el('li', '', 'No router login, and no password of any kind.'), el('li', '', 'It stays inside your home. Nothing goes to the internet.'), el('li', '', 'It works on this network only, and stays off everywhere else until you say so there.')), add(el('div', 'exgo'), go1, el('span', 'fine2', 'Use it on a network that’s yours to look at.')));
}
