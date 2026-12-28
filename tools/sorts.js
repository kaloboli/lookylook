(async () => { const nap = t => new Promise(r => setTimeout(r, t)), out = []; let clicks = 0;
 const num = s => { const m = /([\d.,]+)\s*(KB|MB|GB|kWh|Wh|W|%|ms|s|B)?/.exec(s.replace(/,/g, '')); return m ? parseFloat(m[1]) * ({ KB: 1e3, MB: 1e6, GB: 1e9, kWh: 1e3, s: 1e3 }[m[2]] || 1) : -1; };
 for (const [hash, tab] of [['#programs/c', 'usage'], ['#programs/m', 'usage'], ['#programs/n', 'usage'], ['#programs/p', 'usage'], ['#network/programs', 'network'], ['#network/home', 'home'], ['#lag', 'lag'], ['#lag', 'offenders'], ['#devices', 'hardware'], ['#log', 'log'], ['#board', 'board']]) {
  location.hash = hash; await nap(1500); const q = `[data-table="${tab}"]`; if (!document.querySelector(q)) { out.push(hash + ' has no table ' + tab); continue; }
  for (const k of [...document.querySelectorAll(q + ' [data-col]')].map(b => b.dataset.col)) for (const turn of [0, 1]) {
   const b = document.querySelector(`${q} [data-col="${k}"]`); b.focus(); b.click(); clicks++; await nap(tab === 'board' ? 150 : 60); const c = document.querySelector(`${q} [data-col="${k}"]`);
   if (!c.classList.contains('on')) out.push(`${hash} ${tab} ${k} not marked`); if (document.activeElement !== c) out.push(`${hash} ${tab} ${k} lost the focus`);
   if (tab === 'usage' && ['peak', 'share'].includes(k)) { const i = k === 'peak' ? 6 : 7, v = [...document.querySelectorAll('.row.us:not(.hd):not(.part)')].map(r => num(r.children[i - 1].textContent)); const ok = v.every((x, j) => !j || (turn ? v[j - 1] <= x * 1.06 : v[j - 1] >= x * .94)); if (!ok) out.push(`${hash} ${k} ${turn}: ${v.slice(0, 9)}`); }
   if (tab === 'home' && k === 'name') { const v = [...document.querySelectorAll('.row.nd:not(.hd) .t b')].map(e => e.textContent).filter((_, j) => j % 2 === 0); out.push('home names ' + v.slice(0, 5).join(', ')); }
   if (tab === 'board' && k === 'm') out.push('board memory ' + [...document.querySelectorAll('.p-programs .tr:not(.th)')].slice(0, 6).map(r => r.querySelector('.one b').textContent + ' ' + r.lastChild.textContent).join(', '));
  }
  const back = document.querySelector(q + ' .sback'); if (back.hidden) out.push(tab + ' reset hidden'); back.click(); await nap(100); if (document.querySelector(q + ' .scol.on')) out.push(tab + ' did not reset'); }
 return [clicks + ' clicks', ...out]; })()
