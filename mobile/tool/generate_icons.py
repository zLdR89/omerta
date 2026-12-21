#!/usr/bin/env python3
"""Renders the Omerta launcher icons for Android and iOS from the brand mark
geometry (docs/brand/*.svg) with Pillow. Run from mobile/: python3 tool/generate_icons.py
"""
import json
import math
import os

from PIL import Image, ImageDraw

BG = (11, 14, 25, 255)        # #0B0E19
RING = (229, 227, 237, 255)   # #E5E3ED
BRASS = (212, 174, 97, 255)   # #D4AE61
MONO = (255, 255, 255, 255)
SS = 4  # supersampling

# Brand mark paths from docs/brand/mark-dark.svg (viewBox 512).
MARK = [
    (RING, [("M", 408.4, 168.0), ("A", 176, 1, 1, 344.0, 103.6), ("L", 318.0, 148.6), ("A", 124, 1, 0, 363.4, 194.0)]),
    (BRASS, [("M", 173.3, 286.1), ("A", 88, 1, 1, 225.9, 338.7), ("L", 241.6, 295.5), ("A", 42, 1, 0, 216.5, 270.4)]),
]


def arc_points(x1, y1, r, large, sweep, x2, y2, steps=180):
    # SVG endpoint parameterisation -> centre parameterisation (rx = ry = r, no rotation).
    dx, dy = (x1 - x2) / 2, (y1 - y2) / 2
    d2 = dx * dx + dy * dy
    r = max(r, math.sqrt(d2))
    sign = -1 if large == sweep else 1
    coef = sign * math.sqrt(max(0.0, (r * r - d2) / d2))
    cx = coef * dy + (x1 + x2) / 2
    cy = coef * -dx + (y1 + y2) / 2
    a1 = math.atan2(y1 - cy, x1 - cx)
    a2 = math.atan2(y2 - cy, x2 - cx)
    delta = a2 - a1
    if sweep and delta < 0:
        delta += 2 * math.pi
    if not sweep and delta > 0:
        delta -= 2 * math.pi
    return [(cx + r * math.cos(a1 + delta * i / steps), cy + r * math.sin(a1 + delta * i / steps)) for i in range(1, steps + 1)]


def polygon(cmds):
    pts = []
    cur = None
    for c in cmds:
        if c[0] in ("M", "L"):
            cur = (c[1], c[2]); pts.append(cur)
        else:
            _, r, large, sweep, x, y = c
            pts += arc_points(cur[0], cur[1], r, large, sweep, x, y)
            cur = (x, y)
    return pts


def render(size, *, background=True, scale=1.0, mono=False, radius=0):
    big = size * SS
    img = Image.new("RGBA", (big, big), BG if background and not radius else (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    if background and radius:
        draw.rounded_rectangle([0, 0, big - 1, big - 1], radius=radius * SS, fill=BG)
    k = big / 512 * scale
    off = big * (1 - scale) / 2
    for color, cmds in MARK:
        pts = [(off + x * k, off + y * k) for x, y in polygon(cmds)]
        draw.polygon(pts, fill=MONO if mono else color)
    return img.resize((size, size), Image.LANCZOS)


def main():
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    # iOS: full-bleed square, the system applies the mask.
    ios_dir = os.path.join(root, "ios/Runner/Assets.xcassets/AppIcon.appiconset")
    contents = json.load(open(os.path.join(ios_dir, "Contents.json")))
    for entry in contents["images"]:
        base = float(entry["size"].split("x")[0])
        px = int(round(base * int(entry["scale"][0])))
        render(px, scale=0.86).convert("RGB").save(os.path.join(ios_dir, entry["filename"]))
    # Android adaptive icon (108 dp canvas, 66 dp safe zone) + legacy fallback.
    res = os.path.join(root, "android/app/src/main/res")
    for density, mult in {"mdpi": 1, "hdpi": 1.5, "xhdpi": 2, "xxhdpi": 3, "xxxhdpi": 4}.items():
        d = os.path.join(res, f"mipmap-{density}")
        os.makedirs(d, exist_ok=True)
        render(int(48 * mult), radius=int(48 * mult * 0.22)).save(os.path.join(d, "ic_launcher.png"))
        fg = int(108 * mult)
        render(fg, background=False, scale=0.6).save(os.path.join(d, "ic_launcher_foreground.png"))
        render(fg, background=False, scale=0.6, mono=True).save(os.path.join(d, "ic_launcher_monochrome.png"))
    anydpi = os.path.join(res, "mipmap-anydpi-v26")
    os.makedirs(anydpi, exist_ok=True)
    with open(os.path.join(anydpi, "ic_launcher.xml"), "w") as f:
        f.write(
            '<?xml version="1.0" encoding="utf-8"?>\n'
            '<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">\n'
            '    <background android:drawable="@color/ic_launcher_background" />\n'
            '    <foreground android:drawable="@mipmap/ic_launcher_foreground" />\n'
            '    <monochrome android:drawable="@mipmap/ic_launcher_monochrome" />\n'
            "</adaptive-icon>\n"
        )
    os.makedirs(os.path.join(res, "values"), exist_ok=True)
    with open(os.path.join(res, "values/ic_launcher_background.xml"), "w") as f:
        f.write('<?xml version="1.0" encoding="utf-8"?>\n<resources>\n    <color name="ic_launcher_background">#0B0E19</color>\n</resources>\n')
    # iOS launch screen image (transparent mark centred on #0B0E19 storyboard background).
    launch_ios = os.path.join(root, "ios/Runner/Assets.xcassets/LaunchImage.imageset")
    for fname, px in [("LaunchImage.png", 96), ("LaunchImage@2x.png", 192), ("LaunchImage@3x.png", 288)]:
        render(px, background=False, scale=0.92).save(os.path.join(launch_ios, fname))
    # Android launch splash mark (centred on @color/ic_launcher_background).
    for density, mult in {"mdpi": 1, "hdpi": 1.5, "xhdpi": 2, "xxhdpi": 3, "xxxhdpi": 4}.items():
        d = os.path.join(res, f"drawable-{density}")
        os.makedirs(d, exist_ok=True)
        render(int(96 * mult), background=False, scale=0.92).save(os.path.join(d, "launch_mark.png"))
    # Web / iOS PWA icons.
    web_dir = os.path.join(root, "web")
    web_icons = os.path.join(web_dir, "icons")
    os.makedirs(web_icons, exist_ok=True)
    render(32, radius=6).save(os.path.join(web_dir, "favicon.png"))
    render(180, scale=0.86).convert("RGB").save(os.path.join(web_icons, "apple-touch-icon-180.png"))
    render(192, scale=0.86).save(os.path.join(web_icons, "Icon-192.png"))
    render(512, scale=0.86).save(os.path.join(web_icons, "Icon-512.png"))
    render(192, scale=0.68).save(os.path.join(web_icons, "Icon-maskable-192.png"))
    render(512, scale=0.68).save(os.path.join(web_icons, "Icon-maskable-512.png"))
    print("icons written")


if __name__ == "__main__":
    main()
