// Runs before anything is drawn, so a light theme never flashes dark first and
// text never changes size after it appears.
if (window.chrome && chrome.webview) document.documentElement.classList.add('framed'); // our own window, without a title bar
try { // choices made in Edge before LookyLook had a window of its own, see carry.go
  window.mine = localStorage.length > 0; if (!mine) for (const [k, v] of Object.entries(window.chosen || {})) localStorage.setItem(k, v);
} catch { }
try {
  const d = document.documentElement, get = k => JSON.parse(localStorage.getItem('bb.' + k)), put = (k, v) => localStorage.setItem('bb.' + k, JSON.stringify(v)); let t = get('theme'), m = get('mode');
  if (!m) { // before 1.5.1 a look was only ever dark or only ever light: keep exactly what was chosen
    m = ['light', 'windows', 'paper'].includes(t) ? 'light' : localStorage.length ? 'dark' : 'system'; t = !t || t === 'dark' || t === 'light' ? 'slate' : t; put('mode', m); put('theme', t);
  }
  // The single themes from before 0.5.7, each by the preset that's nearest to it
  const near = { slate: 'mono-cobalt', graphite: 'mono-ink', windows: 'mono-cobalt', glass: 'glass-clear', oled: 'mono-ink', cobalt: 'mono-cobalt', fjord: 'metal-steel', ocean: 'gradient-lagoon', mint: 'pastel-pistachio', forest: 'mono-emerald', citrus: 'duo-volt', sunset: 'gradient-cherry', ember: 'mono-rose', sakura: 'pastel-blush', dusk: 'glass-dusk', espresso: 'metal-gold', royal: 'mono-violet', terminal: 'mono-emerald', neon: 'duo-arcade',
    news: 'mono-ink', blueprint: 'mono-cobalt', paper: 'pastel-pistachio', flight: 'mono-cobalt', phosphor: 'mono-emerald', night: 'mono-rose', guild: 'mono-violet' }[t]; if (near) put('theme', t = near);
  t = t || 'mono-cobalt'; d.dataset.theme = t; d.dataset.kind = t.replace(/^mine-/, '').split('-')[0];
  if (t.startsWith('mine-') && get('minecss')) { const e = document.createElement('style'); e.id = 'mine'; e.textContent = get('minecss'); document.head.append(e); } // your own colours, before anything shows
  d.dataset.mode = m === 'system' ? (matchMedia('(prefers-color-scheme:light)').matches ? 'light' : 'dark') : m;
  const i = get('icons'), a = get('amounts'), f = get('font'); if (i) d.dataset.icons = i; if (a) d.dataset.amounts = a;
  if (f) { d.dataset.font = ''; for (const [k, v] of [['--font', f.css], ['--fs', f.fs], ['--fsa', f.fsa]]) d.style.setProperty(k, v); }
} catch { }
// ROUGH TRIAL of a bare-bones style: ?lean=1 flat, 2 also without icons and at a 2 s pace, 3 also numbers instead of charts and a 5 s pace
{ const n = +new URLSearchParams(location.search).get('lean') || 0; window.LEAN = n; if (n) { document.documentElement.dataset.lean = n; const e = document.createElement('style'); e.textContent = `*,*::before,*::after{box-shadow:none!important;text-shadow:none!important;background-image:none!important;backdrop-filter:none!important;filter:none!important;transition:none!important;animation:none!important;border-radius:0!important}:root{--font:"Segoe UI",system-ui,sans-serif!important}` + (n > 1 ? '.ic,.swatch{display:none!important}' : '') + (n > 2 ? 'canvas{display:none!important}' : ''); addEventListener('DOMContentLoaded', () => document.head.append(e)); } }
