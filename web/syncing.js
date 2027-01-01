// Keeps bibles the same on all of a person's devices, through the home server, and shows friends what they may
// see (vendor/friends.js). sync.js locks everything before it leaves. On the server a bible is:
//   plutonia/<bible>/b           its name, folders, cover
//   plutonia/<bible>/p-<item>    a page, or the card of a file
//   plutonia/<bible>/f-<sum>     a file as it came in;  v-<sum>: a smaller copy of a large picture
//   pallas/<note>/n, profile/me/..., log/<app>/<device>    from this PC's other apps, only when that's switched on
// base/<thing>.json is what this device last had in common with the server, so changes from two devices can be joined.
const BIG = 200 << 20; // larger files stay on the device they were added on
// joins two devices' changes to one thing, given what both started from
const Joined = (() => {
  const J = JSON.stringify, same = (a, b) => J(a) === J(b), set = (o = [], a = [], b = []) => { const O = new Set(o), A = new Set(a), B = new Set(b); return [...new Set([...a, ...b])].filter(x => O.has(x) ? A.has(x) && B.has(x) : true).sort(); };
  return (o, a, b) => { if (same(a, o)) return b; if (same(b, o)) return a; o ||= {}; const r = {};
    for (const k of new Set([...Object.keys(a), ...Object.keys(b)])) { const v = same(a[k], b[k]) || same(b[k], o[k]) ? a[k] : same(a[k], o[k]) ? b[k] : k === 'text' ? merge3((o.text || '').split('\n'), (a.text || '').split('\n'), (b.text || '').split('\n')).flatMap(x => x.t || [...x.a, ...x.b]).join('\n')
      : k === 'folders' || k === 'hidden' ? set(o[k], a[k], b[k]) : k === 'changed' ? Math.max(a[k] || 0, b[k] || 0) : k === 'private' ? true : (a.changed || 0) >= (b.changed || 0) ? a[k] : b[k]; if (v !== undefined) r[k] = v; }
    if (r.gone && !(a.gone && b.gone) && a.text !== undefined && !same((a.gone ? b : a).text, o.text)) delete r.gone; // thrown away on one device, changed on the other: it stays
    return r; }; })();
const Syncing = (() => {
  const te = new TextEncoder(), td = new TextDecoder(), base = new Map(); // bible -> Map(thing -> {rev, data})
  let sync = null, friends = null, on = false, run = 0, state = '', why = '', S = null, lane = Promise.resolve(), timer = 0, wake = () => {}, filing = false, fileAgain = false, left = 0, oldServer = false;
  const cfg = () => App.settings.sync, solo = f => lane = lane.then(f, f), at = (id, t) => `plutonia/${id}/${t}`;
  const split = p => { const m = /^plutonia\/([A-Za-z0-9-]{1,40})\/(b|p-[A-Za-z0-9-]{1,36})$/.exec(p); return m && [m[1], m[2]]; };
  async function bases(id) { if (!base.has(id)) { const f = await Keep.json(`/_data/${id}/base`).catch(() => ({})); base.set(id, new Map(Object.entries(f).filter(([k, v]) => !k.startsWith('w-') && v && typeof v.data === 'string'))); } return base.get(id); }
  async function common(id, t, rev, data) { (await bases(id)).set(t, { rev, data }); await Keep.save(`${id}/base/${t}.json`, { rev, data }); }
  const tell = (s, w = '') => { if (s === state && w === why) return; state = s; why = w; App.synced(); };
  const trouble = e => { if (!e.why) console.warn('sync', e); tell(e.why === 'offline' ? 'offline' : 'stuck', e.why || 'app'); };
  // what this device has: thing -> text
  const local = async id => { const b = await App.whole(id); if (!b) return new Map(); return new Map([['b', JSON.stringify(b.meta)], ...[...b.items.values()].map(i => ['p-' + i.id, JSON.stringify(i)])]); };
  // a page that's shared gets its words from the shared space (together.js): from one's own devices only what is one's own
  const mineStays = (t, o, a, b) => { if (t === 'b') return Joined(o, a, b); const r = { ...a }; for (const k of ['love', 'private', 'from', 'seed']) { const v = JSON.stringify(a[k]) === JSON.stringify(o[k]) ? b[k] : a[k]; if (v === undefined) delete r[k]; else r[k] = v; } return r; };
  const order = d => { const o = JSON.parse(d); return JSON.stringify(Object.keys(o).sort().map(k => [k, o[k]])); };
  async function came(id, t, rev, bytes) { await Together.ready(id); const theirs = td.decode(bytes), b = (await bases(id)).get(t), mine = (await local(id)).get(t), T = JSON.parse(theirs); const M = mine && JSON.parse(mine); if (t === 'b' && M && !M.circle && T.joined) { delete T.circle; delete T.joined; } // another device took it from a friend, but it was here already: only sharing it oneself shares it
    const r = mine === undefined ? T : t !== 'b' && T.private && !M.private && Together.same(id, t) ? T : Together.holds(id, t) ? mineStays(t, b ? JSON.parse(b.data) : {}, JSON.parse(mine), T) : Joined(b ? JSON.parse(b.data) : undefined, JSON.parse(mine), T);
    if (JSON.stringify(r) !== mine) { await App.take(id, t, r); if (t === 'b' && M?.circle && !r.circle) await Together.left(id); } await common(id, t, rev, theirs); }
  const pool = async (list, f, n = 6) => { const l = [...list]; let bad; await Promise.all(Array.from({ length: n }, async () => { while (l.length && !bad) try { await f(l.shift()); } catch (e) { bad ||= e; } })); if (bad) throw bad; };
  async function pull(items) { const mine = items.map(i => [i, split(i.path)]).filter(x => x[1]); const first = mine.filter(x => x[1][1] === 'b'); // the bible before its pages
    const one = async ([i, [id, t]]) => { const b = (await bases(id)).get(t); if (i.gone || b?.rev === i.rev) return; const g = await sync.get(i.path); if (g) await came(id, t, g.rev, g.bytes); };
    await pool(first, one); await pool(mine.filter(x => x[1][1] !== 'b'), one);
    for (const i of items) { const m = /^plutonia\/.*\/[fv]-/.test(i.path); if (m) i.gone ? delete S.files[i.path] : S.files[i.path] = 1; } }
  async function send() { for (const id of App.bibles()) { const b = await bases(id), l = await local(id), busy = Together.circleOf(id) && !Together.quiet(id); await Together.ready(id); let held = false; const out = [...l].filter(([t, d]) => { const v = b.get(t); if (v?.rev && v.data === d) return false; if (t === 'b' || !Together.holds(id, t)) return true; if (v?.rev && order(v.data) === order(d)) return false; if (busy) held = true; return !busy; }); if (held) later(Together.QUIET + 1000);
      left = out.length; if (out.length > 30) App.synced(); await pool(out, async ([t, d]) => { if (!on) return; const r = await sync.put(at(id, t), te.encode(d), b.get(t)?.rev || 0); if (--left % 25 === 0) App.synced();
        if (r.ok) await common(id, t, r.rev, d); else if (r.bytes) { await came(id, t, r.rev, r.bytes); later(300); } else { await common(id, t, 0, b.get(t)?.data ?? d); later(300); } }); left = 0; } }
  const push = () => on ? solo(async () => { try { await send(); await extras(); tell('ok'); if (!oldServer) await friends?.mirror(); } catch (e) { trouble(e); } files(); }) : null;
  function later(ms = 1500) { clearTimeout(timer); timer = setTimeout(push, ms); }

  // ---- pictures, PDFs and ebooks: one at a time, behind everything else
  async function files() {
    if (filing) { fileAgain = true; return; } filing = true; let moved = 0;
    try { do { fileAgain = false; const here = new Set(await Keep.json('/_files/'));
        for (const id of App.bibles()) { const b = await App.whole(id); if (!b) continue; for (const i of b.items.values()) { if (!on) return; if (!i.file || i.gone) continue;
            const f = at(id, 'f-' + i.file), v = at(id, 'v-' + i.file), name = `${i.file}.${i.ext}`, all = App.settings.syncFiles !== false;
            if (here.has(name)) { const small = i.kind === 'picture' && !App.asIs(i);
              if (small && !S.files[v]) { const x = await App.view(i, 'v').catch(() => null); if (x) { await up(v, x); moved++; } }
              if (!S.files[f] && i.size <= BIG && (all || i.kind === 'picture' && !small)) { await up(f, await (await ask('/_files/' + name)).blob()); moved++; } }
            else if (all && S.files[f]) { await fetchFile(id, i).catch(e => { if (e.why) throw e; }); moved++; App.arrived(i); } } }
        await Keep.save('sync.json', S); if (moved && !oldServer) { moved = 0; await solo(() => friends?.mirror()); } } while (fileAgain && on); }
    catch (e) { trouble(e); } finally { filing = false; App.synced(); } }
  async function up(p, blob) { const r = await sync.put(p, new Uint8Array(await blob.arrayBuffer()), 0); if (r.ok || r.rev) S.files[p] = 1; }
  const fetchFile = async (id, i) => { const w = await Together.bytes(id, 'f-' + i.file), g = w ? { bytes: w } : sync && await sync.get(at(id, 'f-' + i.file)); if (!g) throw Error('This file isn’t on this device or the home server yet.'); await Keep.file(new Blob([g.bytes]), i.ext, i.file); };
  const fetchView = async (id, i) => { const w = await Together.bytes(id, 'v-' + i.file), g = w ? { bytes: w } : sync && await sync.get(at(id, 'v-' + i.file)); if (!g) return null; await ask(`/_view/${i.file}.webp`, { method: 'PUT', body: new Blob([g.bytes]) }); return new Blob([g.bytes], { type: 'image/webp' }); };

  // ---- from the other apps on this PC (nearby.go): each only when it was switched on
  async function extras() { const n = App.settings.near || {}, dev = App.settings.device, want = new Map(), had = S.extra ||= {};
    if (n.on) { const near = await Keep.json('/_near'); if (n.pallas) for (const p of near.pallas) want.set(`pallas/${p.id}/n`, p);
      for (const [app, l] of Object.entries(near.logs)) if (n['log-' + app]) want.set(`log/${app}/${dev}`, { items: l });
      want.set('profile/me/a-' + dev, { ...(n.music ? { music: near.music } : {}), ...(n.watched ? { watched: near.watched } : {}), ...(n.read ? { read: [...near.read, ...App.readLately()].sort((a, b) => b.at - a.at).slice(0, 20) } : {}) }); }
    const me = App.settings.me; if (me?.name && friends && friends.name !== me.name) await friends.rename(me.name); if (me) want.set('profile/me/p', me);
    for (const [p, v] of want) { const t = JSON.stringify(v); if (had[p] === t) continue; let r = await sync.put(p, te.encode(t), 0); if (!r.ok && r.bytes) { if (p === 'profile/me/p' && (JSON.parse(td.decode(r.bytes)).at || 0) > (me.at || 0)) { App.settings.me = JSON.parse(td.decode(r.bytes)); App.save(); had[p] = JSON.stringify(App.settings.me); continue; } r = await sync.put(p, te.encode(t), r.rev); } if (r.ok) had[p] = t; }
    for (const p of Object.keys(had)) if (!want.has(p) && p !== 'profile/me/p') { const g = await sync.get(p); if (g) await sync.remove(p, g.rev); delete had[p]; } }

  async function loop() { const me = ++run; let wait = 2000, quick = true, peopleAt = 0;
    while (on && me === run) try {
      if (!friends && !oldServer) { const f = Friends({ sync, net, peek, changed: () => Quiet.on || App.people() }); try { await f.start(); friends = f; if (!f.name && App.settings.me?.name) await f.rename(App.settings.me.name); peopleAt = Date.now(); App.people(); } catch (e) { if (e.why !== 'old') throw e; oldServer = true; App.people(); } }
      const r = await sync.changes(S.since || 0, quick ? 0 : 25); if (me !== run) return; App.answered(sync.address);
      if (r.restarted) { S.since = 0; S.files = {}; S.extra = {}; for (const id of App.bibles()) for (const [t, v] of await bases(id)) await common(id, t, 0, v.data); friends = null; continue; }
      if (r.items.length) await solo(() => pull(r.items)); if (me !== run) return; if (S.since !== r.since) { S.since = r.since; await Keep.save('sync.json', S); }
      if (quick || r.items.some(i => i.path === 'together/all')) Together.meet();
      if (r.items.some(i => !/\/[fv]-/.test(i.path)) || quick) { App.pulled(); await push(); } else tell('ok');
      if (friends && Date.now() - peopleAt > 60000) { peopleAt = Date.now(); await friends.look(); } quick = false; wait = 2000;
    } catch (e) { if (me !== run) return; trouble(e);
      if (e.why === 'offline' && await sync.seek([cfg().address], find).catch(() => false)) { if (me !== run) return; cfg().last = sync.address; App.save(); quick = true; continue; } if (me !== run) return;
      await new Promise(r => { const t = setTimeout(r, wait); wake = () => { clearTimeout(t); r(); }; }); wait = Math.min(60000, wait * 1.7); quick = true; } }
  // Friends asks for things this device may have already
  async function peek(p, rev) { const s = split(p); if (!s) return null; const b = (await bases(s[0])).get(s[1]); return b?.rev === rev ? te.encode(b.data) : null; }
  addEventListener('online', () => wake()); document.addEventListener('visibilitychange', () => { if (!document.hidden) wake(); });
  async function start() { if (!cfg()?.words || on) return; S = await Keep.read('sync.json') || {}; if (S.id !== cfg().id) S = { id: cfg().id }; S.files ||= {}; try { sync = await Sync.open({ address: cfg().last || cfg().address, words: cfg().words, net }); } catch (e) { return trouble(e); } on = true; tell('starting'); loop(); }
  const stop = () => { on = false; run++; wake(); friends = null; oldServer = false; };
  async function connect(address, words, code) { const s = await Sync.open({ address, words, net }); await s.hello(); if (code) await s.start(code); await s.check(); stop(); await lane;
    if (cfg()?.id !== s.id) for (const id of App.bibles()) for (const [t, v] of await bases(id)) await common(id, t, 0, v.data);
    App.settings.sync = { address: s.address, words: Sync.tidy(words), id: s.id }; await App.save(); await start(); }
  async function off() { stop(); sync = null; App.settings.sync = null; state = ''; await App.save(); }

  // ---- the Devices page
  let step = '', msg = '', H = {}, seen = null; const atHome = c => /\/\/127\.0\.0\.1:/.test(c?.address || '');
  const WHY = { offline: 'Nothing answers at that address. Is the PC or server on, and is this device on the same network?', words: 'That server doesn’t know these words. Check them, or choose “First device”.', code: 'That isn’t the server’s code. It’s shown on the server, under its address.', full: 'The server’s disk is full.', server: 'The server had a problem. Plutonia Archive keeps trying.', app: 'Something from the server couldn’t be read. Plutonia Archive keeps trying.' };
  const line = () => !cfg()?.words ? 'Not syncing' : left > 30 ? `Sending, ${left} to go` : filing && state === 'ok' ? 'Up to date. Files are still going over' : state === 'ok' ? 'Everything is up to date' : state === 'offline' ? 'The home server can’t be reached now. Your changes go over when it answers.' : state === 'stuck' ? WHY[why] || WHY.app : 'Looking for changes';
  const field = (id, label, v = '') => `<input class="field" id="${id}" autocomplete="off" spellcheck="false" placeholder="${label}" aria-label="${label}" value="${esc(v)}">`, btn = (k, t, c = '') => `<button class="btn ${c}" data-sync="${k}">${t}</button>`, words = w => `<ol class="words">${w.split(' ').map(x => `<li>${esc(x)}</li>`).join('')}</ol>`;
  const where = () => [...(H.home || []), ...(H.away || []).map(a => a + ' (Tailscale, from anywhere)')].join(' or ');
  function page() { const c = cfg(), said = `<p class="warn" id="ssay" role="alert">${esc(msg)}</p>`;
    if (c?.words && step === 'fresh') return `<h2>Your secret words</h2>${words(c.words)}<p>Write these down and keep them safe. They lock your bibles before anything leaves this device, and you type them on your other devices. Nobody can give you new ones if you lose them.</p>${btn('done', 'I wrote them down', 'fill')}`;
    if (c?.words) return `<p id="syncline" role="status">${esc(line())}</p>${H.on ? `<p class="soft">This PC keeps your devices the same whenever it’s on. Its address: ${esc(where())}. Server code: ${esc(H.code || '')}</p>` : atHome(c) ? '' : `<p class="soft">Server: ${esc((c.last || c.address).replace(/^http:\/\//, ''))}</p>`}
      <label class="switchrow"><span><b>Sync PDFs, ebooks and full-size pictures too</b><small>Off: other devices get pages and smaller pictures only.</small></span><input type="checkbox" class="switch" data-set="syncFiles" ${App.settings.syncFiles !== false ? 'checked' : ''}></label>
      ${why === 'words' && state === 'stuck' ? `<h3>Give the server your words again</h3>${field('scode', 'Server code')}${said}${btn('again', 'Go on', 'fill')}` : ''}<h3>Add another device</h3><p>There, choose “Another device” and type the same secret words. Neptunia and Tempest use the same ones.</p>${step === 'show' ? words(c.words) + btn('done', 'Hide them') : btn('show', 'Show my secret words')} ${btn('off', 'Stop syncing this device')}`;
    if (step === 'pc') { const known = H.used; return `<h2>Use this PC</h2><p>A small part of Plutonia Archive keeps running without a window and starts with Windows, so your devices can sync while this PC is on. You can turn it off again in Neptunia, Tempest or here.</p>${known ? `<p>This PC was used for syncing before. Type the 8 secret words you got then.</p>${field('swords', 'Your 8 secret words')}` : ''}${said}<div class="row">${btn('usepc', known ? 'Start syncing' : 'Turn it on', 'fill')}${btn('done', 'Back')}</div>`; }
    if (step === 'first') return `<h2>First device</h2><p>For a home server, or the server of a friend you want to share with. Gravity shows its address and its code when it starts.</p>${field('saddr', 'Address, such as 192.168.1.20')}${field('scode', 'Server code')}${said}<div class="row">${btn('first1', 'Go on', 'fill')}${btn('done', 'Back')}</div>`;
    if (step === 'other') return `<h2>Another device</h2>${field('swords', 'Your 8 secret words')}<p class="soft" id="sfound">${found()}</p>${field('saddr', 'Address, such as 192.168.1.20', seen?.[0] || '')}${said}<div class="row">${btn('join', 'Start syncing', 'fill')}${btn('done', 'Back')}</div>`;
    return `<p>Plutonia Archive works on its own. With syncing you can open your bibles on your other devices, and share with friends. Everything is locked before it leaves this device: the server can’t read it.</p>
      <button class="choice" data-sync="other"><b>I have secret words already</b><small>From Neptunia, Tempest or another device. They work here too.</small></button><button class="choice" data-sync="first"><b>First device, with a home server</b><small>You get your own secret words. You need the server’s address and code.</small></button>${H.can ? `<button class="choice" data-sync="pc"><b>Use this PC</b><small>No server at home? This PC can do it while it’s on.</small></button>` : ''}`; }
  const found = () => seen === null ? 'Looking for your PC or home server' : seen.length ? 'Found it on your network.' : 'Nothing answered by itself. Type the address.';
  async function lookHome() { H = await home().catch(() => ({})); App.synced(true); }
  const say = t => { msg = t; const e = document.getElementById('ssay'); if (e) e.textContent = t; };
  document.addEventListener('click', async e => { const b = e.target.closest('[data-sync]'); if (!b) return; const k = b.dataset.sync, v = id => document.getElementById(id)?.value.trim() || ''; msg = '';
    if (['first1', 'join', 'again', 'usepc'].includes(k)) { const typed = !!document.getElementById('swords'), fresh = k === 'first1' || k === 'usepc' && !typed; let w = fresh ? Sync.newWords() : k === 'again' ? cfg().words : v('swords'), a = k === 'again' ? cfg().last || cfg().address : v('saddr'), c = k === 'join' ? '' : v('scode');
      const wrong = Sync.wrongWord(w); if (wrong) return say(/ /.test(wrong) ? wrong + '.' : `“${wrong}” isn’t one of the words. Check its spelling.`); if (k !== 'usepc' && !a) return say('Type the server’s address.'); if ((k === 'first1' || k === 'again') && !c) return say('Type the server’s code.'); b.disabled = true; say('Connecting');
      try { if (k === 'usepc') { if (!(H.running && H.on)) H = await home('on'); a = H.address; c = typed ? '' : H.code; } await connect(a, w, c); step = fresh ? 'fresh' : ''; msg = ''; App.synced(true); if (!fresh) App.toast('Connected. Your bibles are syncing.'); }
      catch (x) { b.disabled = false; say(WHY[x.why] || (x.message === 'other' ? 'Another copy of Gravity is already running on this PC. Choose “First device” and give its address and code.' : 'That didn’t work: ' + x.message)); } return; }
    if (k === 'off') { if (!await App.sure('Stop syncing this device?', 'Your bibles stay here. They just won’t change together with your other devices, and friends stop getting your changes.', 'Stop syncing')) return; await off(); step = ''; } else step = k === 'done' ? '' : k; App.synced(true);
    if (k === 'other') { seen = null; seen = await find().catch(() => []); if (step === 'other') { const f = document.getElementById('sfound'), a = document.getElementById('saddr'); if (f) f.textContent = found(); if (a && !a.value && seen[0]) a.value = seen[0]; } } });
  const last = async (id, t) => { const v = (await bases(id)).get(t); return v ? JSON.parse(v.data) : null; };
  return { last, start, later, push, page, line, lookHome, fetchFile, fetchView, get sync() { return on ? sync : null; }, get friends() { return friends; }, get old() { return oldServer; }, get on() { return on; }, get state() { return state; }, get home() { return H; } };
})();
