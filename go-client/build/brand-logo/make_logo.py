"""Geometry of the GGDesk brand mark: two interlocked G's on a rounded blue tile.

The back G is mirrored so its crossbar faces outward; with both letters facing the same way the front G
would cover exactly the part that makes the back one read as a G. Everything is drawn as strokes in a
1000x1000 box and rasterised by Edge headless (render_sheet), so the app icon, the .ico and the inline
SVG in the UI all come from the same numbers. final_assets.py builds the shipped files from here.

    python make_logo.py design <out_dir>       compare the current parameters at several sizes
"""
import math
import os
import subprocess
import sys

EDGE = r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"

P = dict(
    R=340,          # ring radius (stroke centre line), 1000-unit box
    W=160,          # stroke width
    UPPER=-58,      # degrees: where the upper arm of the C ends (aperture)
    LOWER=52,       # degrees: where the lower arc hands over to the stem
    BAR=40,         # bar starts this far right of the letter centre
    D=360,          # distance between the two letter centres (overlap = 2R - D)
    SCALE=0.74,     # mark scale inside the tile
    GAP=24,         # knockout outline around the front letter
    BACK_OPACITY=0.6,
    BACK_BAR=40,    # bar start of the back letter (None = plain ring)
    MIRROR=True,    # back letter mirrored: its bar faces outward and stays readable
    TILE_MARGIN=62,
    TILE_RADIUS=196,
)


def letter_path(cx, cy, p, bar):
    """One joined path: upper terminal -> around the left side -> stem up -> bar in.
    A single path keeps the arc/stem corner filled; splitting it leaves a notch at the joint."""
    R, upper, lower = p["R"], p["UPPER"], p["LOWER"]
    ux, uy = cx + R * math.cos(math.radians(upper)), cy + R * math.sin(math.radians(upper))
    lx, ly = cx + R * math.cos(math.radians(lower)), cy + R * math.sin(math.radians(lower))
    d = f"M {ux:.2f} {uy:.2f} A {R} {R} 0 1 0 {lx:.2f} {ly:.2f}"
    if bar is None:
        return d
    return d + f" L {lx:.2f} {cy:.2f} L {cx + bar:.2f} {cy:.2f}"


def stroked(d, color, width, opacity="1"):
    return (f'<path d="{d}" fill="none" stroke="{color}" stroke-opacity="{opacity}" '
            f'stroke-width="{width}" stroke-linejoin="round" stroke-linecap="round"/>')


def monogram(p, gap_color):
    """Two G's on a common axis: the left one sits behind (translucent), the right one in front
    with a knockout outline, so both stay readable where they overlap."""
    W, D, cy = p["W"], p["D"], 500
    back_cx, front_cx = 500 - D / 2, 500 + D / 2
    back = letter_path(back_cx, cy, p, p["BACK_BAR"])
    front = letter_path(front_cx, cy, p, p["BAR"])
    if p.get("MIRROR"):
        # The back letter is flipped so its bar faces outward (away from the front letter) and stays readable.
        back_draw = f'<g transform="translate({2 * back_cx} 0) scale(-1 1)">{stroked(back, "#ffffff", W, p["BACK_OPACITY"])}</g>'
    else:
        back_draw = stroked(back, "#ffffff", W, p["BACK_OPACITY"])
    back_draw = "" if p.get("NO_BACK") else back_draw
    return (f'<g transform="translate(500 {cy}) scale({p["SCALE"]}) translate(-500 {-cy})">'
            f'{back_draw}'
            f'{stroked(front, gap_color, W + 2 * p["GAP"])}'
            f'{stroked(front, "#ffffff", W)}</g>')


def tile_svg(p):
    margin = p["TILE_MARGIN"]
    side = 1000 - 2 * margin
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="1000" height="1000" viewBox="0 0 1000 1000">'
            '<defs>'
            '<linearGradient id="tile" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#74adff"/><stop offset="1" stop-color="#1a73e8"/></linearGradient>'
            '<linearGradient id="sheen" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffffff" stop-opacity="0.30"/><stop offset="0.7" stop-color="#ffffff" stop-opacity="0"/></linearGradient>'
            '</defs>'
            f'<g transform="translate({margin} {margin})">'
            f'<rect x="0" y="0" width="{side}" height="{side}" rx="{p["TILE_RADIUS"]}" fill="url(#tile)"/>'
            f'<rect x="0" y="0" width="{side}" height="{side}" rx="{p["TILE_RADIUS"]}" fill="url(#sheen)"/>'
            '</g>'
            f'{monogram(p, gap_color="#2f86ec")}</svg>')


def render_sheet(cells, out_png, sheet_w, sheet_h, background="transparent"):
    """cells: list of (svg_text, size, x, y). One Edge run screenshots the whole sheet."""
    os.makedirs(os.path.dirname(out_png), exist_ok=True)
    html = out_png + ".html"
    q = chr(34)
    body = "".join(f'<div style="position:absolute;left:{x}px;top:{y}px;width:{size}px;height:{size}px">'
                   f'{svg.replace(q + "1000" + q + " height=" + q + "1000" + q, q + str(size) + q + " height=" + q + str(size) + q, 1)}'
                   '</div>' for svg, size, x, y in cells)
    with open(html, "w", encoding="utf-8") as handle:
        handle.write(f'<!doctype html><html><head><style>html,body{{margin:0;background:{background};overflow:hidden}}'
                     'svg{display:block;width:100%;height:100%}</style></head><body>' + body + '</body></html>')
    profile = os.path.join(os.path.dirname(out_png), "edge-profile")
    subprocess.run([EDGE, "--headless=new", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
                    f"--screenshot={out_png}", f"--window-size={sheet_w},{sheet_h}", "--default-background-color=00000000",
                    "--user-data-dir=" + profile, "file:///" + html.replace("\\", "/")],
                   check=False, capture_output=True, timeout=240)
    return out_png


def variant(**overrides):
    merged = dict(P)
    merged.update(overrides)
    return merged


def design(out_dir, variants):
    cells = []
    small = (128, 64, 48, 32, 24, 16)
    for index, (_, p) in enumerate(variants):
        svg, x0 = tile_svg(p), 24 + index * 372
        cells.append((svg, 300, x0, 20))
        x = x0
        for size in small:
            cells.append((svg, size, x, 340 + (128 - size) // 2))
            x += size + 16
    render_sheet(cells, os.path.join(out_dir, "design.png"), 24 + 372 * len(variants), 484, background="#8a94a6")
    print(" | ".join(name for name, _ in variants))


def assets(out_dir, p):
    svg = tile_svg(p)
    sizes = [(1024, 0, 0), (512, 0, 1032), (256, 1032, 1032), (128, 1296, 1032), (64, 1440, 1032),
             (48, 1520, 1032), (32, 1584, 1032), (24, 1632, 1032), (16, 1672, 1032)]
    sheet = os.path.join(out_dir, "assets-sheet.png")
    render_sheet([(svg, s, x, y) for s, x, y in sizes], sheet, 1700, 2050)
    from PIL import Image
    image = Image.open(sheet).convert("RGBA")
    for s, x, y in sizes:
        image.crop((x, y, x + s, y + s)).save(os.path.join(out_dir, f"appicon-{s}.png"))
    with open(os.path.join(out_dir, "appicon.svg"), "w", encoding="utf-8") as handle:
        handle.write(svg)
    # preview of the small sizes on a neutral background, zoomed
    preview = Image.new("RGB", (1500, 330), (138, 148, 166))
    ox = 10
    for s in (256, 128, 64, 48, 32, 24, 16):
        tile = image.crop(dict((a, a) for a in ()) and (0, 0, 0, 0)) if False else None
        x, y = dict((a, (b, c)) for a, b, c in sizes)[s]
        crop = image.crop((x, y, x + s, y + s))
        zoom = max(1, 256 // s)
        big = crop.resize((s * zoom, s * zoom), Image.NEAREST)
        preview.paste(big, (ox, 10), big)
        ox += s * zoom + 16
    preview.save(os.path.join(out_dir, "small-preview.png"))
    print("ok")


def smalltune(out_dir):
    cands = [
        ("A default", variant()),
        ("B single G", variant(NO_BACK=True, SCALE=0.66)),
        ("C full big", variant(SCALE=0.84, GAP=14, W=176, D=330)),
        ("D ring big", variant(BACK_BAR=None, SCALE=0.84, GAP=14, W=176, D=356)),
    ]
    cells = []
    zoom = {32: 5, 24: 6, 16: 8}
    # HTML shows each candidate at 32/24/16; zoom is applied by CSS transform-free upscaling through image-rendering? No:
    # render real pixels, then upscale with PIL for inspection.
    for i, (_, p) in enumerate(cands):
        svg = tile_svg(p)
        x = 20 + i * 160
        for j, size in enumerate((32, 24, 16)):
            cells.append((svg, size, x, 20 + j * 40))
    render_sheet(cells, os.path.join(out_dir, "smalltune.png"), 20 + 160 * len(cands), 150, background="#8a94a6")
    from PIL import Image
    im = Image.open(os.path.join(out_dir, "smalltune.png")).convert("RGB")
    sheet = Image.new("RGB", (len(cands) * 330, 3 * 200), (138, 148, 166))
    for i in range(len(cands)):
        for j, size in enumerate((32, 24, 16)):
            x, y = 20 + i * 160, 20 + j * 40
            crop = im.crop((x, y, x + size, y + size)).resize((size * zoom[size], size * zoom[size]), Image.NEAREST)
            sheet.paste(crop, (i * 330 + 10, j * 200 + 10))
    sheet.save(os.path.join(out_dir, "smalltune-zoom.png"))
    print(" | ".join(name for name, _ in cands))


if __name__ == "__main__":
    if len(sys.argv) > 1 and sys.argv[1] == "design":
        design(sys.argv[2], [("current", variant())])
    else:
        print(__doc__)
