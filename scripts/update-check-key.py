#!/usr/bin/env python3
"""The signing key of a release's daily update check (docs/update-check.md), for release.yml. Run it with python3 -I.

Each release has its own key: HMAC-SHA256(UPDATE_CHECK_MASTER, the version without its v). The master key is a secret
of the environment `release` that only this file reads, and that no program it starts gets; a build gets the key of
its one release. It never starts the server it checks: a step before, without the master key, writes what
`cadenza-server update-check` says to the file SAID. A wrong master key is not found here: the keys that are made with
it and checked against it agree.

  derive FILE       writes the key of the tag GITHUB_REF_NAME to FILE, hides it in the log and names it in the step
                    output `secret`. Without UPDATE_CHECK_MASTER: a warning, also on the page of the run, and no file.
                    The release goes on, and its servers never ask: a fix must not wait for this secret.
  program PROGRAM SAID
                    checks a built cadenza-server: with UPDATE_CHECK_MASTER it must sign as the tag's version with the
                    tag's key, and neither key may be readable in it. Without, it must have no key.
  image IMAGE SAID  checks a pushed image the same way: every layer, the history, the labels and the environment, and
                    its provenance in the registry. It searches the image of every platform. SAID is from one of
                    them; the others are built from the same source file with the key (Dockerfile). BuildKit does
                    not put a secret in its cache key, so a cache could hand out a build with another key or none.
"""
import base64
import gzip
import hashlib
import hmac
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile

# In every server and every image. A search that does not find it is blind.
CONTROL = b"https://updates.mutex.solutions/v1/cadenza/check"


def release_key(master, version):
    """The key of one release. The update service derives the same one."""
    return hmac.new(master.strip().encode(), version.encode(), hashlib.sha256).digest()


def forms(name, raw):
    """{what it is: bytes} of every way to write a secret that anybody would try first."""
    text = raw.hex().encode()
    found = {f"{name} as bytes": raw, f"{name} in hexadecimal": text, f"{name} in capital hexadecimal": text.upper()}
    for what, value in (("", raw), (" of its hexadecimal", text)):
        found[f"{name} in base64{what}"] = base64.b64encode(value).rstrip(b"=")
        found[f"{name} in URL base64{what}"] = base64.urlsafe_b64encode(value).rstrip(b"=")
    return found


def secrets(master, version):
    found = forms("the key of the release", release_key(master, version))
    try:
        found |= forms("the master key", bytes.fromhex(master.strip()))
    except ValueError:
        pass  # not hexadecimal: the text below is all there is
    return found | {"the text of the master key": master.strip().encode()}


def readable(parts, hidden, control=True):
    """Where the secrets can be read in (name, bytes) parts. The names only, never a value."""
    found, blind = [], True
    for where, data in parts:
        found += [f"{what} is readable in {where}" for what, value in hidden.items() if value in data]
        blind = blind and CONTROL not in data
    return found + (["the search did not find the address of the update check: it proves nothing"] if blind and control else [])


def saved(archive):
    """The files of a `docker save`; the containerd image store keeps the layers in it compressed."""
    with tarfile.open(archive) as image:
        for member in image:
            if member.isfile():
                data = image.extractfile(member).read()
                yield member.name, gzip.decompress(data) if data.startswith(b"\x1f\x8b") else data


def signs(example, version, master):
    """What is wrong with the example that `cadenza-server update-check` printed to a file."""
    said = Path(example).read_text(encoding="utf-8")
    print(said)
    got = dict(line.split(": ", 1) for line in said.splitlines() if ": " in line)
    if not master:
        return [] if got.get("signing key") == "absent" else ["this build must have no signing key"]
    found = []
    if got.get("version") != version or got.get("X-Client-Version") != version:
        found.append("the update check would send another version than the tag")
    message = ":".join(got.get(name, "") for name in ("X-Client-Session", "X-Request-Time", "X-Request-Id"))
    want = hmac.new(release_key(master, version), message.encode(), hashlib.sha256).hexdigest()
    if got.get("signing key") != "present" or not hmac.compare_digest(want, got.get("X-Request-Token", "")):
        found.append("it does not sign with the key of this release")
    return found


def check_program(program, example, version, master):
    found = signs(example, version, master)
    return found + readable([(program, Path(program).read_bytes())], secrets(master, version)) if master else found


def platforms(image, index):
    """(platform, image by its own digest) of every platform in an image index; attestations have none."""
    name = image.split("@")[0]
    found = [("/".join(filter(None, (p["os"], p["architecture"], p.get("variant")))), f"{name}@{m['digest']}")
             for m in index["manifests"] for p in [m["platform"]] if p["os"] != "unknown"]
    if not found:
        raise SystemExit("::error::the image names no platform")
    return found


def check_image(image, example, version, master):
    found = signs(example, version, master)
    if not master:
        return found
    index = json.loads(subprocess.run(["docker", "buildx", "imagetools", "inspect", image, "--raw"],
                                      check=True, capture_output=True).stdout)
    provenance = subprocess.run(["docker", "buildx", "imagetools", "inspect", image, "--format", "{{json .Provenance}}"],
                                check=True, capture_output=True).stdout
    with tempfile.TemporaryDirectory() as directory:
        parts = [("the provenance", provenance)]
        found += readable(parts, secrets(master, version), control=False)
        for platform, one in platforms(image, index):
            archive = Path(directory) / "image.tar"
            subprocess.run(["docker", "pull", "--quiet", "--platform", platform, one], check=True)
            subprocess.run(["docker", "save", "-o", str(archive), one], check=True)
            found += [f"{platform}: {what}" for what in readable(saved(archive), secrets(master, version))]
        return found


def derive(target, version, master):
    if not master:
        said = (f"No UPDATE_CHECK_MASTER secret in the environment release: the servers of v{version} never ask for updates, "
                "never tell their admins of a newer version and are not counted. Everything else of the release is as always.")
        print(f"::warning title=This release has no update check::{said}")
        if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
            with open(summary, "a", encoding="utf-8") as page:
                page.write(f"## ⚠️ This release has no update check\n\n{said}\n")
        return []
    key = release_key(master, version).hex()
    print(f"::add-mask::{key}")
    path = Path(target)
    path.touch(mode=0o600)
    path.write_text(key, encoding="utf-8")
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
        output.write(f"secret=update_check_key={path}\n")
    return []


if __name__ == "__main__":
    commands = {"derive": derive, "program": check_program, "image": check_image}
    if len(sys.argv) < 2 or sys.argv[1] not in commands or len(sys.argv) != (3 if sys.argv[1] == "derive" else 4):
        raise SystemExit(__doc__)
    secret = os.environ.pop("UPDATE_CHECK_MASTER", "").strip()  # gone from what the programs below get
    problems = commands[sys.argv[1]](*sys.argv[2:], os.environ["GITHUB_REF_NAME"].removeprefix("v"), secret)
    for problem in problems:
        print(f"::error::{problem}")
    raise SystemExit(1 if problems else 0)
