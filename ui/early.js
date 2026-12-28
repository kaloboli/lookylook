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
  const gone = { news: 'graphite', blueprint: 'cobalt', paper: 'mint', flight: 'slate', phosphor: 'terminal', night: 'ember', guild: 'royal' }[t]; if (gone) put('theme', t = gone); // themes that 1.5.4 replaced, by their nearest
  d.dataset.theme = t || 'slate'; d.dataset.mode = m === 'system' ? (matchMedia('(prefers-color-scheme:light)').matches ? 'light' : 'dark') : m;
  const i = get('icons'), a = get('amounts'), f = get('font'); if (i) d.dataset.icons = i; if (a) d.dataset.amounts = a;
  if (f) { d.dataset.font = ''; for (const [k, v] of [['--font', f.css], ['--fs', f.fs], ['--fsa', f.fsa]]) d.style.setProperty(k, v); }
} catch { }
