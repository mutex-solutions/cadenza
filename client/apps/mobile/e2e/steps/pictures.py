#!/usr/bin/env python3
"""For swipe-pictures.yaml: a row of six plain pictures, and which of them the phone shows.

pictures.py make <folder>     the pictures and data.json, what fills the template design-review
pictures.py check <n> <file>  is picture n in front in what `adb exec-out screencap` wrote, with the next one beside it?

A labelled row that scrolls is one thing to Android's accessibility, so Maestro can't see the pictures in it."""
import json
import struct
import sys
import zlib
from pathlib import Path

COLORS = [(220, 20, 60), (65, 105, 225), (46, 139, 87), (255, 140, 0), (128, 0, 128), (0, 128, 128)]
WIDTH, HEIGHT = 600, 400


def png(color):
    """One colour all over, as a PNG."""
    chunk = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = (b"\0" + bytes(color) * WIDTH) * HEIGHT
    head = struct.pack(">IIBBBBB", WIDTH, HEIGHT, 8, 2, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", head) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")


def make(folder):
    folder.mkdir(parents=True, exist_ok=True)
    shown = []
    for n, color in enumerate(COLORS, 1):
        file = folder / f"picture-{n}.png"
        file.write_bytes(png(color))
        shown.append({"file": str(file), "caption": f"Picture {n}"})
    text = "\n\n".join(f"Paragraph {n}. " + "Words to scroll past on a phone. " * 8 for n in range(12))
    (folder / "data.json").write_text(json.dumps({"mockups": shown, "reasoning": text}))



def on_screen(shot, part):
    """The numbers of the pictures somewhere down the screen, at a part of its width."""
    width, height = struct.unpack("<II", shot[:8])
    pixels = shot[len(shot) - width * height * 4 :]
    seen = set()
    for y in range(0, height, 8):
        at = (y * width + int(width * part)) * 4
        seen.update(n for n, color in enumerate(COLORS, 1) if all(abs(a - b) < 16 for a, b in zip(color, pixels[at : at + 3])))
    return seen


def check(n, shot):
    front, beside = on_screen(shot, 0.2), on_screen(shot, 0.93)
    if front != {n} or beside != {n + 1}:
        sys.exit(f"expected picture {n} in front and {n + 1} beside it, the phone shows {sorted(front)} and {sorted(beside)}")
    print(f"picture {n} is in front")


if sys.argv[1] == "make":
    make(Path(sys.argv[2]))
else:
    check(int(sys.argv[2]), Path(sys.argv[3]).read_bytes())
