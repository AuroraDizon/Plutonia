"""Makes Plutonia's pictures from NASA's photo of Pluto (New Horizons, July 2015; NASA/JHUAPL/SwRI, public domain):
    python tools/art.py "Pluto in True Color - High-Res (cropped).jpg"      (needs numpy and Pillow)
web/pluto.webp is the planet by itself, web/logo.webp, web/icon.png and plutonia.ico the logo: Pluto, with its heart, in a ring of rose gold."""
import sys
import numpy as np
from PIL import Image, ImageFilter
Image.MAX_IMAGE_PIXELS = None
src = Image.open(sys.argv[1]).convert('RGB')
im = src.resize((1800, 1800), Image.LANCZOS)
a = np.asarray(im).astype(np.float32) / 255
lum = a.max(2)
# the sky is black: what's joined to the middle is the planet. Its lit edge is a circle; the night side fades by itself
yy, xx = np.mgrid[0:1800, 0:1800].astype(np.float32)
ys, xs = np.where(lum > .10)
# the circle through the lit edge (left, top, right)
pts = []
for y in range(150, 1500, 10):
    r = np.where(lum[y] > .10)[0]
    if len(r): pts.append((r[0], y))
for x in range(300, 1300, 10):
    c = np.where(lum[:, x] > .10)[0]
    if len(c): pts.append((x, c[0]))
P = np.array(pts, float); A = np.c_[2 * P, np.ones(len(P))]
for _ in range(6):
    s = np.linalg.lstsq(A, (P ** 2).sum(1), rcond=None)[0]; cx, cy = s[:2]; R = np.sqrt(s[2] + cx * cx + cy * cy)
    off = np.abs(np.hypot(P[:, 0] - cx, P[:, 1] - cy) - R); k = off < max(3, 2 * np.median(off)); P, A = P[k], A[k]
print('circle', cx, cy, R)
d = np.hypot(xx - cx, yy - cy)
alpha = np.clip(R - 1.5 - d, 0, 1)
S = int(np.ceil(R)) * 2 + 8
def cut(size):
    o = np.zeros((S, S, 4), np.float32); x0, y0 = int(cx - S / 2), int(cy - S / 2)
    X0, Y0 = max(x0, 0), max(y0, 0); X1, Y1 = min(x0 + S, 1800), min(y0 + S, 1800)
    o[Y0 - y0:Y1 - y0, X0 - x0:X1 - x0, :3] = a[Y0:Y1, X0:X1]; o[Y0 - y0:Y1 - y0, X0 - x0:X1 - x0, 3] = alpha[Y0:Y1, X0:X1]
    return Image.fromarray((o * 255).round().astype(np.uint8)).resize((size, size), Image.LANCZOS)
cut(1600).save('web/pluto.webp', quality=88, method=6)

def logo(px, stars=True, ring=.052, planet=.79):
    N = px * 2; y, x = np.mgrid[0:N, 0:N].astype(np.float32); u, v = (x + .5) / N * 2 - 1, (y + .5) / N * 2 - 1; r = np.hypot(u, v); rng = np.random.default_rng(1930)
    sky = np.array([.030, .024, .040]) + np.exp(-((u + .5) ** 2 + (v - .6) ** 2) * 2)[..., None] * np.array([.10, .055, .06])
    if stars:
        n = 150; sx, sy, m = rng.uniform(-1, 1, n), rng.uniform(-1, 1, n), rng.pareto(2.2, n) * .16
        for i in range(n):
            q = ((u - sx[i]) ** 2 + (v - sy[i]) ** 2); sky += (min(m[i], 1) * np.exp(-q / (2 * (.0032 + .002 * min(m[i], 1)) ** 2)))[..., None] * np.array([1, .95, .9])
    out = np.dstack([sky, np.ones_like(r)]); inner = .985 - 2 * ring
    # the ring: a rounded band of metal that mirrors a soft, uneven room
    mid = .985 - ring; t = (r - mid) / ring; on = np.abs(t) < 1; ang = np.arctan2(v, u)
    nz = np.sqrt(np.clip(1 - t * t, 0, 1)); nx, ny = np.cos(ang) * t, np.sin(ang) * t
    up = -ny * .85 - nx * .35
    env = .30 + .55 * np.exp(-((up - .52) / .17) ** 2) + .24 * np.exp(-((up + .55) / .14) ** 2) - .20 * np.exp(-((up - .12) / .14) ** 2)
    env *= .80 + .32 * np.cos(ang * 2 + 1.9) + .13 * np.cos(ang * 3 - .6); env = np.clip(env * (.55 + .45 * nz), 0, 1.25)
    lo, md, hi = np.array([.16, .07, .06]), np.array([.80, .53, .44]), np.array([1, .94, .88])
    e = env[..., None]; metal = np.where(e < .55, lo + (md - lo) * (e / .55), md + (hi - md) * np.clip((e - .55) / .5, 0, 1))
    out[on, :3] = metal[on]
    shade = np.clip((inner - r) / .05, 0, 1); inside = r < inner; out[inside, :3] *= (.45 + .55 * shade[inside])[:, None]
    out[..., 3] = np.clip((.985 - r) * N / 2, 0, 1)
    g = Image.fromarray((np.clip(out, 0, 1) * 255).astype(np.uint8)); w = int(N * inner * planet + .5) if planet < 1 else int(N * inner)
    p = cut(w); at = ((N - w) // 2, (N - w) // 2)
    glow = Image.new('RGBA', g.size); g2 = Image.new('RGBA', (w, w), (236, 196, 170, 90)); g2.putalpha(p.getchannel('A').point(lambda z: z * 90 // 255)); glow.paste(g2, at); glow = glow.filter(ImageFilter.GaussianBlur(N * .016))
    m = g.getchannel('A'); g = Image.alpha_composite(g, glow); g.alpha_composite(p, at); g.putalpha(m)
    return g.resize((px, px), Image.LANCZOS)
big = logo(1024); big.save('web/icon.png') if False else big.resize((512, 512), Image.LANCZOS).save('web/icon.png', optimize=True)
big.resize((160, 160), Image.LANCZOS).save('web/logo.webp', quality=92)
sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]; pics = []
for s in sizes:
    pics.append(logo(s * 4, False, .075, .93).resize((s, s), Image.LANCZOS) if s <= 48 else logo(s * 2 if s < 256 else 512).resize((s, s), Image.LANCZOS))
pics[-1].save('plutonia.ico', sizes=[(s, s) for s in sizes], append_images=pics[:-1])
if len(sys.argv) > 2:
    big.save(sys.argv[2] + '/Plutonia logo 1024.png')
    for s, p in zip(sizes, pics): p.save(f'{sys.argv[2]}/Plutonia logo {s}.png')
