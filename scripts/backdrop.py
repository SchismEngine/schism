"""Turns a picture into a 320x200 backdrop: 256 BGRX colors, then one byte per pixel.

  python3 scripts/backdrop.py picture.png WxH+X+Y out.raw     (needs ImageMagick)
"""
import subprocess, sys

src, crop, out = sys.argv[1:]
ppm = subprocess.run(
    ["magick", src, "-crop", crop, "+repage", "-filter", "Box", "-resize", "320x200!",
     "-modulate", "100,115", "-dither", "None", "-colors", "255", "-depth", "8", "rgb:-"],
    check=True, capture_output=True).stdout
px = [ppm[i:i + 3] for i in range(0, len(ppm), 3)]
pal = sorted(set(px))
assert len(px) == 64000 and len(pal) <= 256
index = {c: i for i, c in enumerate(pal)}
with open(out, "wb") as f:
    f.write(b"".join(bytes((c[2], c[1], c[0], 0)) for c in pal).ljust(1024, b"\0"))
    f.write(bytes(index[c] for c in px))
