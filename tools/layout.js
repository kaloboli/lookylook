// layout.js: tries the Board's arranging rules without a page: thousands of random moves, and what each must keep true
const fs = require('fs'), path = require('path'), vm = require('vm'), src = fs.readFileSync(path.join(__dirname, '../ui/board.js'), 'utf8').split('// ---------- the page')[0];
const box = { console, layout: () => [] }; vm.createContext(box);
vm.runInContext(`const T = (least, gives, takes, one) => ({ name: 'x', least, gives, takes, one }); const TYPES = { time: T([780, 380], ['time'], [], true), programs: T([380, 240], ['app'], ['app', 'site']), lag: T([300, 170], ['app', 'time'], ['app']), net: T([280, 170], ['app', 'site'], ['app', 'site', 'dev']), look: T([300, 170], ['app'], ['app']), reading: T([240, 130], [], ['app', 'time']), activity: T([300, 250], [], ['app', 'time']), home: T([280, 170], ['dev'], []) };
const panelName = p => p.type;` + src + `;this.api = { fromTemplate, sound, without, swap, beside, added, pull, whyNot, checked, room, TYPES, TEMPLATES, newId, deep, CELL };`, box);
const A = box.api, ok = (c, m) => { if (!c) { console.log('FAILED: ' + m); process.exitCode = 1; } };
let seed = 7; const rnd = n => (seed = seed * 16807 % 2147483647) % n, area = l => l.reduce((s, p) => s + p.w * p.h, 0);
for (const k in A.TEMPLATES) { const l = A.fromTemplate(k); ok(A.sound(l, null), k + ' is sound'); ok(area(l) === 576, k + ' fills the screen: ' + area(l)); for (const p of l) if (p.from) ok(!A.whyNot(l.map(q => q.id === p.id ? { ...q, from: null } : q), l.find(q => q.id === p.from), p), k + ' has links that fit'); }
let done = 0, gaps = 0;
for (let run = 0; run < 300; run++) {
  let l = A.fromTemplate(Object.keys(A.TEMPLATES)[run % 3]);
  for (let i = 0; i < 40; i++) {
    const p = l[rnd(l.length)], q = l[rnd(l.length)], side = 'lrtb'[rnd(4)]; let n = null;
    switch (rnd(5)) {
      case 0: n = A.swap(l, p.id, q.id); break;
      case 1: n = p !== q ? A.beside(A.without(l, p.id), p, q.id, side) : null; break;
      case 2: n = A.pull(l, p.id, side, rnd(9) - 4, rnd(2) === 1); break;
      case 3: n = l.length > 2 ? A.without(l, p.id) : null; break;
      case 4: n = A.added(l, { id: A.newId(), type: Object.keys(A.TYPES)[1 + rnd(7)], set: {}, from: null }); break;
    }
    if (!n) continue; done++; ok(A.sound(n, l), `run ${run} step ${i} leaves nothing on top of anything else`); ok(new Set(n.map(p => p.id)).size === n.length, 'no panel twice'); l = n;
  }
  if (area(l) < 24 * Math.max(24, A.deep(l))) gaps++;
}
const s = A.fromTemplate('Standard'), thin = A.pull(s, 'time', 'r', -13), byId = (l, id) => l.find(p => p.id === id);
ok(byId(thin, 'time').w * 79 - 14 >= 780, 'the timeline stops at its least width'); const w2 = A.pull(s, 'time', 'r', 2); ok(w2 && byId(w2, 'net').w === 9 && byId(w2, 'programs').x === 16 && byId(w2, 'look').x === 16, 'a border moves for everyone on it');
const low = A.pull(s, 'programs', 'b', -2), one = A.pull(s, 'time', 'r', 1, true); ok(low && byId(low, 'time').h === 14 && byId(low, 'lag').y === 14, 'rows stay level'); ok(one && byId(one, 'net').w === 7 && byId(one, 'programs').w === 9, 'Shift moves one border');
const no = A.without(s, 'time'); ok(byId(no, 'programs').w === 24, 'neighbours move into a hole');
ok(A.whyNot(s, byId(s, 'net'), byId(s, 'time')), 'the timeline follows none'); const c = s.map(p => p.id === 'net' ? { ...p, from: 'programs' } : p); ok(/circle/.test(A.whyNot(c, byId(c, 'net'), byId(c, 'programs'))), 'no circles');
for (const bad of [null, 1, 'x', [], {}, { list: 3 }, { list: [null, { panels: [{ type: 'evil', x: 0, y: 0, w: 5, h: 5 }] }] }, { list: [{ name: {}, panels: [{ id: '<b>', type: 'net', x: 0, y: 0, w: 5, h: 5, from: 'zz' }, { id: 'a', type: 'net', x: 1, y: 1, w: 9, h: 9 }, { id: 'a', type: 'lag', x: -4, y: 1e9, w: 9, h: 9 }] }], at: 77 }]) { const v = A.checked(bad); ok(v.list.length && v.list[v.at] && v.list.every(b => b.panels.length && A.sound(b.panels, b.panels)), 'a damaged file still gives a board: ' + JSON.stringify(bad)); }
const same = A.checked({ at: 0, list: [{ name: 'N', panels: A.fromTemplate('Network') }], gone: [] }); ok(same.list[0].panels.filter(p => p.from).length === 2, 'links survive being saved');
if (!process.exitCode) console.log(`all good: ${done} changes tried, ${gaps} of 300 boards ended with a gap`);
