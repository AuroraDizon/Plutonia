// Small screens and fingers: the side becomes a drawer, and on Android the Back button goes back.
const Touch = (() => {
  const body = document.body, small = matchMedia('(max-width:760px),(max-height:480px)'); const trail = [location.hash];
  const drawer = on => { body.classList.toggle('drawn', on); $('#burger').setAttribute('aria-expanded', on); $('#side').inert = small.matches && !on; };
  document.addEventListener('click', e => { if (e.target.closest('#burger')) return drawer(!body.classList.contains('drawn')); if (e.target.id === 'veil' || e.target.closest('#side a')) drawer(false); });
  small.addEventListener('change', () => drawer(false)); drawer(false);
  // a swipe from the left edge opens it, a swipe to the left closes it
  let from = null; addEventListener('touchstart', e => { const t = e.touches[0]; from = e.touches.length === 1 && small.matches && (body.classList.contains('drawn') || t.clientX < 32) ? [t.clientX, t.clientY] : null; }, { passive: true });
  addEventListener('touchend', e => { if (!from) return; const t = e.changedTouches[0], x = t.clientX - from[0], y = Math.abs(t.clientY - from[1]); from = null; if (Math.abs(x) > 60 && Math.abs(x) > y * 1.6) drawer(x > 0); }, { passive: true });

  // ---- Back: first what lies on top, then the page before, and from the shelf out of the app
  addEventListener('hashchange', () => { const h = location.hash; if (trail[trail.length - 1] !== h) trail.push(h); if (trail.length > 60) trail.shift(); });
  window.plutoniaBack = () => {
    if ($('#ask').open) { $('#ask').close('no'); return true; } if (!$('#pop').hidden) { App.menu(); return true; } if (body.classList.contains('drawn')) { drawer(false); return true; }
    if (!$('#light').hidden) { Do.unlight(); return true; } if (App.picked) { App.picked = null; Do.bar(); return true; } if (Editor.at) { Do.done(); return true; }
    const r = App.route; if (!r.length || r[0] === 'shelf') return false; while (trail.length && trail[trail.length - 1] === location.hash) trail.pop();
    if (trail.length) location.hash = trail[trail.length - 1]; else if (r[0] === 'b' && r[2]) { const i = r[2] === 'i' && App.B?.items?.get(r[3]); App.go('b', r[1], ...(i?.folder ? ['f', i.folder] : [])); } else App.go('shelf'); return true; };
  // leaving for another app: what was typed is kept at once; coming back: see what's new
  window.plutoniaHide = () => { Editor.keep(); };
  if (Droid) { document.documentElement.classList.add('droid'); document.addEventListener('visibilitychange', () => { if (document.hidden) Editor.keep(); }); }
  return { drawer };
})();
