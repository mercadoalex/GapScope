"""Generate the GapScope wordmark SVGs with text outlined to paths.

Font: Space Grotesk (SIL OFL 1.1), downloaded to brand/fonts/ (gitignored).
Run from the repo root:  python3 brand/build_wordmark.py
"""
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.boundsPen import BoundsPen

SRC = "brand/fonts/SpaceGrotesk-VF.ttf"
OUT = "docs/assets"


def inst(w):
    return instancer.instantiateVariableFont(TTFont(SRC), {"wght": w})


BOLD, REG, MED = inst(700), inst(400), inst(500)


def glyph_run(font, text, x, base, size, track=0.0):
    """Outline `text` starting at x on baseline `base`. Returns (glyphs, end_x)."""
    gs, cmap, hmtx = font.getGlyphSet(), font.getBestCmap(), font["hmtx"]
    s = size / font["head"].unitsPerEm
    out = []
    for ch in text:
        g = cmap[ord(ch)]
        adv = hmtx[g][0] * s
        t = (s, 0, 0, -s, x, base)
        pen, bp = SVGPathPen(gs), BoundsPen(gs)
        gs[g].draw(TransformPen(pen, t))
        gs[g].draw(TransformPen(bp, t))
        out.append((pen.getCommands(), ch, adv, bp.bounds))
        x += adv + track * size
    return out, x


def build(path, ink, tag, dot="#00D1C1"):
    size, pad = 220.0, 24.0
    x0, base = pad, pad + size * 0.75

    gap, x = glyph_run(BOLD, "Gap", x0, base, size, track=-0.01)
    x += size * 0.012
    scope, xe = glyph_run(REG, "Scope", x, base, size, track=-0.012)
    width = xe - x0 + 0.012 * size

    paths, dots = [d for d, *_ in gap], []
    for d, ch, _, b in scope:
        paths.append(d)
        if ch == "o":  # reticle: keep the ring, add a centre dot
            cx, cy = (b[0] + b[2]) / 2, (b[1] + b[3]) / 2
            r = (b[2] - b[0]) * 0.17
            dots.append(f'<circle cx="{cx:.1f}" cy="{cy:.1f}" r="{r:.1f}" fill="{dot}"/>')

    # tagline, tracked out to match the wordmark width exactly
    text = "THE GAP BETWEEN YOUR GPU AND YOUR CODE"
    tsize = size * 0.15
    nat, _ = glyph_run(MED, text, 0, 0, tsize)
    natural_w = sum(a for _, _, a, _ in nat)
    track = (width - natural_w) / (len(text) - 1) / tsize
    tag_base = base + size * 0.40
    tagr, _ = glyph_run(MED, text, x0, tag_base, tsize, track=track)

    W, H = x0 + width + pad, tag_base + pad
    svg = f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W:.0f} {H:.0f}" width="{W:.0f}" height="{H:.0f}" role="img" aria-label="GapScope">
  <title>GapScope</title>
  <path fill="{ink}" d="{' '.join(paths)}"/>
  {chr(10).join('  ' + e for e in dots)}
  <path fill="{tag}" d="{' '.join(d for d, *_ in tagr)}"/>
</svg>
'''
    open(path, "w").write(svg)
    print(path, f"{W:.0f}x{H:.0f}", "tagline tracking (em):", round(track, 3))


build(f"{OUT}/gapscope-wordmark.svg", "#0B1F3A", "#5B6B7F")
build(f"{OUT}/gapscope-wordmark-dark.svg", "#F5F8FB", "#9FB0C3")
