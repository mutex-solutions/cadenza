#!/usr/bin/env python3
"""For swipe-pictures.yaml: a row of six plain pictures, and which of them the phone shows.

pictures.py make <folder>     the pictures and data.json, what fills the template design-review
pictures.py swipe             picture 1 is in front: does each of three quick, slanted swipes go one picture on?

A labelled row that scrolls is one thing to Android's accessibility, so Maestro can't see the pictures in it.

`input swipe` leaves out the moves of the time in which the app stands still, as on a slow CI machine. The page then sees
a short way and a finger that rests at its end, and goes back to the picture it was on. A finger on a touchscreen loses
nothing that way: Android keeps its moves. So a swipe that went nowhere counts as lost only when its touches came evenly,
which Android's own list of the last touches says; one with a gap in it is done again. Three have to go on in any case.
scripts/pictures_test.py tests the rule, without a phone."""
import json
import os
import re
import struct
import subprocess
import sys
import time
import zlib
from pathlib import Path

COLORS = [(220, 20, 60), (65, 105, 225), (46, 139, 87), (255, 140, 0), (128, 0, 128), (0, 128, 128)]
WIDTH, HEIGHT = 600, 400
SWIPES = 3
# Measured: none lost with gaps up to 115 ms, many from 163 ms on. Without modules/cadenza-sideways, which such a swipe
# needs, all are lost and their gaps are below 100 ms.
STALL_MS = 120
STALLS = 5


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
    """The pictures somewhere down the screen, at a part of its width: each one's number and where it starts."""
    width, height = struct.unpack("<II", shot[:8])
    pixels = shot[len(shot) - width * height * 4 :]
    seen = {}
    for y in range(0, height, 8):
        at = (y * width + int(width * part)) * 4
        for n, color in enumerate(COLORS, 1):
            if all(abs(a - b) < 16 for a, b in zip(color, pixels[at : at + 3])):
                seen.setdefault(n, y)
    return seen


def front(shot):
    """The number of the picture in front, with the next one beside it, and where it starts; None while the row moves."""
    first, beside = on_screen(shot, 0.2), on_screen(shot, 0.93)
    if len(first) != 1 or list(beside) != [n + 1 for n in first]:
        return None
    return next(iter(first.items()))


def longest_gap(dump):
    """The longest time in ms between two touches of the last swipe, in what `dumpsys input` wrote. It keeps ten touches:
    enough, as only a gap near the end loses a swipe. None when it lists no swipe."""
    recent = re.search(r"RecentQueue:.*?(?=PendingEvent|\Z)", dump, re.S)
    touches = re.findall(r"MotionEvent\(.*?eventTime=(\d+).*?action=(\w+)", recent[0]) if recent else []
    downs = [i for i, (_, action) in enumerate(touches) if action == "DOWN"]
    times = [int(at) / 1e6 for at, _ in touches[downs[-1] if downs else 0 :]]
    return max((b - a for a, b in zip(times, times[1:])), default=None)


class Phone:
    """The emulator adb talks to."""

    def adb(self, *args):
        return subprocess.run([os.environ.get("ADB", "adb"), *args], check=True, stdout=subprocess.PIPE).stdout

    def shot(self):
        return self.adb("exec-out", "screencap")

    def swipe(self, x1, y1, x2, y2):
        return self.adb("shell", f"input swipe {x1} {y1} {x2} {y2} 150 && dumpsys input").decode(errors="replace")

    def pause(self):
        time.sleep(0.5)


def settled(phone, want, when):
    """What is in front once three looks in a row are the same, or two that show what is wanted."""
    last, same = None, 0
    for _ in range(20):
        now = front(phone.shot())
        same = same + 1 if now == last else 1
        last = now
        if now and same >= (2 if now[0] == want else 3):
            return now
        phone.pause()
    sys.exit(f"{when}, no picture is at rest in front with the next one beside it")


def swipe_on(phone):
    n, top = settled(phone, 1, "before the first swipe")
    if n != 1:
        sys.exit(f"expected picture 1 in front, the phone shows {n}")
    # Mostly sideways, about 30 degrees. Nearly a picture long, but not longer: the finger alone would then go two on.
    width, height = struct.unpack("<II", phone.shot()[:8])
    way = [round(width * 0.88), round(height * 0.5), round(width * 0.13), round(height * 0.31)]
    stalls = 0
    while n <= SWIPES:
        gap = longest_gap(phone.swipe(*way))
        now, at = settled(phone, n + 1, f"after the swipe from picture {n}")
        if at != top:
            sys.exit(f"the page moved with the swipe from picture {n}: the row starts at {at}, before at {top}")
        if now == n + 1:
            n = now
            print(f"picture {n} is in front")
            continue
        if now != n:
            sys.exit(f"one swipe went from picture {n} to {now}")
        if gap is None or gap < STALL_MS:
            sys.exit(f"the swipe from picture {n} was lost: its touches came evenly, at most {gap} ms apart")
        stalls += 1
        print(f"the machine stood still for {gap:.0f} ms in the swipe from picture {n}: once more")
        if stalls > STALLS:
            sys.exit(f"the machine stood still in {stalls} swipes: too slow to say whether swipes work")


if __name__ == "__main__":
    if sys.argv[1:] == ["swipe"]:
        swipe_on(Phone())
    elif len(sys.argv) == 3 and sys.argv[1] == "make":
        make(Path(sys.argv[2]))
    else:
        sys.exit(__doc__)
