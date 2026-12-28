// heap.js url seconds acts...: what the page itself holds in memory and how busy it is
const { spawn } = require('child_process'), http = require('http'), fs = require('fs');
const chrome = process.env.CHROME || fs.readFileSync('/tmp/chrome.path', 'utf8').trim();
const [url, secs, theme, hash] = process.argv.slice(2);
(async () => {
  const dir = fs.mkdtempSync('/tmp/cr'), p = spawn(chrome, ['--headless=new', '--no-sandbox', '--disable-gpu', '--remote-debugging-port=9345', '--user-data-dir=' + dir, '--window-size=1920,1080', 'about:blank'], { stdio: 'ignore' });
  const get = u => new Promise((ok, no) => http.get(u, r => { let b = ''; r.on('data', d => b += d); r.on('end', () => ok(JSON.parse(b))); }).on('error', no));
  let t; for (let i = 0; i < 60; i++) { try { t = (await get('http://127.0.0.1:9345/json')).find(x => x.type === 'page'); if (t) break; } catch { } await new Promise(r => setTimeout(r, 200)); }
  const ws = new WebSocket(t.webSocketDebuggerUrl); await new Promise(r => ws.onopen = r); let id = 0; const wait = new Map(); ws.onmessage = e => { const m = JSON.parse(e.data); if (m.id) wait.get(m.id)(m.result); };
  const cmd = (method, params = {}) => new Promise(r => { wait.set(++id, r); ws.send(JSON.stringify({ id, method, params })); }), nap = s => new Promise(r => setTimeout(r, s * 1000));
  await cmd('Network.enable'); await cmd('Network.setCookie', { name: 'lookylook47811', value: process.env.SESSION, url }); await cmd('Page.enable'); await cmd('Performance.enable'); await cmd('Emulation.setDeviceMetricsOverride', { width: 1920, height: 1080, deviceScaleFactor: 1, mobile: false });
  await cmd('Page.navigate', { url }); await nap(4); if (theme) await cmd('Runtime.evaluate', { expression: `theme('${theme}')` }); if (hash) await cmd('Runtime.evaluate', { expression: `location.hash='${hash}'` }); await nap(3);
  const met = async () => Object.fromEntries((await cmd('Performance.getMetrics')).metrics.map(m => [m.name, m.value])), a = await met(); await nap(+secs); const b = await met(), h0 = await cmd('Runtime.getHeapUsage'); await cmd('HeapProfiler.collectGarbage'); const h = await cmd('Runtime.getHeapUsage');
  const rss = pid => { try { return +/RssAnon:\s+(\d+)/.exec(fs.readFileSync(`/proc/${pid}/status`, 'utf8'))[1] / 1024; } catch { return 0; } }, kids = []; for (const d of fs.readdirSync('/proc')) if (/^\d+$/.test(d)) { try { const c = fs.readFileSync(`/proc/${d}/cmdline`, 'utf8'); if (c.includes(dir) || c.includes('--type=') && c.includes(dir.slice(4))) kids.push([/--type=([\w-]+)/.exec(c)?.[1] || 'browser', Math.round(rss(d))]); } catch { } }
  console.log(`${theme || 'default'} ${hash || ''}: page holds ${(h.usedSize / 1e6).toFixed(1)} MB (${(h0.usedSize / 1e6).toFixed(1)} before cleaning), busy ${((b.TaskDuration - a.TaskDuration) / secs * 100).toFixed(1)}% of one core (script ${((b.ScriptDuration - a.ScriptDuration) / secs * 100).toFixed(1)}, layout ${((b.LayoutDuration - a.LayoutDuration + b.RecalcStyleDuration - a.RecalcStyleDuration) / secs * 100).toFixed(1)}), nodes ${b.Nodes}`, JSON.stringify(kids));
  p.kill(); process.exit();
})();
