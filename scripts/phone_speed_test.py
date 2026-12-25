"""python3 -m unittest scripts/phone_speed_test.py: what phone-speed.py reads and does, with a phone and a clock made up here."""
import contextlib, importlib.util, json, os, pathlib, re, socket, tempfile, types, unittest
import xml.etree.ElementTree as ET
from unittest import mock

spec = importlib.util.spec_from_file_location("phone_speed", pathlib.Path(__file__).with_name("phone-speed.py"))
speed = importlib.util.module_from_spec(spec)
spec.loader.exec_module(speed)

FRAMES = """Window: app
---PROFILEDATA---
Flags,IntendedVsync,FrameCompleted,GpuCompleted,
0,1000000,30000000,31000000,
0,2000000,20000000,21000000,
0,3000000,0,0,
0,4000000,9223372036854775807,0,
---PROFILEDATA---
View hierarchy: 1,2,3
Window: message
---PROFILEDATA---
Flags,FrameCompleted,
0,25000000,
---PROFILEDATA---
"""

GFXINFO = """Total frames rendered: 200
Janky frames: 30 (15.00%)
Janky frames (legacy): 90 (45.00%)
50th percentile: 9ms
90th percentile: 25ms
95th percentile: 30ms
99th percentile: 61ms
50th gpu percentile: 2ms
Total frames rendered: 7
Janky frames: 7 (100.00%)
"""


class Reading(unittest.TestCase):
    def test_frame_ends_come_from_every_window_in_order_without_unfinished_frames(self):
        self.assertEqual(speed.frame_ends(FRAMES), [20.0, 25.0, 30.0])

    def test_frame_summary_is_the_whole_apps_not_one_windows(self):
        self.assertEqual(speed.frame_summary(GFXINFO),
                         {"frames": 200.0, "janky_pct": 15.0, "frame_p50_ms": 9.0, "frame_p90_ms": 25.0,
                          "frame_p95_ms": 30.0, "frame_p99_ms": 61.0})

    def test_no_frames_is_no_late_frames(self):
        self.assertEqual(speed.frame_summary("Total frames rendered: 0")["janky_pct"], 0.0)

    def test_processor_time_survives_spaces_and_brackets_in_the_name(self):
        self.assertEqual(speed.cpu_ticks("12 (a (b) c) S 1 2 3 4 5 6 7 8 9 10 70 5 1 1"), 75)

    def test_memory_in_both_forms_android_prints(self):
        self.assertEqual(speed.pss_kb("           TOTAL PSS:   201234            TOTAL RSS:   300000"), 201234)
        self.assertEqual(speed.pss_kb("        TOTAL    45678    1 2 3"), 45678)
        self.assertEqual(speed.pss_kb("No process found for: 1"), 0)

    def test_growth_is_the_slope_of_the_line(self):
        self.assertAlmostEqual(speed.slope([(0, 100), (10, 120), (20, 140)]), 2)
        self.assertEqual(speed.slope([(0, 100)]), 0.0)

    def test_compare_shows_the_change_and_leaves_out_what_one_result_lacks(self):
        old = {"label": "old", "numbers": {"open_ms": 200, "zero": 0, "gone": 1}}
        new = {"label": "new", "numbers": {"open_ms": 150, "zero": 3}}
        table = speed.compare([old, new])
        self.assertIn("| open_ms | 200 | 150 (-25%) |", table)
        self.assertIn("| zero | 0 | 3 |", table)
        self.assertNotIn("gone", table)

    def test_start_and_open_have_p95_from_20_samples_and_p99_from_100(self):
        runs = lambda n: [(i + 1, 10, 5) for i in range(n)]
        few, some, many = (speed.timings("open", runs(n)) for n in (19, 20, 100))
        self.assertEqual(few, {"open_samples": 19, "open_ms": 10, "open_cpu_ms": 10, "open_js_ms": 5})
        self.assertEqual((some["open_ms"], some["open_p95_ms"], "open_p99_ms" in some), (10.5, 19, False))
        self.assertEqual((many["open_samples"], many["open_ms"], many["open_p95_ms"], many["open_p99_ms"]), (100, 50.5, 95, 99))


class Clock:
    """Time that passes only when the script sleeps."""
    def __init__(self):
        self.at = 0.0

    def monotonic(self):
        self.at += 0.001
        return self.at

    def sleep(self, seconds):
        self.at += seconds

    def strftime(self, _):
        return "00:00:00"


def node(name, x=540, y=1000, label=""):
    return ET.Element("node", {"resource-id": name, "text": label, "content-desc": label, "bounds": f"[{x - 40},{y - 20}][{x + 40},{y + 20}]"})


class FakePhone(speed.Phone):
    """Notes each command. `answers` maps a part of a command to what it prints; `screens` is what each look shows, the last one for good."""
    def __init__(self, answers=None, screens=((),)):
        super().__init__("emulator-1")
        self.did, self.answers, self.screens = [], answers or {}, list(screens)

    def adb(self, *args, **_):
        command = " ".join(args)
        self.did.append(command)
        for part, answer in self.answers.items():
            if part in command:
                return answer(command) if callable(answer) else answer
        return ""

    def nodes(self):
        return list(self.screens.pop(0) if len(self.screens) > 1 else self.screens[0])

    def taps(self):
        return [c for c in self.did if "input tap" in c]


class Doing(unittest.TestCase):
    def setUp(self):
        self.enterContext(mock.patch.object(speed, "time", Clock()))
        self.folder = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))


def free_ports():
    """A port that is free, with the next one."""
    while True:
        with socket.socket() as a, socket.socket() as b:
            a.bind(("", 0))
            port = a.getsockname()[1]
            with contextlib.suppress(OSError):
                b.bind(("", port + 1))
                return port


class OwnDevice(Doing):
    """The script clears the app's data, so it may only ever touch the emulator it started."""
    def boot(self, port, avd):
        """What boot does when a phone called `avd` answers: (what it gives or why it stopped, adb commands, the emulator)."""
        asked, child = [], mock.Mock(**{"poll.return_value": None})

        def ran(command, **_):
            command = [str(c) for c in command]
            if "adb" in command[0]:
                asked.append(" ".join(command[1:]))
            answer = "1" if "sys.boot_completed" in command[-1] else avd if "avd_name" in command[-1] else ""
            return types.SimpleNamespace(returncode=0, stdout=answer, stderr="")
        with mock.patch.object(speed.subprocess, "run", ran), mock.patch.object(speed.subprocess, "Popen", return_value=child) as started:
            try:
                got = speed.boot(self.folder, port)
            except SystemExit as stopped:
                got = str(stopped)
        return got, asked, child, started

    def test_a_port_in_use_stops_before_anything_starts(self):
        for taken in (0, 1):
            port = free_ports()
            with socket.socket() as other:
                other.bind(("127.0.0.1", port + taken))
                other.listen()
                got, asked, _, started = self.boot(port, self.folder.name)
            self.assertIn(f"port {port + taken} is in use", got)
            self.assertEqual(asked, [])
            started.assert_not_called()

    def test_another_emulator_that_answers_is_left_alone(self):
        got, asked, child, _ = self.boot(free_ports(), "somebody_elses")
        self.assertIn("another emulator (somebody_elses)", got)
        self.assertTrue(all("shell getprop" in c for c in asked), asked)
        child.terminate.assert_called_once()

    def test_its_own_emulator_is_named_in_every_command(self):
        port = free_ports()
        (child, phone), asked, started, _ = self.boot(port, self.folder.name)
        self.assertIs(child, started)
        self.assertEqual(phone.serial, f"emulator-{port}")
        self.assertTrue(all(c.startswith(f"-s emulator-{port} ") for c in asked), asked)

    def test_no_phone_is_touched_when_the_emulator_did_not_start(self):
        args = types.SimpleNamespace(port=free_ports(), emulator_port=1, out=str(self.folder / "out.json"))
        with mock.patch.object(speed, "boot", side_effect=SystemExit("no")), mock.patch.object(speed.subprocess, "run") as ran:
            self.assertRaises(SystemExit, speed.run, args)
        ran.assert_not_called()


class OwnServer(Doing):
    def start(self, exits=None):
        """Starts a server whose process ends with `exits`: (the server, its environment, what was asked of it)."""
        child = mock.Mock(**{"poll.return_value": exits})
        with mock.patch.object(speed.subprocess, "Popen", return_value=child) as started, \
                mock.patch.object(speed.urllib.request, "urlopen"), \
                mock.patch.object(speed.Server, "call", return_value={"token": "t"}) as asked:
            port = free_ports()
            try:
                server = speed.Server("server", "cli", self.folder, port)
            except SystemExit:
                server = None
        return server, started.call_args.kwargs["env"], asked, child

    def test_neither_server_nor_cli_gets_this_computers_cadenza_settings(self):
        for database in ("sqlite:/home/me/real.db", "postgres://me@db/real"):
            mine = {"CADENZA_DATABASE": database, "CADENZA_SMTP_URL": "smtp://real", "CADENZA_TOKEN": "real", "PATH": os.environ["PATH"]}
            with mock.patch.dict(os.environ, mine):
                server, env, _, _ = self.start()
                for given in (env, server.agent_env(0)):
                    self.assertEqual([k for k in ("CADENZA_DATABASE", "CADENZA_SMTP_URL", "CADENZA_TOKEN") if k in given], [])
                    self.assertEqual(given["PATH"], mine["PATH"])
            self.assertEqual(env["CADENZA_DATA_DIR"], str(self.folder / "data"))

    def test_another_server_on_the_port_is_left_alone(self):
        server, _, asked, child = self.start(exits=1)
        self.assertIsNone(server)
        asked.assert_not_called()
        child.terminate.assert_called_once()
        with socket.socket() as other, mock.patch.object(speed.subprocess, "Popen") as started:
            other.bind(("127.0.0.1", 0))
            other.listen()
            with self.assertRaisesRegex(SystemExit, "is in use"):
                speed.Server("server", "cli", self.folder, other.getsockname()[1])
        started.assert_not_called()

    def test_no_part_of_the_long_artifact_is_more_than_an_older_server_takes(self):
        parts = speed.long_parts()
        self.assertLessEqual(max(map(len, parts)), 20_000)
        self.assertGreater(sum(map(len, parts)), 60_000)


class Preparing(Doing):
    def test_a_swipe_at_the_edge_can_not_mean_back(self):
        phone = FakePhone()
        phone.answers["navigation_mode"] = lambda _: "0" if any("navbar.threebutton" in c for c in phone.did) else "2"
        speed.prepare(phone)
        with self.assertRaisesRegex(SystemExit, "still uses gestures"):
            speed.prepare(FakePhone({"navigation_mode": "2"}))


class Installing(Doing):
    def test_an_older_app_on_the_phone_is_not_taken_for_the_new_one(self):
        phone = FakePhone({"install": "Failure [INSTALL_FAILED_VERSION_DOWNGRADE]", "compile": "Success"})
        with self.assertRaisesRegex(SystemExit, "could not be installed"):
            speed.install(phone, "new.apk")

    def test_a_phone_that_knows_the_app_only_later_is_waited_for(self):
        known = iter(["Failure: package not found", "Failure: package not found", "Success"])
        phone = FakePhone({"install": "Success", "compile": lambda _: next(known)})
        speed.install(phone, "new.apk")
        self.assertEqual(len([c for c in phone.did if c.startswith("install")]), 1)

    def test_an_app_the_phone_lost_is_installed_again(self):
        phone = FakePhone({"install": "Success"})
        phone.answers["compile"] = lambda _: "Success" if "".join(phone.did).count("install -r") == 2 else "Failure"
        speed.install(phone, "new.apk")


def far(command):
    """How many of a command's swipes are quick enough to coast."""
    return len([1 for ms in re.findall(r"input swipe \d+ \d+ \d+ \d+ (\d+)", command) if int(ms) < 100])


class Library(Doing):
    def load(self, screens, kept):
        """Loads all rows; `kept` is how many the phone has at each look."""
        left = list(kept)
        phone = FakePhone({"library.json": lambda _: str(left.pop(0) if len(left) > 1 else left[0]), "pidof": ""}, screens)
        return phone, speed.load_all(phone)[3]

    def test_load_more_is_tapped_where_it_is_when_the_rows_stand_still(self):
        still = [node("load-more", 50, 520)]
        phone, taps = self.load([still], [100, 100, 1000])
        self.assertEqual((taps, phone.taps()), (1, ["shell input tap 50 520"]))

    def test_load_more_is_not_tapped_while_it_moves_or_when_it_went(self):
        for second in ([node("load-more", 50, 520)], []):
            phone, taps = self.load([[], [node("load-more", 50, 220)], second, []], [100, 100, 1000])
            self.assertEqual((taps, phone.taps()), (0, []))

    def test_load_more_is_not_tapped_while_rows_still_arrive(self):
        _, taps = self.load([[node("load-more")]], [100, 150, 200, 1000])
        self.assertEqual(taps, 0)

    def test_an_artifact_opened_by_mistake_is_closed(self):
        phone, _ = self.load([[node("artifact-title")], []], [100, 1000])
        self.assertEqual(len([c for c in phone.did if "keyevent 4" in c]), 1)

    def test_an_end_is_reached_with_swipes_that_coast(self):
        moved = [0]
        phone = FakePhone({"input swipe": lambda c: moved.__setitem__(0, moved[0] + far(c)) or "",
                           "library.json": lambda _: "1000" if moved[0] >= 12 else str(moved[0])})
        speed.load_all(phone)
        moved[0] = 0
        phone.nodes = lambda: [node("search")] if moved[0] >= 16 else []
        speed.to_top(phone)

    def test_swipes_start_beside_the_rows_where_a_lost_movement_opens_nothing(self):
        for swipe in (speed.FLING_DOWN, speed.FLING_UP, speed.FAR_DOWN, speed.FAR_UP):
            self.assertGreaterEqual(int(swipe.split()[2]), 1050)  # the rows of a 1080 wide phone end at 1038


class Changes(Doing):
    def change(self, *screens):
        ticks = iter([(0, 0), (300, 90)])
        phone = FakePhone(screens=screens)
        phone.cpu = lambda: next(ticks)
        server = mock.Mock()
        return server, speed.one_change(phone, server, "library")

    def test_changes_the_app_showed_have_a_cost(self):
        _, got = self.change([node("new-pill", label="3 new artifacts, show them")])
        self.assertEqual(got, {"library_changes_shown": 3, "library_change_cpu_ms": 100.0, "library_change_js_ms": 30.0})

    def test_changes_the_app_did_not_show_have_none(self):
        self.assertEqual(self.change([])[1], {"library_changes_shown": 0})
        self.assertEqual(self.change([node("new-pill", label="2 new artifacts, show them")])[1], {"library_changes_shown": 2})

    def test_no_two_changes_are_the_same_or_the_server_would_store_only_one(self):
        phone, server = FakePhone(), mock.Mock()
        for where in ("groups", "library"):
            speed.one_change(phone, server, where)
        contents = [json.dumps(c.args) for c in server.post.call_args_list]
        self.assertEqual(len(set(contents)), 6)


class Using(Doing):
    def use(self, opens_after=1, **answers):
        """Uses an app that shows an artifact at the n-th look after the tap: (numbers, points, how often Back left the app)."""
        state = {"open": 0, "left": 0}

        def sh(command):
            if "input tap" in command:
                state["open"] = opens_after + 1
            if "keyevent 4" in command:
                state["left"] += state["open"] != 1
                state["open"] = 0
            return ""

        def nodes():
            state["open"] = max(state["open"] - 1, 1) if state["open"] else 0
            return [node("artifact-title")] if state["open"] == 1 else [node("row", label=speed.LONG)]
        phone = FakePhone({"ResumedActivity": answers.get("front", speed.PKG), "input": sh})
        phone.nodes, sizes = nodes, iter(range(100, 200, 5))
        phone.memory_mb = lambda: (next(sizes), 0)
        args = types.SimpleNamespace(minutes=0, sample=5, pause=0)
        return *speed.use(phone, args, lambda _: None), state["left"]

    def test_back_waits_for_an_artifact_that_opens_late(self):
        numbers, _, left = self.use(opens_after=4)
        self.assertEqual((numbers["used_artifacts_opened"], left), (10, 0))

    def test_the_row_is_looked_for_only_once_the_artifact_before_it_has_closed(self):
        title = [node("artifact-title", 540, 404, speed.LONG)]
        row = [node("row-1", 540, 923, speed.LONG)]
        phone = FakePhone(screens=[row, title, title + [node("part", label="Part 1")], title, title, row, title, row])
        phone.timed = lambda command: phone.sh(command) and None or (1, 1, 1)
        speed.open_long(phone, 2, 1)
        self.assertEqual(phone.taps(), ["shell input tap 540 923"] * 2)

    def test_an_app_that_was_left_has_no_memory_numbers(self):
        numbers, points, _ = self.use(front="com.android.launcher")
        self.assertEqual((numbers, len(points)), ({}, 1))

    def test_growth_goes_by_the_artifacts_opened_also_for_the_last_look(self):
        numbers, points, _ = self.use()
        self.assertEqual([p["opened"] for p in points], [0, 5, 10])
        self.assertEqual(numbers["memory_growth_mb_per_100_opens"], 100.0)
        line = [{"opened": n, "app_mb": 150 + n, "web_mb": 50} for n in (0, 5, 10, 12)]
        self.assertEqual(speed.growth(line), 100.0)


if __name__ == "__main__":
    unittest.main()
