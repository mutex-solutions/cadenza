# Product site

The Cadenza product page: static HTML and CSS, no build step, no scripts, no web fonts, no cookies and no tracking.
Content comes from the [README](../README.md); keep the two in step when commands change.

## Preview

```sh
python3 -m http.server -d site 8000     # then open http://localhost:8000
```

## Deploy on Cloudflare Pages

| Setting | Value |
|---|---|
| Production branch | `main` |
| Build command | none |
| Build output directory | `site` |

`_headers` sets a strict Content-Security-Policy (only this site's own CSS and images) and the other security
headers. Leave Cloudflare Web Analytics and other injected scripts off: the CSP would block them, and the page
promises none.
