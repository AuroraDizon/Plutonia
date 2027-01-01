"""The logo with its violet heart: the same see-through heart as on Solarium's planet (tools/pluto.py there), laid where
Pluto's real heart is, off the middle, in the same purple. Run from the top folder; needs numpy, scipy and Pillow:
    python tools/heart.py [FOLDER for the big pictures]
Reads web/pluto.webp and the ring in tools/art.py; writes plutonia.ico, web/icon.png, web/logo.webp, docs/logo.png and
the Android icons."""
import os, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter
from scipy.ndimage import gaussian_filter, map_coordinates

src = Image.open('web/pluto.webp').convert('RGBA'); pic = np.asarray(src).astype(np.float32) / 255; a, N = pic[..., :3], len(pic)
R = .994                                                       # the globe's radius, in half pictures
y, x = ((np.mgrid[0:N, 0:N].astype(np.float32) + .5) / N * 2 - 1) / R
far = np.hypot(x, y); k = np.minimum(1, .9995 / np.maximum(far, 1e-6)); u, v = x * k, y * k; w = np.sqrt(np.maximum(0, 1 - u * u - v * v))

# the heart as Solarium draws it, flat, on a globe turned to face it
q = np.linspace(0, 2 * np.pi, 400); hx, hy = 16 * np.sin(q) ** 3, -(13 * np.cos(q) - 5 * np.cos(2 * q) - 2 * np.cos(3 * q) - np.cos(4 * q))
m = Image.new('L', (N, N)); ImageDraw.Draw(m).polygon([(N / 2 + X * N * .0192, N / 2 + (Y - 1.6) * N * .0190) for X, Y in zip(hx, hy)], fill=255)
wide = gaussian_filter(np.asarray(m).astype(np.float32) / 255, N * .016)
rng, rough = np.random.default_rng(1930), 0
for cells, much in ((30, .12), (110, .30), (300, .26)):
    rough = rough + much * (np.asarray(Image.fromarray(rng.random((cells, cells), np.float32)).resize((N, N), Image.BICUBIC)) - .5)
flat = np.clip((wide + rough - .5) / .34 + .5, 0, 1) * np.clip(wide * 6, 0, 1)

def look(cx, cy, turn):                                        # the way that faces this point of the photo
    c = np.array([cx, cy, np.sqrt(1 - cx * cx - cy * cy)]); right = np.array([c[2], 0, -c[0]]) / np.hypot(c[0], c[2]); down = np.cross(c, right)
    t = np.radians(turn); return c, right * np.cos(t) - down * np.sin(t), right * np.sin(t) + down * np.cos(t)
P = np.stack([u, v, w], -1); c, right, down = look(.385, .20, -9)
at = [(P @ d * R + 1) / 2 * N - .5 for d in (down, right)]
heart = map_coordinates(flat, at, order=1) * (P @ c > 0)

# the purple: glass over the ground, with the relief of the cratered land in the west, since the plain itself is smooth ice
def turned(cx, cy):
    c, r, d = look(cx, cy, -9); f = u[..., None] * r + v[..., None] * d + w[..., None] * c
    f += 2 * np.clip(.16 - f[..., 2], 0, None)[..., None] * np.array([0, 0, 1]); f /= np.linalg.norm(f, axis=-1, keepdims=True)
    return map_coordinates(a.mean(-1), [(f[..., i] * R + 1) / 2 * N - .5 for i in (1, 0)], order=1, mode='nearest')
def relief(l, fine, wide): return np.clip(l / np.maximum(gaussian_filter(l, N * fine), .04), .4, 1.8) * np.clip(gaussian_filter(l, N * fine) / np.maximum(gaussian_filter(l, N * wide), .04), .38, 1.22)
under = (.64 * relief(a.mean(-1), .008, .06) ** 1.7 * relief(turned(-.42, -.02), .010, .07) ** 1.9)[..., None] * np.array([1.0, .84, .71])
day = -.42 * u - .40 * v + .81 * w
light = .17 + .95 * np.clip(day + .06, 0, 1) ** .62
LIFT = 1.2                                                     # so that the purple is as bright as on Solarium's planet
glass = np.clip(under * np.array([.585, .445, .88]) * light[..., None] * LIFT, 0, 1)
rgb = a * (1 - heart[..., None]) + glass * heart[..., None]
full = Image.fromarray((np.dstack([rgb, pic[..., 3]]) * 255).round().astype('u1'))
cut = lambda size: full.resize((size, size), Image.LANCZOS)
art = open('tools/art.py').read(); exec(art[art.index('def logo('):art.index('\nbig = ')])
if __name__ == '__main__':
    core = heart > .9; print('the purple:', (rgb[core].mean(0) * 255).round())
    if '--try' in sys.argv: logo(1024).save(sys.argv[-1]); sys.exit()
    big = logo(1024); down = lambda s: big.resize((s, s), Image.LANCZOS)
    down(512).save('web/icon.png', optimize=True); down(160).save('web/logo.webp', quality=92); down(360).save('docs/logo.png', optimize=True)
    sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
    pics = [logo(s * 4, False, .075, .93).resize((s, s), Image.LANCZOS) if s <= 48 else logo(s * 2).resize((s, s), Image.LANCZOS) for s in sizes]
    pics[-1].save('plutonia.ico', sizes=[(s, s) for s in sizes], append_images=pics[:-1])
    os.system(f'"{sys.executable}" tools/icofix.py plutonia.ico')
    for d, s in (('m', 48), ('h', 72), ('xh', 96), ('xxh', 144), ('xxxh', 192)):
        folder = f'android/res/mipmap-{d}dpi/'; down(s).save(folder + 'ic_launcher.png', optimize=True)
        n = s * 9 // 4; w = round(n * .648); f = Image.new('RGBA', (n, n)); f.paste(down(w), ((n - w) // 2,) * 2); f.save(folder + 'ic_launcher_foreground.png', optimize=True)
    if len(sys.argv) > 1:
        big.save(sys.argv[1] + '/Plutonia logo 1024.png')
        for s, p in zip(sizes, pics): p.save(f'{sys.argv[1]}/Plutonia logo {s}.png')
