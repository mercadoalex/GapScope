"""Vectorize the GapScope mascot (raster -> SVG).

Steps: denoise + reduce to a flat palette (removes JPEG noise), trace with vtracer,
then drop the white background shape.
Run from the repo root:  python3 brand/vectorize_mascot.py
Needs: pip install vtracer pillow
"""
import re

import vtracer
from fontTools.pens.boundsPen import BoundsPen
from fontTools.svgLib.path import parse_path
from PIL import Image, ImageFilter

SRC = "docs/assets/mascot-raw.jpg"
OUT = "docs/assets/gapscope-mascot.svg"
TMP = "brand/preview/mascot-quantized.png"
# Fixed palette measured from the artwork. Median-cut merged the small teal
# areas into a muddy green, so every pixel is snapped to these colours instead.
PALETTE = [
    (255, 255, 255),  # white (background, lens highlights)
    (13, 33, 57),     # navy outline
    (244, 184, 0),    # gold
    (212, 163, 34),   # gold shadow
    (245, 208, 117),  # tan (muzzle)
    (251, 222, 138),  # pale gold (wings)
    (0, 209, 193),    # teal
]

img = Image.open(SRC).convert("RGB").filter(ImageFilter.MedianFilter(5))
pal = Image.new("P", (1, 1))
flat = [c for rgb in PALETTE for c in rgb]
pal.putpalette(flat + flat[-3:] * (256 - len(PALETTE)))
q = img.quantize(palette=pal, dither=Image.Dither.NONE)
q.convert("RGB").save(TMP)

cfg = vtracer.Config.poster()
cfg.hierarchical = "stacked"
cfg.mode = "spline"
cfg.filter_speckle = 24
cfg.color_precision = 8
cfg.layer_difference = 8
cfg.corner_threshold = 60
cfg.length_threshold = 5.0
cfg.splice_threshold = 45
cfg.path_precision = 2
cfg.convert_file(TMP, OUT)

# Make the background transparent: drop LARGE near-white shapes (page background,
# hexagon interior). Small white shapes are kept: they are holes, e.g. the inside
# of the "missing dot" ring, and removing them would fill it in.
svg = open(OUT).read()
W = int(re.search(r'width="(\d+)"', svg).group(1))
H = int(re.search(r'height="(\d+)"', svg).group(1))


def is_bg(m):
    tag = m.group(0)
    fill = re.search(r'fill="#([0-9a-fA-F]{6})"', tag)
    if not fill:
        return False
    r, g, b = (int(fill.group(1)[i:i + 2], 16) for i in (0, 2, 4))
    if not (r > 235 and g > 235 and b > 235):
        return False
    bp = BoundsPen(None)  # paths use relative commands, so parse them properly
    parse_path(re.search(r'\bd="([^"]*)"', tag).group(1), bp)
    x0, y0, x1, y1 = bp.bounds
    return (x1 - x0) * (y1 - y0) > 0.05 * W * H


svg, n = re.subn(r"<path\b[^>]*/>", lambda m: "" if is_bg(m) else m.group(0), svg)
# Scalable, cropped to the artwork (hexagon + trace) instead of the 2048px canvas.
svg = svg.replace(f'width="{W}" height="{H}"', 'viewBox="300 210 1650 1650" width="1650" height="1650"', 1)
open(OUT, "w").write(svg)
print(OUT, "paths kept:", len(re.findall(r"<path\b", svg)), "bytes:", len(svg))

# Dark-theme variant: the navy outlines vanish on dark pages, so put a light
# hexagon behind the artwork. Its geometry comes from the traced navy ring
# (the navy path with the largest bounding box).
ring = None
for m in re.finditer(r"<path\b[^>]*/>", svg):
    tag = m.group(0)
    fill = re.search(r'fill="#([0-9a-fA-F]{6})"', tag)
    if not fill:
        continue
    rgb = [int(fill.group(1)[i:i + 2], 16) for i in (0, 2, 4)]
    if sum(abs(a - b) for a, b in zip(rgb, (13, 33, 57))) > 8:  # near the navy outline colour
        continue
    bp = BoundsPen(None)
    parse_path(re.search(r'\bd="([^"]*)"', tag).group(1), bp)
    b = bp.bounds
    t = re.search(r'translate\(([-\d.]+),([-\d.]+)\)', tag)
    dx, dy = (float(t.group(1)), float(t.group(2))) if t else (0.0, 0.0)
    b = (b[0] + dx, b[1] + dy, b[2] + dx, b[3] + dy)
    if ring is None or (b[2] - b[0]) * (b[3] - b[1]) > (ring[2] - ring[0]) * (ring[3] - ring[1]):
        ring = b
x0, y0, x1, y1 = ring
p = 45  # inset: the fill (plus its 20px stroke) stays under the ~45px navy ring, no spikes at the corners
X0, X1, Y0, Y1 = x0 + p, x1 - p, y0 + p, y1 - p
cx, Hh = (X0 + X1) / 2, Y1 - Y0
pts = [(cx, Y0), (X1, Y0 + .25 * Hh), (X1, Y0 + .75 * Hh), (cx, Y1), (X0, Y0 + .75 * Hh), (X0, Y0 + .25 * Hh)]
poly = ('<polygon fill="#F5F8FB" stroke="#F5F8FB" stroke-width="40" stroke-linejoin="round" points="'
        + " ".join(f"{x:.0f},{y:.0f}" for x, y in pts) + '"/>\n')
dark = re.sub(r"(<svg\b[^>]*>\n)", lambda m: m.group(1) + poly, svg, count=1)
DARK = OUT.replace(".svg", "-dark.svg")
open(DARK, "w").write(dark)
print(DARK, "ring bbox:", [round(v) for v in ring])
