// Shows a note written the way Obsidian does: Markdown with [[links]], ![[pictures]], callouts and tasks.
// Everything is escaped first, so what's in a note is only ever shown, never run.
//   Notes.html(text, {find(target) -> item or null, own})   a line of a task carries data-line, to tick it
//   Notes.links(text)                                       the targets of its links and pictures
const Notes = (() => {
  const LINK = /(!?)\[\[([^\[\]\n]+?)\]\]/g;
  const target = s => { const [t, ...as] = s.split('|'), [name, ...head] = t.split('#'); return { name: name.trim(), head: head.join('#').trim(), as: as.join('|').trim() }; };
  const links = text => { const out = []; for (const m of text.matchAll(LINK)) out.push(target(m[2]).name); for (const m of text.matchAll(/!?\[[^\]\n]*\]\(<?([^)>\n]+)>?\)/g)) if (!/^[a-z]+:/i.test(m[1])) try { out.push(decodeURIComponent(m[1])); } catch { out.push(m[1]); } return out.filter(Boolean); };
  const slug = s => s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '-');
  const CALL = { note: 'Note', info: 'Info', tip: 'Tip', hint: 'Tip', important: 'Important', warning: 'Warning', caution: 'Warning', danger: 'Danger', quote: 'Quote', example: 'Example', question: 'Question', todo: 'To do', success: 'Done', bug: 'Problem', abstract: 'Summary', summary: 'Summary' };

  function html(text, ctx = {}, depth = 0) {
    const find = ctx.find || (() => null), pics = [];
    function embed(name, as, alone) {
      const i = find(name); if (!i) return `<span class="lost" title="Not in this bible">${esc(as || name)}</span>`;
      const label = as && !/^\d+(x\d+)?$/.test(as) ? as : '', w = /^(\d+)/.exec(/^\d+(x\d+)?$/.test(as) ? as : '')?.[1];
      if (i.kind === 'picture') return `<img class="pic${alone ? ' alone' : ''}" data-pic="${esc(i.id)}" alt="${esc(label || i.title.replace(/\.\w+$/, ''))}"${w ? ` style="width:${Math.min(+w, 2000)}px"` : ''}>`;
      if (i.kind === 'page') return depth > 1 ? go(i, as || i.title) : `<div class="within"><a class="withinname" data-go="${esc(i.id)}" href="#">${esc(i.title)}</a>${html(i.text || '', { ...ctx, own: false }, depth + 1)}</div>`;
      return `<a class="attached" data-go="${esc(i.id)}" href="#"><b>${esc(i.ext)}</b>${esc(label || i.title.replace(/\.\w+$/, ''))}</a>`;
    }
    const go = (i, label, head = '') => `<a class="link" data-go="${esc(i.id)}"${head ? ` data-head="${esc(slug(head))}"` : ''} href="#">${esc(label)}</a>`;
    function inline(s) {
      const kept = [], keep = h => `\u0001${kept.push(h) - 1}\u0001`;
      s = s.replace(/\u0001/g, '');
      s = s.replace(/(`+)(.+?)\1/g, (_, q, c) => keep(`<code>${esc(c.trim())}</code>`));
      s = s.replace(/\\([\\`*_{}\[\]()#+.!~=|>-])/g, (_, c) => keep(esc(c)));
      const alone = /^\s*!(\[\[[^\]]+\]\]|\[[^\]]*\]\([^)]+\))\s*$/.test(s);
      s = s.replace(LINK, (_, bang, t) => { const { name, head, as } = target(t); if (bang) return keep(embed(name, as, alone)); if (!name && head) return keep(`<a class="link" data-head="${esc(slug(head))}" href="#">${esc(as || head)}</a>`);
        const i = find(name), label = as || (name.split('/').pop() + (head ? ' › ' + head : '')); return keep(i ? go(i, label, head) : `<a class="link new" data-new="${esc(name)}" href="#">${esc(label)}</a>`); });
      s = s.replace(/(!?)\[([^\]\n]*)\]\(<?([^)>\n]+?)>?(?:\s+"[^"]*")?\)/g, (all, bang, label, to) => {
        if (/^(https?|mailto):/i.test(to)) return keep(`<a class="out" href="${esc(to)}" target="_blank" rel="noreferrer noopener">${bang ? 'Picture on the web' + (label ? ': ' : '') : ''}${esc(label || (bang ? '' : to))}</a>`);
        if (/^[a-z][a-z0-9+.-]*:/i.test(to)) return keep(esc(label)); let n = to; try { n = decodeURIComponent(to); } catch {} if (bang) return keep(embed(n, label, alone)); const i = find(n.replace(/\.md$/i, '')); return keep(i ? go(i, label || i.title) : esc(label)); });
      s = s.replace(/\bhttps?:\/\/[^\s<>")\]\u0001]+[^\s<>")\].,;:!?'\u0001]/g, u => keep(`<a class="out" href="${esc(u)}" target="_blank" rel="noreferrer noopener">${esc(u.replace(/^https?:\/\/(www\.)?/, ''))}</a>`));
      s = s.replace(/<br\s*\/?>/gi, () => keep('<br>')); s = esc(s);
      s = s.replace(/&lt;(\/?)(u|sub|sup|kbd|mark|b|i|em|strong)&gt;/g, '<$1$2>');
      s = s.replace(/\*\*\*(?=\S)(.+?)(?<=\S)\*\*\*/g, '<b><i>$1</i></b>').replace(/\*\*(?=\S)(.+?)(?<=\S)\*\*/g, '<b>$1</b>').replace(/(?<!\w)__(?=\S)(.+?)(?<=\S)__(?!\w)/g, '<b>$1</b>')
        .replace(/\*(?=\S)([^*]+?)(?<=\S)\*/g, '<i>$1</i>').replace(/(?<!\w)_(?=\S)([^_]+?)(?<=\S)_(?!\w)/g, '<i>$1</i>').replace(/~~(.+?)~~/g, '<s>$1</s>').replace(/==(.+?)==/g, '<mark>$1</mark>')
        .replace(/(^|\s)#([\p{L}_][\p{L}\p{N}_/-]*)/gu, (_, a, t) => `${a}<a class="tag" data-tag="${t}" href="#">${t}</a>`);
      for (let k = 0; k < 3 && s.includes('\u0001'); k++) s = s.replace(/\u0001(\d+)\u0001/g, (_, n) => kept[n] ?? '');
      return s;
    }
    const width = s => s.replace(/\t/g, '    ').match(/^ */)[0].length, ITEM = /^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$/;
    function list(ls) { // [{t,n}], all of one list
      const first = width(ls[0].t), num = /^\s*\d/.test(ls[0].t); let out = '', at = 0;
      while (at < ls.length) { const m = ITEM.exec(ls[at].t), kids = []; const l = ls[at++]; while (at < ls.length && (!ITEM.test(ls[at].t) || width(ls[at].t) > first)) kids.push(ls[at++]);
        const task = /^\[([ xX])\]\s+(.*)$/.exec(m ? m[3] : l.t.trim()); let inner = task ? `<button class="tick" role="checkbox" aria-checked="${task[1] !== ' '}"${ctx.own ? ` data-line="${l.n}"` : ' disabled'}></button><span>${inline(task[2])}</span>` : inline(m ? m[3] : l.t.trim());
        const k = kids.findIndex(x => ITEM.test(x.t)), more = k < 0 ? kids : kids.slice(0, k); for (const x of more) if (x.t.trim()) inner += '<br>' + inline(x.t.trim()); if (k >= 0) inner += list(kids.slice(k));
        out += `<li${task ? ` class="task${task[1] !== ' ' ? ' done' : ''}"` : ''}>${inner}</li>`; }
      const start = /^\s*(\d+)/.exec(ls[0].t)?.[1]; return num ? `<ol${start !== '1' ? ` start="${+start}"` : ''}>${out}</ol>` : `<ul>${out}</ul>`; }
    const cells = r => r.trim().replace(/^\||\|$/g, '').split(/(?<!\\)\|/).map(c => c.trim().replace(/\\\|/g, '|'));
    function blocks(ls) {
      let out = '', i = 0; const para = []; const flush = () => { if (para.length) { const h = para.map(inline); out += para.length === 1 && /^<img class="pic alone"/.test(h[0]) ? `<figure>${h[0]}</figure>` : `<p>${h.join('<br>')}</p>`; para.length = 0; } };
      while (i < ls.length) { const t = ls[i].t; let m;
        if (!t.trim()) { flush(); i++; continue; }
        if (m = /^\s*(```+|~~~+)(.*)$/.exec(t)) { flush(); const c = []; i++; while (i < ls.length && !ls[i].t.trim().startsWith(m[1])) c.push(ls[i++].t); i++; out += `<pre><code>${esc(c.join('\n'))}</code></pre>`; continue; }
        if (m = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*$/.exec(t)) { flush(); const n = m[1].length; out += `<h${Math.min(n + 1, 6)} class="h${n}" id="h-${esc(slug(m[2].replace(/\[\[|\]\]|[*_=]/g, '')))}">${inline(m[2])}</h${Math.min(n + 1, 6)}>`; i++; continue; }
        if (/^\s{0,3}([-*_])(\s*\1){2,}\s*$/.test(t)) { flush(); out += '<hr>'; i++; continue; }
        if (/^\s*>/.test(t)) { flush(); const q = []; while (i < ls.length && /^\s*>/.test(ls[i].t)) { q.push({ t: ls[i].t.replace(/^\s*>\s?/, ''), n: ls[i].n }); i++; } const c = /^\[!([\w-]+)\]([+-]?)\s*(.*)$/.exec(q[0].t);
          if (c) { const k = c[1].toLowerCase(), name = c[3] || CALL[k] || c[1]; out += c[2] ? `<details class="call" data-k="${esc(k)}"${c[2] === '+' ? ' open' : ''}><summary>${inline(name)}</summary>${blocks(q.slice(1))}</details>` : `<div class="call" data-k="${esc(k)}"><b class="callname">${inline(name)}</b>${blocks(q.slice(1))}</div>`; } else out += `<blockquote>${blocks(q)}</blockquote>`; continue; }
        if (/\|/.test(t) && ls[i + 1] && /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/.test(ls[i + 1].t) && /-/.test(ls[i + 1].t) && ls[i + 1].t.includes('|')) { flush(); const h = cells(t), al = cells(ls[i + 1].t).map(c => /^:.*:$/.test(c) ? 'center' : /:$/.test(c) ? 'right' : ''); i += 2; let r = ''; const cell = (g, c, k) => `<${g}${al[k] ? ` style="text-align:${al[k]}"` : ''}>${inline(c)}</${g}>`;
          while (i < ls.length && ls[i].t.trim() && ls[i].t.includes('|')) { const c = cells(ls[i++].t); r += `<tr>${h.map((_, k) => cell('td', c[k] || '', k)).join('')}</tr>`; } out += `<div class="wide"><table><thead><tr>${h.map((c, k) => cell('th', c, k)).join('')}</tr></thead><tbody>${r}</tbody></table></div>`; continue; }
        if (ITEM.test(t)) { flush(); const l = [], num = /^\s*\d/.test(t), w = width(t); while (i < ls.length) { const x = ls[i].t; if (!x.trim()) { const nx = ls[i + 1]; if (nx && (ITEM.test(nx.t) && (width(nx.t) > w || /^\s*\d/.test(nx.t) === num) || width(nx.t) > w + 1 && nx.t.trim())) { i++; continue; } break; }
            const it = ITEM.test(x); if (it && width(x) < w || it && width(x) === w && /^\s*\d/.test(x) !== num || !it && width(x) <= w) break; l.push(ls[i++]); } out += list(l); continue; }
        para.push(t); i++; }
      flush(); return out; }
    text = String(text).replace(/\r/g, ''); let n = 0, props = ''; const f = /^---\n([\s\S]*?)\n---(\n|$)/.exec(text);
    if (f) { n = f[0].split('\n').length - 1; text = text.slice(f[0].length); const rows = []; let key = null; for (const l of f[1].split('\n')) { const a = /^([^:\s][^:]*):\s*(.*)$/.exec(l), b = /^\s*-\s+(.*)$/.exec(l); if (a) rows.push(key = [a[1], a[2].replace(/^\[(?!\[)(.*)\]$/, '$1').replace(/^["']|["']$/g, '')]); else if (b && key) key[1] += (key[1] ? ', ' : '') + b[1].replace(/^["']|["']$/g, ''); }
      const show = rows.filter(r => r[1]); if (show.length) props = `<dl class="props">${show.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${inline(v)}</dd>`).join('')}</dl>`; }
    text = text.replace(/%%[\s\S]*?%%/g, c => '\n'.repeat(c.split('\n').length - 1));
    return props + blocks(text.split('\n').map((t, k) => ({ t, n: n + k })));
  }
  return { html, links, target, slug, LINK };
})();
