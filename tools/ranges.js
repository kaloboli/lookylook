// ranges.js: reads typed times the way the page does, and steps through days, in time zones whose clocks change. No page needed.
const fs = require('fs'), path = require('path'), vm = require('vm'), { execFileSync } = require('child_process');
if (!process.argv[2]) { for (const z of ['UTC', 'Europe/Amsterdam', 'America/New_York']) process.stdout.write(execFileSync(process.execPath, [__filename, z], { env: { ...process.env, TZ: z } })); return; }
const src = fs.readFileSync(path.join(__dirname, '../ui/range.js'), 'utf8').split('// ---------- moments')[0];
let now = 0; class D extends Date { constructor(...a) { a.length ? super(...a) : super(now); } static now() { return now; } }
const box = vm.createContext({ Date: D, two: n => String(n).padStart(2, '0'), sameDay: (a, b) => new Date(a).toDateString() === new Date(b).toDateString() });
vm.runInContext(fs.readFileSync(path.join(__dirname, '../ui/core.js'), 'utf8').match(/^function clock.*$|^function ago[\s\S]*?^}/gm).join('\n') + src + '\n;this.read=readRange;this.step=stepRange;this.say=timeText', box);
let bad = 0, n = 0; const T = s => new Date(s).getTime(), same = (what, got, want) => { n++; if (JSON.stringify(got) !== JSON.stringify(want)) { bad++; console.log(process.argv[2], what, 'gave', JSON.stringify(got), 'not', JSON.stringify(want)); } };
now = T('2026-12-30T21:30:00'); // a Wednesday
const S = s => ({ span: s }), A = s => ({ since: T(s) }), R = (a, b) => ({ from: T(a), to: T(b) });
for (const [t, w] of [
  ['45 min', S(2700)], ['45m', S(2700)], ['last 3 hours', S(10800)], ['1h 30m', S(5400)], ['1.5 h', S(5400)], ['1,5 h', S(5400)], ['2 days', S(172800)], ['past week', S(604800)], ['last hour', S(3600)], ['90 sec', S(90)],
  ['today', A('2026-12-30T00:00')], ['Yesterday', R('2026-12-29T00:00', '2026-12-30T00:00')], ['mon', R('2026-12-28T00:00', '2026-12-29T00:00')], ['thursday', R('2026-12-24T00:00', '2026-12-25T00:00')], ['this week', A('2026-12-28T00:00')],
  ['12 dec', R('2026-12-12T00:00', '2026-12-13T00:00')], ['dec 12', R('2026-12-12T00:00', '2026-12-13T00:00')], ['12/12', R('2026-12-12T00:00', '2026-12-13T00:00')], ['mon to tue', R('2026-12-28T00:00', '2026-12-30T00:00')], ['mon - today', A('2026-12-28T00:00')],
  ['20:00 to 21:00', R('2026-12-30T20:00', '2026-12-30T21:00')], ['20:00-21:00', R('2026-12-30T20:00', '2026-12-30T21:00')], ['20 – 21', R('2026-12-30T20:00', '2026-12-30T21:00')], ['8pm to 9pm', R('2026-12-30T20:00', '2026-12-30T21:00')], ['22:00 to 23:00', R('2026-12-29T22:00', '2026-12-29T23:00')], ['23:00 to 01:00', R('2026-12-29T23:00', '2026-12-30T01:00')],
  ['yesterday 20:00 to 23:00', R('2026-12-29T20:00', '2026-12-29T23:00')], ['mon 20:00 to 23:00', R('2026-12-28T20:00', '2026-12-28T23:00')], ['from mon 22:00 to tue 02:00', R('2026-12-28T22:00', '2026-12-29T02:00')], ['20:00 to 24:00', A('2026-12-30T20:00')], ['yesterday 20:00 to 24:00', R('2026-12-29T20:00', '2026-12-30T00:00')],
  ['since 14:00', A('2026-12-30T14:00')], ['since yesterday', A('2026-12-29T00:00')], ['since mon 9:30', A('2026-12-28T09:30')], ['14:00 to now', A('2026-12-30T14:00')], ['20:14', R('2026-12-30T20:09', '2026-12-30T20:19')], ['tue at 20:14', R('2026-12-29T20:09', '2026-12-29T20:19')], ['12 dec 20:00 to 21:00', R('2026-12-12T20:00', '2026-12-12T21:00')], ['', null],
]) same('"' + t + '"', box.read(t), w);
for (const t of ['blah', '40 days', '5 s', 'since blah', '25:00', '30 feb', 'yesterday to mon', '12:75', 'to', 'now', 'today 23:00', '1 jan to 1 mar']) { const v = box.read(t); same('"' + t + '" refused', !!(v && v.say), true); }
// a day of 23 or 25 hours is still a day, and stepping back and forward ends where it began
for (const at of ['2026-03-31T12:00:00', '2026-10-27T12:00:00', '2026-11-03T12:00:00', '2026-03-10T12:00:00']) {
  now = T(at); let r = box.read('yesterday'); const first = r; for (let i = 0; i < 9; i++) { r = box.step(r, -1); const d = new Date(r.from), e = new Date(r.to); same(at + ' whole day back', [d.getHours(), e.getHours(), e.getDate() !== d.getDate()], [0, 0, true]); } for (let i = 0; i < 9; i++) r = box.step(r, 1); same(at + ' there and back', r, first);
  same(at + ' then today', box.step(first, 1), { since: T(at.slice(0, 11) + '00:00') }); same(at + ' yesterday is named', box.say(first), 'Yesterday'); same(at + ' before today', box.step(box.read('today'), -1), first);
}
same('an hour back', box.step({ from: now - 72e5, to: now - 36e5 }, -1), { from: now - 108e5, to: now - 72e5 }); same('up to now again', box.step({ from: now - 72e5, to: now - 36e5 }, 1), { span: 3600 }); same('the hour before', box.step({ span: 3600 }, -1), { from: now - 72e5, to: now - 36e5 });
console.log(process.argv[2] + ': ' + (bad ? bad + ' of ' : 'all ') + n + (bad ? ' wrong' : ' right')); if (bad) process.exitCode = 1;
