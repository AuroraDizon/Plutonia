// Asks Plutonia itself (web.go) for things: files, settings, the home server, the web.
// On Android the same program answers (droid.go), and the app around the page does a few things more (Main.java).
const Droid = window.PlutoniaAndroid || null, PC = Droid ? 'this device' : 'this PC', asked = new Map(); let askedN = 0;
function netDone(id, v) { asked.get(id)?.(v); asked.delete(id); }
const ask = async (at, o) => { const r = await fetch(at, o); if (!r.ok) throw Object.assign(Error((await r.text()).trim() || 'It didn’t work.'), { status: r.status }); return r; };
const Keep = {
  json: async at => (await ask(at)).json(),
  read: async name => { try { return await Keep.json('/_data/' + name); } catch (e) { if (e.status === 404) return null; throw e; } },
  text: (name, text) => ask('/_data/' + name, { method: 'PUT', body: text }),
  save: (name, v) => Keep.text(name, JSON.stringify(v)),
  drop: name => ask('/_data/' + name, { method: 'DELETE' }),
  post: async (at, v) => (await ask(at, { method: 'POST', body: v === undefined ? '' : JSON.stringify(v) })).json(),
  file: async (blob, ext, sum = '') => (await ask(`/_files?ext=${encodeURIComponent(ext)}&sum=${sum}`, { method: 'POST', body: blob })).json(),
};
// a page may not reach the home server by itself, so this goes through net.go
async function net(q) {
  if (Crowd.fits(q)) return Crowd.add(q);
  return /[?&]wait=[1-9]/.test(q.url) ? alone(q) : Crowd.lane(() => alone(q)); // big files one after another; waiting for news has its own line
}
async function alone({ method, url, headers, body, timeout }) {
  const r = await fetch('/_net', { method: 'POST', body: body ?? '', headers: { 'X-To': encodeURIComponent(JSON.stringify({ method, url, headers, timeout })) } });
  if (r.status === 502) throw Error('no answer'); if (!r.ok) throw Error('failed');
  return { status: +r.headers.get('X-Status'), headers: JSON.parse(decodeURIComponent(r.headers.get('X-Headers'))), bytes: new Uint8Array(await r.arrayBuffer()) };
}
// Edge lets a page ask only six things at once, and a friend's bible is thousands of small ones. So the small ones
// travel together (net.go, passMany): what waits goes in one request, and each answer is handed out as it arrives.
const Crowd = (() => { const wait = []; let out = 0, big = 0; const queue = [], b64 = b => { let s = ''; for (let i = 0; i < b.length; i += 32768) s += String.fromCharCode(...b.subarray(i, i + 32768)); return btoa(s); };
  const bytes = b => b == null ? null : b instanceof Uint8Array ? b : b instanceof ArrayBuffer ? new Uint8Array(b) : typeof b === 'string' ? new TextEncoder().encode(b) : null;
  const fits = q => !/[?&]wait=[1-9]/.test(q.url) && (q.body == null || (bytes(q.body)?.length ?? 1e9) < 200000);
  const add = q => new Promise((ok, no) => { wait.push({ q, ok, no }); setTimeout(go); });
  async function go() { if (!wait.length || out >= 2) return; out++; const l = wait.splice(0, 64), left = new Set(l);
    try { const r = await fetch('/_nets', { method: 'POST', body: JSON.stringify(l.map(({ q }) => ({ Method: q.method, URL: q.url, Headers: q.headers, Timeout: q.timeout, Body: q.body == null ? '' : b64(bytes(q.body)) }))) }); if (!r.ok) throw Error('failed');
      const s = r.body.getReader(); let parts = [], have = 0; const take = n => { const o = new Uint8Array(n); let at = 0; while (at < n) { const p = parts[0], k = Math.min(p.length, n - at); o.set(p.subarray(0, k), at); at += k; k === p.length ? parts.shift() : parts[0] = p.subarray(k); } have -= n; return o; };
      const need = async n => { while (have < n) { const { done, value } = await s.read(); if (done) return false; parts.push(value); have += value.length; } return true; };
      while (await need(16)) { const h = new DataView(take(16).buffer), [n, status, hl, bl] = [0, 4, 8, 12].map(k => h.getUint32(k)); if (!await need(hl + bl)) break; const head = take(hl), body = take(bl), x = l[n]; left.delete(x); status ? x.ok({ status, headers: JSON.parse(new TextDecoder().decode(head)), bytes: body }) : x.no(Error('no answer')); } } catch {}
    for (const x of left) x.no(Error('no answer')); out--; go(); }
  const next = () => { while (big < 2 && queue.length) { big++; const [f, ok, no] = queue.shift(); f().then(ok, no).finally(() => { big--; next(); }); } };
  return { fits, add, lane: f => new Promise((ok, no) => { queue.push([f, ok, no]); next(); }) }; })();
const home = async what => Droid ? {} : (await ask('/_home' + (what ? '?do=' + what : ''), { method: what ? 'POST' : 'GET' })).json();
const find = async () => Droid ? new Promise(k => { const id = ++askedN; asked.set(id, k); Droid.find(id); }) : (await ask('/_find')).json();
const uid = () => [...crypto.getRandomValues(new Uint8Array(8))].map(b => b.toString(16).padStart(2, '0')).join('');
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const plain = s => s.replace(/&(amp|lt|gt|quot|#39);/g, (_, k) => ({ amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'" })[k]);
