// Reads an ebook (.epub): a zip with web pages in it. Only words and pictures are taken out of those pages;
// they are built again from a short list of allowed things, so nothing in a book can run or reach the web.
const Ebook = (() => {
  const td = new TextDecoder();
  async function unzip(buf) {
    const v = new DataView(buf), n = buf.byteLength; let e = n - 22; while (e >= 0 && v.getUint32(e, true) !== 0x06054b50) e--; if (e < 0) throw Error('This ebook can’t be read.');
    const files = new Map(); let at = v.getUint32(e + 16, true);
    for (let k = v.getUint16(e + 10, true); k--;) { if (v.getUint32(at, true) !== 0x02014b50) break; const nl = v.getUint16(at + 28, true), how = v.getUint16(at + 10, true), size = v.getUint32(at + 20, true), off = v.getUint32(at + 42, true);
      files.set(td.decode(new Uint8Array(buf, at + 46, nl)), { how, size, off }); at += 46 + nl + v.getUint16(at + 30, true) + v.getUint16(at + 32, true); }
    return async name => { const f = files.get(name); if (!f) return null; const s = f.off + 30 + v.getUint16(f.off + 26, true) + v.getUint16(f.off + 28, true), b = new Uint8Array(buf, s, f.size); if (!f.how) return b; if (f.how !== 8) throw Error('This ebook can’t be read.');
      return new Uint8Array(await new Response(new Blob([b]).stream().pipeThrough(new DecompressionStream('deflate-raw'))).arrayBuffer()); }; }
  const near = (from, to) => { try { return decodeURIComponent(new URL(to, 'http://b/' + from.split('/').map(encodeURIComponent).join('/')).pathname.slice(1)); } catch { return ''; } };
  const YES = new Set('P DIV SPAN H1 H2 H3 H4 H5 H6 B I EM STRONG U S SMALL SUB SUP BR HR UL OL LI DL DT DD BLOCKQUOTE PRE CODE TABLE THEAD TBODY TR TD TH FIGURE FIGCAPTION SECTION ARTICLE ASIDE CITE Q A IMG'.split(' '));
  async function open(buf) {
    const get = await unzip(buf), xml = async (n, t = 'application/xml') => { const b = await get(n); return b && new DOMParser().parseFromString(td.decode(b), t); };
    if (await get('META-INF/encryption.xml') && await get('META-INF/rights.xml')) throw Error('This ebook is locked by its shop, so only their app can open it.');
    const opfAt = (await xml('META-INF/container.xml'))?.getElementsByTagNameNS('*', 'rootfile')[0]?.getAttribute('full-path'), opf = opfAt && await xml(opfAt); if (!opf) throw Error('This ebook can’t be read.');
    const tags = n => [...opf.getElementsByTagNameNS('*', n)], items = new Map(tags('item').map(i => [i.getAttribute('id'), { at: near(opfAt, i.getAttribute('href') || ''), type: i.getAttribute('media-type') || '', props: i.getAttribute('properties') || '' }]));
    const spine = tags('itemref').map(i => items.get(i.getAttribute('idref'))).filter(i => i && /html/.test(i.type)).map(i => i.at), names = new Map();
    const nav = [...items.values()].find(i => /\bnav\b/.test(i.props)), ncx = [...items.values()].find(i => /ncx/.test(i.type));
    try { if (nav) { const d = await xml(nav.at, 'text/html'); for (const a of d.querySelectorAll('nav a[href]')) { const p = near(nav.at, a.getAttribute('href').split('#')[0]); if (!names.has(p)) names.set(p, a.textContent.trim()); } }
      else if (ncx) { const d = await xml(ncx.at); for (const p of d.getElementsByTagNameNS('*', 'navPoint')) { const t = p.getElementsByTagNameNS('*', 'text')[0]?.textContent.trim(), s = near(ncx.at, (p.getElementsByTagNameNS('*', 'content')[0]?.getAttribute('src') || '').split('#')[0]); if (t && !names.has(s)) names.set(s, t); } } } catch {}
    const urls = []; async function chapter(n) {
      const at = spine[n], d = await xml(at, 'text/html'), out = document.createElement('div'); if (!d) return out;
      const copy = async (from, to) => { for (const c of from.childNodes) { if (c.nodeType === 3) { to.append(c.data); continue; } if (c.nodeType !== 1) continue; const t = c.tagName.toUpperCase();
          if (/^(SCRIPT|STYLE|HEAD|TITLE|IFRAME|OBJECT)$/.test(t)) continue; if (t === 'IMG' || t === 'IMAGE') { const b = await get(near(at, c.getAttribute('src') || c.getAttribute('xlink:href') || c.getAttribute('href') || '')).catch(() => null); if (b) { const i = new Image(), u = URL.createObjectURL(new Blob([b])); urls.push(u); i.src = u; i.alt = c.getAttribute('alt') || ''; to.append(i); } continue; }
          if (!YES.has(t)) { await copy(c, to); continue; } const e = document.createElement(t); if (t === 'A') { const h = c.getAttribute('href') || '', k = h && !/^[a-z]+:/i.test(h) ? spine.indexOf(near(at, h.split('#')[0])) : -1; if (k >= 0) { e.href = '#'; e.dataset.chapter = k; } } await copy(c, e); to.append(e); } };
      await copy(d.body, out); return out; }
    const meta = n => tags(n)[0]?.textContent.trim() || '';
    return { title: meta('title'), by: meta('creator'), chapters: spine.map((p, i) => names.get(p) || ''), chapter, close: () => urls.splice(0).forEach(u => URL.revokeObjectURL(u)) }; }
  return { open };
})();
