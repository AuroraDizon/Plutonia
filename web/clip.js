// A saved web page, made tidy: the words, headings, lists, tables and pictures, without menus and advertisements.
// DOMParser's documents are lifeless: nothing in them runs or is fetched. What comes out is a note (md.js).
const Clip = (() => {
  const td = b => new TextDecoder().decode(b), J = r => ({ type: r.headers.get('X-Type') || '', at: decodeURIComponent(r.headers.get('X-Final') || '') });
  const get = async at => { const r = await ask('/_web?at=' + encodeURIComponent(at)); return { ...J(r), bytes: new Uint8Array(await r.arrayBuffer()) }; };
  const OFF = 'script,style,noscript,template,iframe,object,embed,form,button,input,select,textarea,nav,footer,aside,dialog,svg,canvas,video,audio,[hidden],[aria-hidden=true],[role=navigation],[role=banner],[role=complementary],[role=search],[role=dialog],.mw-editsection,.noprint,.navbox,.sidebar-nav,.advert,.ad,.ads,.cookie,.newsletter,.share,.social,.comments,#comments,.related,.breadcrumbs,sup.reference';
  function main(doc) {
    for (const e of doc.querySelectorAll(OFF)) e.remove(); const size = e => e.textContent.trim().length;
    const pick = [...doc.querySelectorAll('article,main,[role=main],#mw-content-text,.post-content,.entry-content,.article-body')].map(e => [e, size(e)]).sort((a, b) => b[1] - a[1])[0], all = size(doc.body);
    if (pick && pick[1] > 250 && pick[1] > all * .25) return pick[0];
    let best = doc.body, most = 0; for (const e of doc.querySelectorAll('div,section,td')) { const n = [...e.children].filter(c => /^(P|UL|OL|H[1-6]|BLOCKQUOTE|TABLE|FIGURE|PRE)$/.test(c.tagName)).reduce((s, c) => s + size(c), 0); if (n > most) { most = n; best = e; } }
    return most > all * .3 ? best : doc.body; }
  function write(root, base, pics) {
    const abs = u => { try { const x = new URL(u, base); return /^https?:$/.test(x.protocol) ? x.href : ''; } catch { return ''; } }, tidy = s => s.replace(/[ \t\n\r\f]+/g, ' ');
    const src = e => { const set = (e.getAttribute('srcset') || e.getAttribute('data-srcset') || '').split(/,\s+/).map(x => x.trim().split(/\s+/)).filter(x => x[0]).sort((a, b) => parseFloat(b[1] || 0) - parseFloat(a[1] || 0)); const ok = set.find(x => !/^\d+w$/.test(x[1] || '') || parseFloat(x[1]) <= 2400); return abs(ok?.[0] || e.getAttribute('data-src') || e.getAttribute('data-original') || e.getAttribute('src') || ''); };
    const pic = e => { const u = src(e), w = +e.getAttribute('width') || 999, h = +e.getAttribute('height') || 999; if (!u || w < 60 || h < 60) return ''; pics.add(u); return `\n\n\u0002${u}\u0002\n\n`; };
    const mark = (s, m) => { const t = s.trim(); return t ? s.match(/^\s*/)[0] + m + t + m + s.match(/\s*$/)[0] : s; };
    const safe = s => s.replace(/([*_`\[\]\\])/g, '\\$1');
    function kids(e, c) { let o = ''; for (const n of e.childNodes) o += node(n, c); return o; }
    function node(n, c = {}) {
      if (n.nodeType === 3) return c.pre ? n.data : safe(tidy(n.data)); if (n.nodeType !== 1) return ''; const t = n.tagName;
      switch (t) {
        case 'H1': case 'H2': case 'H3': case 'H4': case 'H5': case 'H6': { const s = kids(n, c).replace(/\s+/g, ' ').trim(); return s ? `\n\n${'#'.repeat(Math.max(2, +t[1]))} ${s}\n\n` : ''; }
        case 'BR': return '\n'; case 'HR': return '\n\n---\n\n'; case 'IMG': return pic(n);
        case 'B': case 'STRONG': return mark(kids(n, c), '**'); case 'I': case 'EM': return mark(kids(n, c), '*'); case 'CODE': return c.pre ? n.textContent : '`' + n.textContent + '`';
        case 'PRE': return `\n\n\`\`\`\n${n.textContent.replace(/\n$/, '')}\n\`\`\`\n\n`;
        case 'A': { const s = kids(n, c), u = abs(n.getAttribute('href') || ''); return !u || !s.trim() || /\u0002/.test(s) || u.split('#')[0] === base.split('#')[0] ? s : `[${s.trim().replace(/\n+/g, ' ')}](${u.replace(/\(/g, '%28').replace(/\)/g, '%29')})`; }
        case 'BLOCKQUOTE': return '\n\n' + kids(n, c).trim().replace(/\n{3,}/g, '\n\n').split('\n').map(l => '> ' + l).join('\n') + '\n\n';
        case 'UL': case 'OL': { let k = 0, o = ''; for (const li of n.children) if (li.tagName === 'LI') { const s = kids(li, c).trim().replace(/\n{2,}/g, '\n'); if (s) o += (t === 'OL' ? ++k + '. ' : '- ') + s.split('\n').join('\n    ') + '\n'; } return `\n\n${o}\n`; }
        case 'TABLE': { const rows = [...n.rows].map(r => [...r.cells].map(x => kids(x, c).replace(/\u0002[^\u0002]*\u0002/g, m => m).replace(/\s*\n\s*/g, ' ').replace(/\|/g, '\\|').trim())).filter(r => r.some(Boolean)); const w = Math.max(0, ...rows.map(r => r.length)); if (!w) return ''; if (w === 1 || rows.length === 1) return '\n\n' + rows.flat().filter(Boolean).join('\n\n') + '\n\n';
          const line = r => '| ' + Array.from({ length: w }, (_, i) => r[i] || '').join(' | ') + ' |'; return `\n\n${line(rows[0])}\n|${' --- |'.repeat(w)}\n${rows.slice(1).map(line).join('\n')}\n\n`; }
        case 'P': case 'DIV': case 'SECTION': case 'ARTICLE': case 'FIGURE': case 'FIGCAPTION': case 'HEADER': case 'MAIN': case 'DL': case 'DT': case 'DD': case 'DETAILS': case 'SUMMARY': return `\n\n${kids(n, c)}\n\n`;
        default: return kids(n, c); } }
    return kids(root, {}).replace(/[ \t]+\n/g, '\n').replace(/\n[ \t]+(?=\S)(?!([-*]|\d+\.) |\u0002)/g, m => /^\n {4}/.test(m) ? m : '\n').replace(/\n{3,}/g, '\n\n').trim(); }
  // -> {title, text, at, pictures:[{url, mark}]}: each picture's place in the text is its mark
  async function page(address) {
    const g = await get(address); if (/^application\/pdf/i.test(g.type) || td(g.bytes.slice(0, 5)) === '%PDF-') return { pdf: g.bytes, at: g.at };
    if (/^image\//i.test(g.type)) return { image: g.bytes, type: g.type, at: g.at };
    let set = /charset=["']?([\w-]+)/i.exec(g.type)?.[1] || /<meta[^>]+charset=["']?([\w-]+)/i.exec(td(g.bytes.slice(0, 3000)))?.[1] || 'utf-8', html; try { html = new TextDecoder(set).decode(g.bytes); } catch { html = td(g.bytes); }
    const doc = new DOMParser().parseFromString(html, 'text/html'), meta = n => doc.querySelector(`meta[property="${n}"],meta[name="${n}"]`)?.getAttribute('content')?.trim();
    const title = (meta('og:title') || doc.querySelector('h1')?.textContent || doc.title || new URL(g.at).hostname).replace(/\s+/g, ' ').trim().slice(0, 120), base = doc.querySelector('base[href]')?.getAttribute('href'), at = base ? new URL(base, g.at).href : g.at, pics = new Set();
    let text = write(main(doc), at, pics); const first = /^#+ (.*)$/m.exec(text); if (first && first.index < 5 && first[1].replace(/\\/g, '').trim() === title) text = text.slice(first[0].length).trim();
    return { title, at: g.at, text, thin: text.replace(/\u0002[^\u0002]*\u0002/g, '').length < 200, pictures: [...pics] }; }
  return { page, get };
})();
