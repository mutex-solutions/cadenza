"""Tests the swipe check of client/apps/mobile/e2e/steps/pictures.py with a stand-in phone: no emulator, no wait.

python3 -m unittest scripts/pictures_test.py"""
import contextlib
import importlib.util
import io
import struct
import unittest
from pathlib import Path

steps = Path(__file__).resolve().parent.parent / "client/apps/mobile/e2e/steps/pictures.py"
spec = importlib.util.spec_from_file_location("pictures", steps)
pictures = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pictures)

EVEN = [0, 7, 24, 41, 57, 74, 91, 108, 124, 141, 157]
STALLED = [0, 5, 22, 38, 361]


def dump(times):
    """What `dumpsys input` lists of a swipe with touches at these times: the last ten."""
    actions = ["DOWN"] + ["MOVE"] * (len(times) - 2) + ["UP"]
    lines = [
        f"    MotionEvent(deviceId=-1, eventTime={(5000 + at) * 1000000}, source=TOUCHSCREEN, displayId=0, action={action}, "
        f"actionButton=0x00000000, pointers=[0: (950.0, 1200.0)]), policyFlags=0x6b000000, age=9ms"
        for at, action in zip(times, actions)
    ]
    return "\n".join(["  RecentQueue: length=10", *lines[-10:], "  PendingEvent: <none>", "  InboundQueue: <empty>"])


class Phone:
    """Shows picture 1; each swipe goes `on` pictures on with touches at `times`, and moves the page by `page`."""

    def __init__(self, *swipes):
        self.at, self.top, self.done, self.swipes = 1, 80, 0, list(swipes)

    def swipe(self, *_way):
        self.done += 1
        on, times, page = (*(self.swipes.pop(0) if self.swipes else (1, EVEN)), 0)[:3]
        self.at += on
        self.top += page
        return dump(times)

    def shot(self):
        width, height = 100, 200
        color = lambda n: bytes(pictures.COLORS[n - 1]) + b"\xff"
        row = color(self.at) * 85 + b"\xff" * 4 * 5 + color(self.at + 1) * 10
        blank = b"\xff" * 4 * width
        lines = b"".join(row if self.top <= y < self.top + 60 else blank for y in range(height))
        return struct.pack("<IIII", width, height, 1, 0) + lines

    def pause(self):
        pass


def check(phone):
    """What the check ends with (None: green), and what it printed."""
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        try:
            pictures.swipe_on(phone)
        except SystemExit as e:
            return str(e), out.getvalue()
    return None, out.getvalue()


class Swipes(unittest.TestCase):
    def test_three_swipes_that_go_on_are_green(self):
        phone = Phone()
        self.assertEqual(check(phone)[0], None)
        self.assertEqual((phone.at, phone.done), (4, 3))

    def test_a_swipe_lost_while_the_machine_stood_still_is_done_again(self):
        phone = Phone((1, EVEN), (0, STALLED), (1, EVEN), (0, STALLED))
        problem, said = check(phone)
        self.assertEqual(problem, None)
        self.assertEqual((phone.at, phone.done), (4, 5))
        self.assertIn("stood still for 323 ms in the swipe from picture 2", said)

    def test_a_swipe_lost_with_even_touches_is_red_at_once(self):
        for before in range(3):
            phone = Phone(*[(1, EVEN)] * before, (0, EVEN))
            self.assertIn(f"from picture {before + 1} was lost", check(phone)[0])
            self.assertEqual(phone.done, before + 1)

    def test_a_loss_is_red_after_a_stall_too(self):
        self.assertIn("was lost", check(Phone((0, STALLED), (0, EVEN)))[0])

    def test_only_stalls_are_never_green(self):
        self.assertIn("too slow", check(Phone(*[(0, STALLED)] * 20))[0])

    def test_a_loss_without_a_list_of_touches_is_red(self):
        phone = Phone((0, EVEN))
        swipe = phone.swipe
        phone.swipe = lambda *way: swipe(*way) and "another format"
        self.assertIn("was lost", check(phone)[0])

    def test_two_pictures_at_once_and_a_page_that_moves_are_red(self):
        self.assertIn("went from picture 1 to 3", check(Phone((2, EVEN)))[0])
        self.assertIn("the page moved", check(Phone((1, EVEN, -24)))[0])
        self.assertIn("the page moved", check(Phone((0, STALLED, -24)))[0])

    def test_a_row_that_left_the_screen_is_red(self):
        self.assertIn("after the swipe from picture 2, no picture", check(Phone((1, EVEN), (0, EVEN, 500)))[0])

    def test_the_gap_is_that_of_the_last_swipe(self):
        before = dump([0, 900]).split("\n")[1:3]
        lines = dump(STALLED).split("\n")
        self.assertEqual(pictures.longest_gap("\n".join([lines[0], *before, *lines[1:]])), 323)
        self.assertLess(pictures.longest_gap(dump(EVEN)), 20)


if __name__ == "__main__":
    unittest.main()
