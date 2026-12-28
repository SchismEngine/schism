"""Marks the website's pictures as AI-generated, in their own metadata.

  python3 scripts/label.py        (needs webpmux and ffmpeg)

Run it after exporting a picture; converting one drops its labels. The pixels
are not touched, and running it twice is harmless.
"""
import os, pathlib, struct, subprocess, tempfile

IMG = pathlib.Path(__file__).parent.parent / "site/img"
CREDIT = "AI-generated with Higgsfield"
GAME = "The Third Bourbon. Backdrops " + CREDIT


def xmp(kind, credit):
    return f"""<?xpacket begin="\ufeff" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
<rdf:Description rdf:about="" xmlns:photoshop="http://ns.adobe.com/photoshop/1.0/" xmlns:Iptc4xmpExt="http://iptc.org/std/Iptc4xmpExt/2008-02-29/"
 photoshop:Credit="{credit}"
 Iptc4xmpExt:DigitalSourceType="http://cv.iptc.org/newscodes/digitalsourcetype/{kind}"/>
</rdf:RDF></x:xmpmeta>
<?xpacket end="w"?>""".encode()


def label_jpeg(data, packet):
    head = b"http://ns.adobe.com/xap/1.0/\0"
    out, at = data[:2], 2
    keep = b""
    while data[at + 1] != 0xDA:  # up to the picture itself
        n = 2 + struct.unpack(">H", data[at + 2:at + 4])[0]
        if data[at + 4:at + 4 + len(head)] != head:
            keep += data[at:at + n]
        at += n
    # JFIF, when present, must stay first
    first = 2 + struct.unpack(">H", keep[2:4])[0] if keep[1] == 0xE0 else 0
    app1 = b"\xff\xe1" + struct.pack(">H", 2 + len(head) + len(packet)) + head + packet
    return out + keep[:first] + app1 + keep[first:] + data[at:]


with tempfile.TemporaryDirectory() as tmp:
    for f in sorted(IMG.iterdir()):
        game = f.stem == "bourbon-play"
        packet = xmp("compositeWithTrainedAlgorithmicMedia", GAME) if game else xmp("trainedAlgorithmicMedia", CREDIT)
        out = os.path.join(tmp, f.name)
        if f.suffix == ".webp":
            side = os.path.join(tmp, "xmp")
            pathlib.Path(side).write_bytes(packet)
            subprocess.run(["webpmux", "-set", "xmp", side, f, "-o", out], check=True, capture_output=True)
        elif f.suffix == ".jpg":
            pathlib.Path(out).write_bytes(label_jpeg(f.read_bytes(), packet))
        elif f.suffix == ".mp4":
            subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", f, "-c", "copy", "-movflags", "+faststart",
                            "-metadata", "comment=" + GAME, out], check=True)
        else:
            continue
        f.write_bytes(pathlib.Path(out).read_bytes())
        print("labeled", f.name)
