"""A mail server for the phone's sign-up flows: takes every email and tells the last sign-in code sent to an address.

mail-codes.py <smtp port> <http port>, both on 127.0.0.1. GET /code?to=<email> answers {"code": "123456"}, or 404
while no code has come. Nothing is written to disk or printed.
"""

import http.server
import json
import re
import socketserver
import sys
import threading
import urllib.parse

codes = {}


class Smtp(socketserver.StreamRequestHandler):
    def say(self, line):
        self.wfile.write(line.encode() + b"\r\n")

    def handle(self):
        self.say("220 localhost")
        to = []
        for raw in self.rfile:
            line = raw.decode("utf-8", "replace").strip()
            word = line.upper()
            if word.startswith("RCPT TO:"):
                to.append(line[8:].split(">")[0].strip(" <").lower())
                self.say("250 OK")
            elif word == "DATA":
                self.say("354 Go on")
                self.keep(to, self.message())
                to = []
                self.say("250 OK")
            elif word == "QUIT":
                self.say("221 Bye")
                return
            else:
                self.say("250 OK")

    def message(self):
        lines = []
        for raw in self.rfile:
            if raw.rstrip(b"\r\n") == b".":
                break
            lines.append(raw)
        return re.sub(r"=\r?\n", "", b"".join(lines).decode("utf-8", "replace"))

    def keep(self, to, message):
        body = re.split(r"\r?\n\r?\n", message, maxsplit=1)[-1]
        code = re.search(r"\b\d{6}\b", body)
        if code:
            for address in to:
                codes[address] = code.group()


class Codes(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        asked = urllib.parse.urlparse(self.path)
        to = urllib.parse.parse_qs(asked.query).get("to", [""])[0].lower()
        code = codes.get(to) if asked.path == "/code" else None
        body = json.dumps({"code": code}).encode()
        self.send_response(200 if code else 404)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


class Threads(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


if __name__ == "__main__":
    smtp = Threads(("127.0.0.1", int(sys.argv[1])), Smtp)
    threading.Thread(target=smtp.serve_forever, daemon=True).start()
    Threads(("127.0.0.1", int(sys.argv[2])), Codes).serve_forever()
