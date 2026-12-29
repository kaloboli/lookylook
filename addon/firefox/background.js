'use strict';
// Firefox hides other extensions' requests from webRequest, but not from
// proxy.onRequest, which is asked about every request before it leaves. This
// answers nothing there, so your own proxy settings stay as they are.
// Contents are never read: only who, where to, when and how many bytes.

const HOME = [47811, 47812, 47813].map(p => `http://127.0.0.1:${p}`);
let again = 0, w = new Watch(), names = new Map(), key = '', link = 'none', at = '', dirty = false, sentText = '';

const ready = (async () => {
  const s = await browser.storage.local.get(['kept', 'key']);
  w = new Watch(s.kept);
  key = s.key || '';
  await learn();
  setInterval(save, 20000);
  setInterval(tell, 15000);
  tell(); badge();
})();

// Which extension an internal address belongs to.
async function learn() {
  const m = new Map();
  let all;
  // Firefox refuses while another extension is halfway through starting.
  try { all = await browser.management.getAll(); } catch { clearTimeout(again); again = setTimeout(learn, 1500); return; }
  for (const e of all) {
    if (e.type !== 'extension') continue;
    const u = (e.hostPermissions || []).map(h => /^moz-extension:\/\/([0-9a-f-]+)\//.exec(h)?.[1]).find(Boolean);
    const wide = (e.hostPermissions || []).some(h => /^(<all_urls>|(\*|https?):\/\/\*\/)/.test(h));
    m.set(e.id, { id: e.id, uuid: u, name: e.name, version: e.version, on: e.enabled, all: wide });
  }
  names = m;
}
for (const e of ['onInstalled', 'onUninstalled', 'onEnabled', 'onDisabled']) browser.management[e].addListener(learn);

const idOf = uuid => { for (const e of names.values()) if (e.uuid === uuid) return e.id; return ''; };
const mine = browser.runtime.getURL('');
const own = /(^|\.)(mozilla\.(org|net|com)|firefox\.com)$/;

function seen(d, late) {
  let u;
  try { u = new URL(d.url); } catch { return; }
  const from = d.originUrl || d.documentUrl || '';
  if (from.startsWith(mine)) return;
  if (d.type === 'main_frame' && d.tabId >= 0) {
    if (/^https?:$/.test(u.protocol) && !nearby(u.hostname)) w.page(domainOf(u.hostname), Date.now());
    return;
  }
  let x = '';
  const m = /^moz-extension:\/\/([0-9a-f-]+)/.exec(from) || /^moz-extension:\/\/([0-9a-f-]+)/.exec(d.documentUrl || '');
  if (m) {
    x = idOf(m[1]);
    if (!x && !late) { learn().then(() => seen(d, true)); return; }  // it was installed a moment ago
    x ||= '?' + m[1];
  }
  else if (!from && d.tabId < 0 && d.thirdParty && !own.test(u.hostname)) x = PAGESCRIPT;
  if (!x) return;                 // the page itself, or Firefox
  const up = +(d.requestHeaders || []).find(h => h.name.toLowerCase() === 'content-length')?.value || 0;
  w.sent(x, u, up, Date.now());
  dirty = true;
}
browser.proxy.onRequest.addListener(d => { try { seen(d); } catch (e) { console.error(e); } }, { urls: ['<all_urls>'] }, ['requestHeaders']);

const nameOf = x => names.get(x)?.name || (x === PAGESCRIPT ? 'An extension’s script inside a page' : x[0] === '?' ? 'An extension that is gone' : x);
function view() {
  const rows = w.list().map(r => ({ ...r, name: nameOf(r.x), all: !!names.get(r.x)?.all }));
  return { rows, link, watching: w.t0, sites: w.opened.size, exts: [...names.values()].filter(e => e.on && e.id !== browser.runtime.id).length };
}
function badge() {
  const n = w.list().filter(r => r.sev > 1 && !r.known).length;
  browser.browserAction.setBadgeText({ text: n ? String(n) : '' });
  browser.browserAction.setBadgeBackgroundColor({ color: '#b3261e' });
  browser.browserAction.setBadgeTextColor({ color: '#ffffff' });
}
function save() {
  if (!dirty) return;
  dirty = false;
  w.list(); badge();
  browser.storage.local.set({ kept: w.keep() });
}

// ---- LookyLook on this PC ----
async function ask(base, path, body) {
  const r = await fetch(base + path, { method: 'POST', credentials: 'omit', headers: { 'X-LookyLook': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal: AbortSignal.timeout(4000) });
  return r;
}
async function tell() {
  if (!key) return;
  // The names of the sites stay in Firefox.
  const rows = view().rows.map(({ eg, k, all, ...r }) => r);
  const text = JSON.stringify(rows), body = { key, v: browser.runtime.getManifest().version, rows };
  if (text === sentText && link === 'on') body.rows = null;
  for (const b of at ? [at, ...HOME.filter(h => h !== at)] : HOME) {
    try {
      const r = await ask(b, '/addon', body);
      if (r.status === 401 || r.status === 404) { link = 'old'; return; }  // a LookyLook that doesn't know add-ons
      if (r.status === 202) { at = b; link = 'waiting'; return; }
      at = b;
      link = r.ok ? 'on' : 'off';
      if (r.ok) {
        const j = await r.json();
        if (body.rows) sentText = text; else if (j.again) sentText = '';
        for (const [k, on] of Object.entries(j.known || {})) { on ? w.known.add(k) : w.known.delete(k); dirty = true; badge(); }
      }
      return;
    } catch { /* not here */ }
  }
  link = 'off';
}
const code = k => k.slice(0, 4).toUpperCase();

browser.runtime.onMessage.addListener(async m => {
  await ready;
  if (m.what === 'known') {
    m.on ? w.known.add(m.k) : w.known.delete(m.k);
    dirty = true; save(); badge();
  } else if (m.what === 'connect') {
    if (!key) { key = [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join(''); await browser.storage.local.set({ key }); }
    await tell();
  } else if (m.what === 'cut') {
    key = ''; link = 'none'; sentText = ''; await browser.storage.local.remove('key');
  } else if (m.what === 'state' && key && link !== 'on') await tell();
  return { ...view(), code: key && code(key) };
});
