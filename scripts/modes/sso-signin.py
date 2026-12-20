"""Signs a Keycloak user in to a Cadenza server through company SSO, as a
browser would, and prints the session token the server set as its cookie.

    python3 -I scripts/modes/sso-signin.py <server-url> <user> <password-file>

The password is read from a file so it never shows in a process list. Only
the standard library: run it with any python3.
"""

import http.cookiejar
import json
import re
import sys
import urllib.parse
import urllib.request

COOKIE = "cadenza_session"
FORM = re.compile(r'<form[^>]*id="kc-form-login"[^>]*action="([^"]+)"')


def main() -> int:
    server, user, password_file = sys.argv[1].rstrip("/"), sys.argv[2], sys.argv[3]
    with open(password_file, encoding="utf-8") as f:
        password = f.read().strip()
    jar = http.cookiejar.CookieJar()
    browser = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
    start = post_json(browser, server + "/api/v1/auth/sso/start", {"return": "/"})
    page = browser.open(start["url"]).read().decode()
    found = FORM.search(page)
    if not found:
        print("sso-signin: no Keycloak login form", file=sys.stderr)
        return 1
    action = found.group(1).replace("&amp;", "&")
    # Keycloak marks its cookies Secure; browsers still send them to
    # http://localhost (a secure context), urllib does not.
    for c in jar:
        c.secure = False
    form = urllib.parse.urlencode({"username": user, "password": password}).encode()
    browser.open(urllib.request.Request(action, data=form))
    token = next((c.value for c in jar if c.name == COOKIE), "")
    if not token:
        print(f"sso-signin: {user} was not signed in (no {COOKIE} cookie)", file=sys.stderr)
        return 1
    print(token)
    return 0


def post_json(browser, url, body):
    req = urllib.request.Request(url, data=json.dumps(body).encode(), headers={"Content-Type": "application/json"})
    return json.load(browser.open(req))


if __name__ == "__main__":
    sys.exit(main())
