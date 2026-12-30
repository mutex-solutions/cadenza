import plistlib
from pathlib import Path
import subprocess
import tempfile
import unittest


class LaunchdTest(unittest.TestCase):
    def test_literal_paths(self):
        installer = (Path(__file__).resolve().parents[1] / "install-server.sh").read_text()
        # Load only the launchd functions, never the installer's entry point.
        start = installer.index("\n}\n", installer.index("\ninstall_systemd()")) + 3
        end = installer.index("\n}\n", installer.index("\ninstall_launchd()")) + 3
        for name in ("ordinary", "music & art", "Việt <音> &amp; 'notes' \"mix\" ]]>"):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as tmp:
                home = Path(tmp) / name
                home.mkdir()
                (home / "functions").write_text(installer[start:end])
                subprocess.run(
                    ["/bin/sh", "-ec", r'''
                        . ./functions
                        LAUNCHD_LABEL=solutions.mutex.cadenza-server
                        BINARY=cadenza-server
                        env_file="$HOME/config/env"
                        install_dir="$HOME/bin"
                        launchd_plist() { printf '%s' "$HOME/test.plist"; }
                        mkdir() { :; }
                        dirname() { printf '%s' "$HOME"; }
                        cat() { while IFS= read -r line; do printf '%s\n' "$line"; done; }
                        id() { printf '501'; }
                        launchctl() { :; }
                        wait_service() { return 1; }
                        install_launchd
                    '''],
                    cwd=home, env={"HOME": str(home), "PATH": tmp}, check=True,
                )
                job = plistlib.loads((home / "test.plist").read_bytes())
                self.assertEqual(job["Label"], "solutions.mutex.cadenza-server")
                self.assertEqual(job["ProgramArguments"], [
                    "/bin/sh", "-c", 'set -a; . "$0"; set +a; exec "$1" serve',
                    str(home / "config/env"), str(home / "bin/cadenza-server"),
                ])
                for key in ("StandardOutPath", "StandardErrorPath"):
                    self.assertEqual(job[key], str(home / "Library/Logs/cadenza-server.log"))


if __name__ == "__main__":
    unittest.main()
