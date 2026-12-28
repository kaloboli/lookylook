'use strict';
// Runs once in Edge after the move to 0.5.6, see carry.go.
(async () => {
  const all = {}; try { for (const k of Object.keys(localStorage)) if (k.startsWith('bb.')) all[k] = localStorage.getItem(k); } catch { }
  try { await fetch('/api/looks', { method: 'POST', headers: { 'X-LookyLook': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ looks: all }) }); } catch { }
  window.close(); document.querySelector('p').textContent = 'You can close this window. LookyLook has one of its own now.';
})();
