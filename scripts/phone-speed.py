#!/usr/bin/env python3
"""Measures the Android app on an emulator: cold start, a library of 1,000 rows, a long artifact, scrolling, memory.

  scripts/phone-speed.py run --label new --apk app.apk --server bin/cadenza-server --cli bin/cadenza --out new.json
  scripts/phone-speed.py compare old.json new.json

`run` starts that server with an empty data folder, seeds it through the real CLI, signs the app in and measures.
It always starts an emulator of its own, with fixed settings, and touches no other device: it clears the app's data.
The APK is a release build for the emulator's processor (CONTRIBUTING.md, "Phone speed").

What the numbers are:
  *_ms      from the tap or start to the last frame drawn before the screen stays still for SETTLED seconds,
            read from Android's own frame times, so the script's delays are not in them.
  *_cpu_ms  processor time the app used. It moves less than the clock on a busy machine: compare this first.
  *_js_ms   the part of it spent in the app's JavaScript thread.
  janky_pct frames Android counts as late while scrolling; frame_pNN_ms is how long those frames took.
  *_mb      memory (PSS) of the app and of the WebView processes that draw artifacts for it.
  A name without pNN is the median. p95 is there from 20 samples on and p99 from 100: with fewer it is just the slowest.
"""
import argparse, concurrent.futures, json, math, os, pathlib, random, re, shutil, signal, socket, statistics, struct
import subprocess, tempfile, time, urllib.request, zlib
import xml.etree.ElementTree as ET

PKG = "solutions.mutex.cadenza"
ROWS, MACHINES, SESSIONS = 1000, 4, 5
SETTLED = 1.2  # seconds without a new frame
LONG = "Long report"
PASSWORD = "phone speed password"


def median(xs):
    return round(statistics.median(xs), 1)


def percentile(xs, p):
    """The smallest value that at least p percent of them don't exceed."""
    return round(sorted(xs)[math.ceil(len(xs) * p / 100) - 1], 1)


def timings(name, runs):
    """The numbers of something timed several times, from what Phone.timed gave each time."""
    out = {f"{name}_samples": len(runs)}
    for i, what in enumerate(("ms", "cpu_ms", "js_ms")):
        out[f"{name}_{what}"] = median([r[i] for r in runs])
    for p, enough in ((95, 20), (99, 100)):
        if len(runs) >= enough:
            out[f"{name}_p{p}_ms"] = percentile([r[0] for r in runs], p)
    return out


# ---- reading what Android prints (tested in phone_speed_test.py) ----

def frame_ends(framestats):
    """When each frame in `dumpsys gfxinfo <pkg> framestats` was done, in ms since boot, oldest first."""
    ends, column, inside = [], None, False
    for line in framestats.splitlines():
        line = line.strip()
        if line == "---PROFILEDATA---":
            inside, column = not inside, None
        elif inside and column is None:
            column = line.split(",").index("FrameCompleted")
        elif inside and line:
            end = int(line.split(",")[column])
            # A frame still being drawn has 0, or the largest number there is.
            if 0 < end < 2**62:
                ends.append(end / 1e6)
    return sorted(ends)


def frame_summary(gfxinfo):
    """Late frames and frame times from `dumpsys gfxinfo <pkg>`; the first match is the whole app, not one window."""
    def number(pattern):
        m = re.search(pattern, gfxinfo)
        return float(m.group(1)) if m else 0.0
    total, late = number(r"Total frames rendered: (\d+)"), number(r"Janky frames: (\d+)")
    out = {"frames": total, "janky_pct": round(100 * late / total, 1) if total else 0.0}
    for p in (50, 90, 95, 99):
        out[f"frame_p{p}_ms"] = number(rf"{p}th percentile: (\d+)ms")
    return out


def cpu_ticks(stat):
    """User and system time of one /proc/…/stat line; the name in brackets may hold spaces."""
    f = stat.rsplit(")", 1)[1].split()
    return int(f[11]) + int(f[12])


def pss_kb(meminfo):
    m = re.search(r"TOTAL PSS:\s+(\d+)", meminfo) or re.search(r"^\s*TOTAL\s+(\d+)", meminfo, re.M)
    return int(m.group(1)) if m else 0


def slope(points):
    """How fast y grows per x, by least squares; 0 for fewer than two points."""
    if len(points) < 2:
        return 0.0
    mx, my = (statistics.fmean(c) for c in zip(*points))
    under = sum((x - mx) ** 2 for x, _ in points)
    return sum((x - mx) * (y - my) for x, y in points) / under if under else 0.0


def growth(points):
    """MB per 100 artifacts opened. The first quarter is warming up; growth after it is what would go on."""
    return round(100 * slope([(p["opened"], p["app_mb"] + p["web_mb"]) for p in points][len(points) // 4:]), 1)


def compare(results):
    """A table of every number, with the change from the first result to each other one."""
    names = [k for k in results[0]["numbers"] if all(k in r["numbers"] for r in results)]
    lines = ["| | " + " | ".join(r["label"] for r in results) + " |", "|---" * (len(results) + 1) + "|"]
    for k in names:
        first, cells = results[0]["numbers"][k], []
        for i, r in enumerate(results):
            v = r["numbers"][k]
            cells.append(f"{v:g}" + (f" ({100 * (v - first) / first:+.0f}%)" if i and first else ""))
        lines.append(f"| {k} | " + " | ".join(cells) + " |")
    return "\n".join(lines)


# ---- the phone ----

class Phone:
    def __init__(self, serial):
        self.serial = serial
        sdk = os.environ.get("ANDROID_HOME") or str(pathlib.Path.home() / "Android/Sdk")
        self.adb_bin = shutil.which("adb") or f"{sdk}/platform-tools/adb"

    def adb(self, *args, check=True, timeout=120):
        r = subprocess.run([self.adb_bin, "-s", self.serial, *args], capture_output=True, text=True, timeout=timeout)
        if check and r.returncode:
            raise SystemExit(f"adb {' '.join(args)[:200]}: {r.stdout}{r.stderr}")
        return r.stdout

    def sh(self, command, **kw):
        return self.adb("shell", command, **kw)

    def now(self):
        return float(self.sh("cat /proc/uptime").split()[0]) * 1000

    def pid(self):
        return self.sh(f"pidof {PKG}", check=False).strip()

    def in_front(self):
        return PKG in self.sh("dumpsys activity activities | grep -m1 ResumedActivity", check=False)

    def cpu(self):
        """(all, JavaScript thread) processor time of the app so far, in ms."""
        out = self.sh(f"p=$(pidof {PKG}); cat /proc/$p/stat; for t in /proc/$p/task/*; do "
                      "case $(cat $t/comm) in mqt_v_js|mqt_js) cat $t/stat;; esac; done", check=False)
        lines = [cpu_ticks(x) * 10 for x in out.splitlines() if ")" in x]
        return (lines[0], sum(lines[1:])) if lines else (0, 0)

    def settle(self, since, limit=60):
        """Waits until the app draws nothing for SETTLED seconds; gives ms from `since` to the last frame."""
        end = time.monotonic() + limit
        while time.monotonic() < end:
            now = self.now()
            ends = [e for e in frame_ends(self.sh(f"dumpsys gfxinfo {PKG} framestats", check=False)) if e > since]
            if ends and now - ends[-1] > SETTLED * 1000:
                return ends[-1] - since
            time.sleep(0.25)
        raise SystemExit(f"the screen did not settle within {limit} s")

    def timed(self, command, limit=60):
        """Runs a shell command that makes the app draw: (ms until it settled, cpu ms, JavaScript ms)."""
        before = self.cpu()
        since = float(self.sh(f"cat /proc/uptime; {command}").split()[0]) * 1000
        ms = self.settle(since, limit)
        after = self.cpu()
        return ms, after[0] - before[0], after[1] - before[1]

    def nodes(self):
        for _ in range(8):
            out = self.sh("uiautomator dump /data/local/tmp/ui.xml >/dev/null 2>&1; cat /data/local/tmp/ui.xml; "
                          "rm -f /data/local/tmp/ui.xml", check=False)
            if out.startswith("<?xml"):
                return list(ET.fromstring(out).iter("node"))
            time.sleep(0.5)
        return []

    def find(self, wanted, limit=30, without=None):
        """The middle of the first element with this id, or whose text or label starts with it, once `without` is gone."""
        end = time.monotonic() + limit
        while time.monotonic() < end:
            nodes = self.nodes()
            for n in nodes if without is None or has(nodes, without) is None else []:
                if wanted == n.get("resource-id") or n.get("text", "").startswith(wanted) or n.get("content-desc", "").startswith(wanted):
                    a, b, c, d = map(int, re.findall(r"\d+", n.get("bounds")))
                    if c > a and d > b:
                        return (a + c) // 2, (b + d) // 2
        raise SystemExit(f"not on screen: {wanted}; there is: {[n.get('text') or n.get('resource-id') for n in self.nodes()][:40]}")

    def tap(self, wanted, limit=30):
        x, y = self.find(wanted, limit)
        self.sh(f"input tap {x} {y}")

    def fill(self, field, text):
        self.tap(field)
        time.sleep(0.5)
        self.sh(f"input text '{text.replace(' ', '%s')}'")
        self.sh("input keyevent 111")  # Escape closes the keyboard and nothing else
        time.sleep(0.5)

    def memory_mb(self):
        """(app, WebView processes) in MB."""
        app = pss_kb(self.sh(f"dumpsys meminfo {PKG}"))
        web = sum(pss_kb(self.sh(f"dumpsys meminfo {p}", check=False))
                  for p in self.sh("ps -A -o PID,NAME | grep webview:sandboxed | awk '{print $1}'", check=False).split())
        return app / 1024, web / 1024


def need_free(port, what):
    """Stops before something else that listens there is taken for ours."""
    with socket.socket() as s:
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            s.bind(("", port))
        except OSError:
            raise SystemExit(f"port {port} is in use: choose another one with {what}") from None


def boot(folder, port):
    """Starts an emulator with fixed settings: Pixel 6a, Android 15, 4 cores, 3 GB, drawing in software. Gives (process, phone)."""
    need_free(port, "--emulator-port")
    need_free(port + 1, "--emulator-port")
    sdk = pathlib.Path(os.environ.get("ANDROID_HOME") or pathlib.Path.home() / "Android/Sdk")
    env = {**os.environ, "ANDROID_HOME": str(sdk), "ANDROID_AVD_HOME": str(folder / "avd")}
    (folder / "avd").mkdir()
    name = folder.name  # different for each run, so the phone that answers can be told from any other
    subprocess.run([sdk / "cmdline-tools/latest/bin/avdmanager", "create", "avd", "-n", name, "-k",
                    "system-images;android-35;google_apis;x86_64", "-p", folder / f"avd/{name}.avd", "--device", "pixel_6a"],
                   input="no\n", text=True, env=env, check=True, stdout=subprocess.DEVNULL)
    with open(folder / "emulator.log", "w") as log:
        p = subprocess.Popen([sdk / "emulator/emulator", "-avd", name, "-port", str(port), "-no-window", "-no-audio", "-no-boot-anim",
                              "-no-snapshot", "-wipe-data", "-cores", "4", "-memory", "3072", "-gpu", "swiftshader_indirect"],
                             env=env, stdout=log, stderr=log)
    phone = Phone(f"emulator-{port}")
    try:
        for _ in range(240):
            if p.poll() is not None:
                break
            if phone.sh("getprop sys.boot_completed", check=False).strip() == "1":
                found = phone.sh("getprop ro.boot.qemu.avd_name", check=False).strip()
                if found != name:
                    raise SystemExit(f"{phone.serial} is another emulator ({found}): choose another port with --emulator-port")
                return p, phone
            time.sleep(1)
        raise SystemExit(f"the emulator did not start: {(folder / 'emulator.log').read_text()[-2000:]}")
    except BaseException:
        p.terminate()
        raise


# ---- the server and what is on it ----

def png(seed, w=320, h=240):
    """A small picture, different for each seed."""
    r = random.Random(seed)
    a, b = [r.randrange(256) for _ in range(3)], [r.randrange(256) for _ in range(3)]
    rows = b"".join(b"\0" + bytes(v for x in range(w) for v in (a if (x // 20 + y // 20) % 2 else b)) for y in range(h))
    chunk = lambda t, d: struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))


def long_parts():
    """About 75,000 characters of Markdown in parts of at most 20,000, the most one block holds on older servers: headings, text, lists, tables, code."""
    r, out = random.Random(1), []
    words = "server phone library artifact answer agent review version source picture table margin budget".split()
    say = lambda n: " ".join(r.choice(words) for _ in range(n)).capitalize() + "."
    for i in range(60):
        out.append("\n\n".join([f"## Part {i + 1}", say(60), say(40), "\n".join(f"- {say(8)}" for _ in range(5)),
                "| Name | Before | After |\n|---|---|---|\n" + "\n".join(f"| {r.choice(words)} | {r.randrange(999)} | {r.randrange(999)} |" for _ in range(5)),
                "```go\nfunc part%d(n int) int {\n\tif n < 2 {\n\t\treturn n\n\t}\n\treturn part%d(n-1) + %d\n}\n```" % (i, i, i)]))
    return ["\n\n".join(out[i:i + 12]) for i in range(0, len(out), 12)]


def clean_env(**settings):
    """This computer's environment with these Cadenza settings only: one it has itself could name a real database."""
    return {**{k: v for k, v in os.environ.items() if not k.startswith("CADENZA_")}, **settings}


class Server:
    def __init__(self, server, cli, folder, port):
        self.cli, self.folder, self.url = str(pathlib.Path(cli).resolve()), folder, f"http://127.0.0.1:{port}"
        self.phone_url = f"http://10.0.2.2:{port}"  # this computer as the emulator sees it
        need_free(port, "--port")
        env = clean_env(CADENZA_DATA_DIR=str(folder / "data"), CADENZA_ADDR=f"0.0.0.0:{port}",
                        CADENZA_PUBLIC_URL=self.phone_url, CADENZA_DISCOVERY="off")
        with open(folder / "server.log", "w") as log:
            self.process = subprocess.Popen([str(pathlib.Path(server).resolve())], env=env, stdout=subprocess.DEVNULL, stderr=log)
        self.token = ""
        try:
            self.wait_until_up()
            self.token = self.call("POST", "/auth/setup", {"password": PASSWORD})["token"]
        except BaseException:
            self.stop()
            raise

    def wait_until_up(self):
        for _ in range(300):
            if self.process.poll() is not None:
                break
            try:
                urllib.request.urlopen(self.url + "/healthz", timeout=1).close()
                return
            except OSError:
                time.sleep(0.2)
        ended = self.process.poll()
        how = "did not answer within a minute" if ended is None else f"ended with {ended}"
        raise SystemExit(f"the server {how}: {(self.folder / 'server.log').read_text()[-2000:]}")

    def stop(self):
        self.process.terminate()
        self.process.wait()

    def call(self, method, path, body=None):
        req = urllib.request.Request(self.url + "/api/v1" + path, method=method, data=None if body is None else json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json", **({"Authorization": f"Bearer {self.token}"} if self.token else {})})
        with urllib.request.urlopen(req, timeout=30) as r:
            text = r.read()
        return json.loads(text) if text else None

    def agent_env(self, machine, session=0):
        home = self.folder / f"machine{machine}"
        home.mkdir(exist_ok=True)
        return clean_env(HOME=str(home), CADENZA_CONFIG_DIR=str(home / "config"), CADENZA_OUTPUT="json", CADENZA_SERVER=self.url,
                         CADENZA_SESSION=f"speed-{machine}-{session}", CADENZA_AGENT="claude-code", CADENZA_NO_GUIDE_REFRESH="1")

    def pair(self, machine):
        err = self.folder / f"pair{machine}.log"
        p = subprocess.Popen([self.cli, "login", self.url, "--name", f"machine-{machine}", "--no-browser"], env=self.agent_env(machine),
                             stdout=subprocess.DEVNULL, stderr=open(err, "w"))
        for _ in range(100):
            if m := re.search(r"Pairing code: (\S+)", err.read_text()):
                self.call("POST", "/pair/approve", {"code": m.group(1), "name": f"machine-{machine}"})
                break
            time.sleep(0.1)
        if p.wait(30):
            raise SystemExit(f"cadenza login failed: {err.read_text()}")

    def post(self, i, title, *args):
        machine = i % MACHINES
        r = subprocess.run([self.cli, "post", "--new", "--title", title, *args], env=self.agent_env(machine, i // MACHINES % SESSIONS),
                           cwd=self.folder, capture_output=True, text=True)
        if r.returncode:
            raise SystemExit(f"cadenza post failed: {r.stdout}{r.stderr}")
        return json.loads(r.stdout)["thread"]

    def seed_row(self, i):
        title = f"Artifact {i:04d}: {random.Random(i).choice(['checkout copy', 'search speed', 'release plan', 'error budget'])}"
        if i % 4 == 0:  # every fourth row has its own picture
            f = self.folder / f"picture{i}.png"
            f.write_bytes(png(i))
            return self.post(i, title, str(f))
        data = {"question": f"What did step {i} show?", "findings": [f"Finding {n} of step {i}" for n in range(3)]}
        return self.post(i, title, "--template", "research", "--data", json.dumps(data), *(["--review"] if i % 50 == 1 else []))

    def seed(self):
        for m in range(MACHINES):
            self.pair(m)
        with concurrent.futures.ThreadPoolExecutor(8) as pool:
            list(pool.map(self.seed_row, range(ROWS - 1)))
        parts = {f"part{i + 1}": text for i, text in enumerate(long_parts())}
        template = {"name": "long-report", "use_for": "The long artifact of the speed test.", "guide": "Every part is Markdown.",
                    "slots": [{"name": k, "block": "text", "required": True, "label": k} for k in parts], "example": {k: "Text" for k in parts}}
        for name, value in (("template", template), ("report", parts)):
            (self.folder / f"{name}.json").write_text(json.dumps(value))
        done = subprocess.run([self.cli, "add-template", str(self.folder / "template.json")], env=self.agent_env(0), capture_output=True, text=True)
        if done.returncode:
            raise SystemExit(f"cadenza add-template failed: {done.stdout}{done.stderr}")
        thread = self.post(0, LONG, "--template", "long-report", "--data", f"@{self.folder / 'report.json'}")
        self.call("POST", f"/artifacts/{thread}/star")  # starred: it stays the first row


# ---- the measurements ----

# In the margin beside the rows: a busy emulator can lose the movement, and a tap there opens nothing.
FLING_DOWN, FLING_UP = "input swipe 1060 1800 1060 500 150", "input swipe 1060 700 1060 2000 150"

# Fast ones that coast, to get to an end of the library.
FAR_DOWN, FAR_UP = "input swipe 1060 2000 1060 400 60; sleep 0.6", "input swipe 1060 500 1060 2100 60; sleep 0.6"


def prepare(phone):
    """Settings that keep the phone from getting in the way: no dialogs, no sleep, and no swipe that means Back."""
    # With gestures a swipe in the margin can count as Back on a busy phone, which leaves the app.
    phone.sh("cmd overlay enable-exclusive --category com.android.internal.systemui.navbar.threebutton")
    phone.sh("settings put global hide_error_dialogs 1; settings put secure show_ime_with_hard_keyboard 0; "
             "settings put system screen_off_timeout 2147483647; svc power stayon true")
    for _ in range(30):
        if phone.sh("settings get secure navigation_mode", check=False).strip() == "0":
            return
        time.sleep(1)
    raise SystemExit("the phone still uses gestures: swipes could leave the app")


def install(phone, apk):
    """A phone that has just started can take the app and only know it some seconds later, or lose it: then again."""
    for _ in range(4):
        # An app that is there already would answer below too, so only a copy that went through counts.
        if "Success" not in phone.adb("install", "-r", apk, check=False, timeout=300):
            time.sleep(5)
            continue
        for _ in range(10):
            if "Success" in phone.sh(f"cmd package compile -m speed-profile -f {PKG} 2>&1", check=False, timeout=300):
                return
            time.sleep(1)
    raise SystemExit("the app could not be installed")


def sign_in(phone, url):
    phone.sh(f"pm clear {PKG}; pm grant {PKG} android.permission.POST_NOTIFICATIONS", check=False)
    phone.sh(f"am start -W -n {PKG}/.MainActivity")
    phone.tap("welcome-connect", 90)
    phone.fill("server-url", url)
    phone.tap("connect-continue")
    phone.tap("use-password", 40)
    phone.fill("password", PASSWORD)
    phone.tap("login")
    phone.find("library", 60)
    phone.find(LONG, 60)


def cold_starts(phone, n):
    out = []
    for _ in range(n):
        phone.sh(f"am force-stop {PKG}")
        time.sleep(1)
        out.append(phone.timed(f"am start -n {PKG}/.MainActivity"))
    return out


def scroll(phone, swipes):
    """Flings one after another: late frames, and the processor time each fling took."""
    phone.sh(f"dumpsys gfxinfo {PKG} reset")
    before = phone.cpu()
    phone.sh("; ".join(f"{s}; sleep 0.35" for s in swipes))
    time.sleep(1)
    after = phone.cpu()
    n = len(swipes)
    return {**frame_summary(phone.sh(f"dumpsys gfxinfo {PKG}")), "fling_cpu_ms": round((after[0] - before[0]) / n, 1),
            "fling_js_ms": round((after[1] - before[1]) / n, 1)}


def has(nodes, name):
    return next((n for n in nodes if n.get("resource-id") == name), None)


def middle(node):
    a, b, c, d = map(int, re.findall(r"\d+", node.get("bounds")))
    return (a + c) // 2, (b + d) // 2


def load_all(phone):
    """Flings to the end of the library, so every row is loaded; counts how often that took a tap on Load more."""
    before, since, had, taps = phone.cpu(), time.monotonic(), 0, 0
    for _ in range(60):
        phone.sh("; ".join([FAR_DOWN] * 6))
        time.sleep(1)
        nodes = phone.nodes()
        if any(n.get("resource-id") == "artifact-title" for n in nodes):
            phone.sh("input keyevent 4")
            time.sleep(2)
        kept = phone.sh(f"cat $(find /data/data/{PKG} -name library.json | head -1) | grep -o '\"groups\"' | wc -l", check=False).strip()
        if int(kept or 0) >= ROWS:
            break
        # Still the same rows and the button is twice in the same place: it waits for a tap, the page is not just slow
        # and the list doesn't move. A tap where the button was would open a row.
        button = has(nodes, "load-more") if kept == had else None
        again = has(phone.nodes(), "load-more") if button is not None else None
        if again is not None and middle(again) == middle(button):
            phone.sh(f"input tap {' '.join(map(str, middle(again)))}")
            taps += 1
            time.sleep(1)
        had = kept
    else:
        raise SystemExit(f"only {kept} of {ROWS} rows loaded")
    after = phone.cpu()
    return time.monotonic() - since, after[0] - before[0], after[1] - before[1], taps


def group_by(phone, choice):
    """The library's Group by: Client is what a new phone has; None is one flat list, which shows every loaded row."""
    phone.tap("Group by")
    time.sleep(1)
    phone.tap(choice)
    time.sleep(2)


CHANGES = 3


def one_change(phone, server, where):
    """An agent posts while the library shows: the processor time each change took, if the app showed them all."""
    before = phone.cpu()
    for i in range(CHANGES):
        # The server stores the same content only once, so each place posts its own.
        text = f"Change {i} {where}"
        server.post(1, text, "--template", "research", "--data", json.dumps({"question": text, "findings": ["Yes"]}))
        time.sleep(9)  # the app asks every 5 seconds
    after = phone.cpu()
    pill = has(phone.nodes(), "new-pill")
    count = re.search(r"\d+", pill.get("content-desc", "")) if pill is not None else None
    out = {f"{where}_changes_shown": int(count.group()) if count else 0}
    if out[f"{where}_changes_shown"] == CHANGES:
        out[f"{where}_change_cpu_ms"], out[f"{where}_change_js_ms"] = (round((after[i] - before[i]) / CHANGES, 1) for i in (0, 1))
    return out


def to_top(phone):
    for _ in range(25):
        phone.sh("; ".join([FAR_UP] * 8))
        if any(n.get("resource-id") == "search" for n in phone.nodes()):
            time.sleep(1)
            return
    raise SystemExit("the library did not scroll back to the top")


def open_long(phone, times, runs):
    """Opens the long artifact and goes back, again and again; the first `runs` times it is scrolled too."""
    opens, backs, reads = [], [], []
    for i in range(times):
        x, y = phone.find(LONG, without="artifact-title")  # an artifact still closing has the same title
        opens.append(phone.timed(f"input tap {x} {y}"))
        phone.find("artifact-title")
        if i == 0:
            phone.find("Part 1")
        if i < runs:
            reads.append(scroll(phone, [FLING_DOWN] * 6 + [FLING_UP] * 6))
        backs.append(phone.timed("input keyevent 4"))
    return {**timings("open_long", opens), **timings("back_to_library", backs),
            **{f"long_{k}": median([r[k] for r in reads]) for k in reads[0]}}


def use(phone, args, note):
    """Opens an artifact and goes back for args.minutes: (memory numbers, what was read on the way)."""
    start, points, opened = time.monotonic(), [], 0

    def read():
        app, web = phone.memory_mb()
        minutes = (time.monotonic() - start) / 60
        points.append({"minutes": round(minutes, 2), "opened": opened, "app_mb": round(app, 1), "web_mb": round(web, 1)})
        note(f"{minutes:.1f} min, {opened} artifacts opened: app {app:.0f} MB, WebView {web:.0f} MB")

    while time.monotonic() - start < args.minutes * 60 or opened < 10:
        if opened % max(1, args.sample) == 0:
            read()
        # Rows move when others arrive, and a busy phone opens late: Back must only close an artifact that is open.
        x, y = phone.find(LONG, without="artifact-title")  # an artifact still closing has the same title
        phone.sh(f"input tap {x} {y}")
        phone.find("artifact-title")
        phone.sh(f"{FLING_DOWN}; {FLING_DOWN}; sleep 0.5; input keyevent 4; sleep 1; sleep {args.pause}")
        if not phone.in_front():
            note("the app was left while it was used: no memory numbers")
            return {}, points
        opened += 1
    read()
    return {"used_artifacts_opened": opened, "memory_after_use_mb": round(points[-1]["app_mb"] + points[-1]["web_mb"], 1),
            "memory_growth_mb_per_100_opens": growth(points)}, points


def measure(phone, server, args):
    n = {}

    def note(text):
        print(f"{time.strftime('%T')} {args.label}: {text}", flush=True)

    note("cold start")
    phone.settle(0)
    n.update(timings("cold_start", cold_starts(phone, args.times)))
    n["memory_start_mb"] = round(sum(phone.memory_mb()), 1)

    note("library by client")
    n.update(one_change(phone, server, "groups"))
    runs = [scroll(phone, [FLING_DOWN] * 3 + [FLING_UP] * 3) for _ in range(args.runs)]
    n.update({f"groups_{k}": median([r[k] for r in runs]) for k in runs[0]})
    to_top(phone)

    note(f"library of {ROWS} rows")
    group_by(phone, "None")
    seconds, cpu, js, taps = load_all(phone)
    n["load_all_rows_s"], n["load_more_taps"] = round(seconds, 1), taps
    n["load_all_rows_cpu_ms"], n["load_all_rows_js_ms"] = cpu, js
    n["memory_all_rows_mb"] = round(sum(phone.memory_mb()), 1)
    to_top(phone)
    runs = [scroll(phone, [FLING_DOWN] * 6 + [FLING_UP] * 6) for _ in range(args.runs)]
    n.update({f"library_{k}": median([r[k] for r in runs]) for k in runs[0]})
    to_top(phone)
    n.update(one_change(phone, server, "library"))

    note("a long artifact")
    n.update(open_long(phone, args.times, args.runs))

    note(f"use for {args.minutes} min")
    memory, points = use(phone, args, note)
    if not phone.pid():
        raise SystemExit("the app is no longer running")
    return {**n, **memory}, points


def run(args):
    folder = pathlib.Path(tempfile.mkdtemp(prefix="cadenza-phone-speed-"))
    emulator = server = phone = None
    done = False
    try:
        need_free(args.port, "--port")
        emulator, phone = boot(folder, args.emulator_port)
        server = Server(args.server, args.cli, folder, args.port)
        print(f"{time.strftime('%T')} {args.label}: seeding {ROWS} artifacts", flush=True)
        server.seed()
        phone.adb("root", check=False)  # to read the app's processor time and saved library
        phone.adb("wait-for-device")
        time.sleep(2)
        prepare(phone)
        install(phone, args.apk)
        sign_in(phone, server.phone_url)
        numbers, points = measure(phone, server, args)
        done = True
        out = {"label": args.label, "numbers": numbers, "memory": points}
        pathlib.Path(args.out).write_text(json.dumps(out, indent=1) + "\n")
        print(compare([out]))
    finally:
        if phone and not done:  # what was on the screen when it went wrong
            shot = subprocess.run([phone.adb_bin, "-s", phone.serial, "exec-out", "screencap", "-p"], capture_output=True, timeout=60).stdout
            pathlib.Path(args.out).with_suffix(".failed.png").write_bytes(shot)
        if server:
            server.stop()
        if emulator:
            emulator.send_signal(signal.SIGTERM)
            emulator.wait(60)
        shutil.rmtree(folder, ignore_errors=True)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="command", required=True)
    r = sub.add_parser("run")
    for name in ("label", "apk", "server", "cli", "out"):
        r.add_argument(f"--{name}", required=True)
    r.add_argument("--runs", type=int, default=5, help="how often scrolling is measured; the median counts")
    r.add_argument("--times", type=int, default=20, help="how often the app is started and the long artifact opened (100 for p99)")
    r.add_argument("--minutes", type=float, default=1, help="how long to keep using the app for the memory numbers (60 for a release)")
    r.add_argument("--pause", type=float, default=0, help="seconds of reading between two artifacts")
    r.add_argument("--sample", type=int, default=5, help="read the memory every so many artifacts")
    r.add_argument("--port", type=int, default=18390)
    r.add_argument("--emulator-port", type=int, default=5610, help="an even one; the next one must be free too")
    c = sub.add_parser("compare")
    c.add_argument("results", nargs="+")
    args = p.parse_args()
    if args.command == "compare":
        print(compare([json.loads(pathlib.Path(f).read_text()) for f in args.results]))
    else:
        run(args)


if __name__ == "__main__":
    main()
