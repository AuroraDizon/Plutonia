// Joins two edited copies of a scene, paragraph by paragraph, given the copy both started from.
// Returns a list of {t:[paragraphs]} and, where both changed the same place, {a:[...], b:[...]}.
function pairs(o, n) {
  const w = n.length + 1, L = new Uint32Array((o.length + 1) * w);
  for (let i = o.length - 1; i >= 0; i--) for (let j = n.length - 1; j >= 0; j--)
    L[i * w + j] = o[i] === n[j] ? L[(i + 1) * w + j + 1] + 1 : Math.max(L[(i + 1) * w + j], L[i * w + j + 1]);
  const m = new Map(); let i = 0, j = 0;
  while (i < o.length && j < n.length)
    if (o[i] === n[j]) m.set(i++, j++); else if (L[(i + 1) * w + j] >= L[i * w + j + 1]) i++; else j++;
  return m;
}
function merge3(o, a, b) {
  const ma = pairs(o, a), mb = pairs(o, b), out = [], same = (x, y) => x.length === y.length && x.every((v, i) => v === y[i]);
  const add = t => { if (!t.length) return; const l = out[out.length - 1]; l && l.t ? l.t.push(...t) : out.push({ t: [...t] }); };
  let i = 0, x = 0, y = 0;
  for (let k = 0; k <= o.length; k++) {
    const end = k === o.length;
    if (!end && !(ma.has(k) && mb.has(k))) continue;
    const ka = end ? a.length : ma.get(k), kb = end ? b.length : mb.get(k);
    const O = o.slice(i, k), A = a.slice(x, ka), B = b.slice(y, kb);
    if (same(A, O)) add(B); else if (same(B, O) || same(A, B)) add(A); else for (const p of closer(O, A, B)) p.t ? add(p.t) : out.push(p);
    if (!end) add([o[k]]);
    i = k + 1; x = ka + 1; y = kb + 1;
  }
  return out;
}
// Neighboring paragraphs that both changed: a paragraph is still the same one while most of it is, so each is joined by itself
const edge = (x, y) => { const n = Math.min(x.length, y.length); let p = 0, s = 0; while (p < n && x[p] === y[p]) p++; while (s < n - p && x[x.length - 1 - s] === y[y.length - 1 - s]) s++; return [p, s]; };
const alike = (x, y) => { if (x === y) return true; const [p, s] = edge(x, y); return p + s >= Math.min(x.length, y.length) * .6 && p + s > 3; };
function follow(o, n) { const w = n.length + 1, L = new Float64Array((o.length + 1) * w), sim = o.map(x => n.map(y => x === y ? 1.01 : alike(x, y) ? 1 : 0)), m = new Map(); let i, j;
  for (i = o.length - 1; i >= 0; i--) for (j = n.length - 1; j >= 0; j--) L[i * w + j] = Math.max(sim[i][j] && L[(i + 1) * w + j + 1] + sim[i][j], L[(i + 1) * w + j], L[i * w + j + 1]);
  for (i = j = 0; i < o.length && j < n.length;) if (sim[i][j] && L[i * w + j] === L[(i + 1) * w + j + 1] + sim[i][j]) m.set(i++, j++); else if (L[i * w + j] === L[(i + 1) * w + j]) i++; else j++; return m; }
function closer(o, a, b) { if (o.length * (a.length + b.length) > 40000) return [{ a, b }];
  const ma = follow(o, a), mb = follow(o, b), out = [], same = (x, y) => x.length === y.length && x.every((v, i) => v === y[i]); let i = 0, x = 0, y = 0;
  for (let k = 0; k <= o.length; k++) { const end = k === o.length; if (!end && !(ma.has(k) && mb.has(k))) continue;
    const O = o.slice(i, k), A = a.slice(x, end ? a.length : ma.get(k)), B = b.slice(y, end ? b.length : mb.get(k));
    if (same(A, B)) out.push({ t: A }); else { const p = A.filter(v => !O.includes(v)), q = B.filter(v => !O.includes(v)); if (!O.length || !p.length || !q.length) out.push({ t: [...p, ...q] }); else out.push({ a: p, b: q }); }
    if (!end) out.push(onePara(o[k], a[ma.get(k)], b[mb.get(k)])); i = k + 1; x = ma.get(k) + 1; y = mb.get(k) + 1; }
  return out.filter(p => !p.t || p.t.length); }
// each side changed one stretch of the paragraph: if the stretches don't overlap, both changes go in
function onePara(o, a, b) { if (a === b || b === o) return { t: [a] }; if (a === o) return { t: [b] }; const [pa, sa] = edge(o, a), [pb, sb] = edge(o, b);
  if (pa === pb && o.length === pa + sa && o.length === pb + sb) { const x = a.slice(pa, a.length - sa), y = b.slice(pb, b.length - sb); return { t: [o.slice(0, pa) + (x.startsWith(y) ? x : y.startsWith(x) ? y : x + y) + o.slice(pa)] }; }
  if (o.length - sa <= pb) return { t: [a.slice(0, a.length - sa) + o.slice(o.length - sa, pb) + b.slice(pb)] };
  if (o.length - sb <= pa) return { t: [b.slice(0, b.length - sb) + o.slice(o.length - sb, pa) + a.slice(pa)] };
  return { a: [a], b: [b] }; }
if (typeof module !== 'undefined') module.exports = { merge3 };
