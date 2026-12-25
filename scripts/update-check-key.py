#!/usr/bin/env python3
"""The signing key of a release's daily update check (docs/update-check.md), for release.yml. Run it with python3 -I.

Each release has its own key: HMAC-SHA256(UPDATE_CHECK_MASTER, the version without its v). The master key is a secret
of the environment `release` that only this file reads; a build gets the key of its one release.

  derive FILE       writes the key of the tag GITHUB_REF_NAME to FILE, hides it in the log and names it in the step
                    output `secret`. Without UPDATE_CHECK_MASTER: an error in Cadenza's own repository, where a release
                    without the key would run for good without being counted. A fork gets a warning and no file, and
                    its release never asks.
  program PROGRAM   checks a built cadenza-server: with UPDATE_CHECK_MASTER it must sign as the tag's version with the
                    tag's key, and neither key may be readable in it. Without, it must have no key.
  image IMAGE       checks a pushed image the same way: every layer, the history, the labels and the environment, and
                    its provenance in the registry. BuildKit does not put a secret in its cache key, so a cache could
                    hand out a build with another key or none.
"""
import base64
import gzip
import hashlib
import hmac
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


def readable(parts, hidden):
    """Where the secrets can be read in (name, bytes) parts. The names only, never a value."""
    found, blind = [], True
    for where, data in parts:
        found += [f"{what} is readable in {where}" for what, value in hidden.items() if value in data]
        blind = blind and CONTROL not in data
    return found + (["the search did not find the address of the update check: it proves nothing"] if blind else [])


def saved(archive):
    """The files of a `docker save`; the containerd image store keeps the layers in it compressed."""
    with tarfile.open(archive) as image:
        for member in image:
            if member.isfile():
                data = image.extractfile(member).read()
                yield member.name, gzip.decompress(data) if data.startswith(b"\x1f\x8b") else data


def signs(command, version, master):
    """What is wrong with the example that `cadenza-server update-check` prints."""
    said = subprocess.run([*command, "update-check"], check=True, capture_output=True, text=True).stdout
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


def check_program(program, version, master):
    found = signs([program], version, master)
    return found + readable([(program, Path(program).read_bytes())], secrets(master, version)) if master else found


def check_image(image, version, master):
    found = signs(["docker", "run", "--rm", "--network", "none", image], version, master)
    if not master:
        return found
    provenance = subprocess.run(["docker", "buildx", "imagetools", "inspect", image, "--format", "{{json .Provenance}}"],
                                check=True, capture_output=True).stdout
    with tempfile.TemporaryDirectory() as directory:
        archive = Path(directory) / "image.tar"
        subprocess.run(["docker", "save", "-o", str(archive), image], check=True)
        return found + readable([*saved(archive), ("the provenance", provenance)], secrets(master, version))


def derive(target, version, master):
    if not master and os.environ.get("GITHUB_REPOSITORY") == "mutex-solutions/cadenza":
        return ["no UPDATE_CHECK_MASTER secret in the environment release"]
    if not master:
        print("::warning::no UPDATE_CHECK_MASTER secret: this release never asks for updates and is not counted")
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
    if len(sys.argv) != 3 or sys.argv[1] not in commands:
        raise SystemExit(__doc__)
    problems = commands[sys.argv[1]](sys.argv[2], os.environ["GITHUB_REF_NAME"].removeprefix("v"),
                                     os.environ.get("UPDATE_CHECK_MASTER", "").strip())
    for problem in problems:
        print(f"::error::{problem}")
    raise SystemExit(1 if problems else 0)
