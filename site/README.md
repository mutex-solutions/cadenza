# Product site

The Cadenza product page: static HTML and CSS, no build step, no scripts, no web fonts, no cookies and no tracking.
Content comes from the [README](../README.md); keep the two in step when commands change.

## Landing organization by audience

The page is one scrolling landing, organized by who is reading it:

| Section (`site/index.html`) | Audience | Detailed docs |
|---|---|---|
| Hero, **How it works**, **A tool for agents, not an agent** | Newcomers evaluating Cadenza | [README: What is it](../README.md#what-is-it), [examples](../docs/examples.md) |
| **You decide what agents read** | Owners and teams | [permissions](../docs/permissions.md), [library](../docs/library.md) |
| **Get started** | First-time self-hosters | [README: Get started](../README.md#get-started), [FAQ](../docs/faq.md), [self-hosting](../docs/self-hosting.md) |
| **What's new in v0.2** | Existing users and upgraders | [release notes](../docs/release-notes/v0.2.md), [migrating agents](../docs/migrating-to-v0.2.md) |
| Header and footer links | Everyone looking for source, docs, security or privacy | [docs index](../docs/README.md), [SECURITY](../SECURITY.md), [PRIVACY](../PRIVACY.md), [GitHub issues](https://github.com/mutex-solutions/cadenza/issues) |

There are no screenshots in `site/` (the page is deliberately text-only and loads no external assets). If images are
added later, put them in `site/` and update the Content-Security-Policy in `site/_headers`.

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
