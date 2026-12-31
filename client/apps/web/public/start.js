// Keeps files dropped before the app listens, which the browser would open in the page's place: see
// src/features/artifact/upload/earlyFiles.ts.
(() => {
  const files = [];
  const has = (e) => e.dataTransfer?.types.includes("Files");
  const over = (e) => has(e) && e.preventDefault();
  const keep = (e) => {
    if (!has(e) || e.defaultPrevented) return;
    e.preventDefault();
    // Only now a browser tells a folder from a file.
    const items = [...(e.dataTransfer.items ?? [])].filter((i) => i.kind === "file");
    const all = [...e.dataTransfer.files];
    const kept = all.filter((_, i) => !items[i]?.webkitGetAsEntry?.()?.isDirectory);
    if (kept.length < all.length) window.cadenzaDropped.folder = true;
    if (kept.length) files.push(kept);
  };
  // Listens anew as each drop begins, so after the app's own listeners: the app of a version before, which doesn't
  // call stop, skips a drop that is taken already.
  const last = () => {
    removeEventListener("drop", keep);
    addEventListener("drop", keep);
  };
  const start = () => {
    addEventListener("dragover", over);
    addEventListener("drop", last, true);
  };
  start();
  const stop = () => {
    removeEventListener("dragover", over);
    removeEventListener("drop", last, true);
    removeEventListener("drop", keep);
  };
  window.cadenzaDropped = { files, start, stop };
})();
// Asks for what shows first, before the app has loaded: see src/app/early.ts.
(() => {
  try {
    const signedIn = localStorage.getItem("cadenza.signedIn");
    const path = location.pathname;
    if (path !== "/" && !path.startsWith("/a/")) return;
    const api = (window.cadenzaConfig?.apiUrl || "").trim().replace(/\/+$/, "");
    const list = signedIn && path === "/" && !location.search;
    const by = list && localStorage.getItem("cadenza.groupBy");
    const answers = {};
    const ask = (name, shows = "") => {
      const url = `${api}/api/v1/${name}`;
      answers[url] = fetch(url, {
        headers: { Accept: "application/json", ...(shows ? { "Cadenza-App-Shows": shows } : {}) },
        credentials: api ? "include" : "same-origin",
      });
      answers[url].catch(() => {});
      return url;
    };
    const version = ask("version");
    const me = answers[ask("me")];
    if (list) {
      const sessions = by === "client" ? "sessions=true&" : "";
      // Register the exact list before the app takes the version (see askLibrary).
      answers[version] = answers[version].then(async (response) => {
        if (response.ok) {
          try {
            const { features, mode } = await response.clone().json();
            // The change number on me must precede the library snapshot.
            await me;
            ask(
              `library?${sessions}limit=50${features?.includes("share") ? "&originals=true" : ""}`,
              ["drawings", "templates"].filter((f) => features?.includes(f)).join(","),
            );
            // Waiting devices stand above the rows. Don't wait for the library to ask for them.
            if (mode === "local") ask("trusted-devices/requests");
          } catch {
            // Leave the original response and the list to the app.
          }
        }
        return response;
      });
      answers[version].catch(() => {});
    }
    window.cadenzaEarly = { ordered: true, signedIn, cookies: document.cookie, at: performance.now(), answers };
  } catch {
    // The app asks by itself.
  }
})();
// Gets the app's own script and stylesheet again when one is lost: without them nothing of the app can say so. Files
// that the app loads later are looked after in src/app/staleChunks.ts, which shares the one reload a tab gets.
(() => {
  const APP = 'script[type="module"][src]';
  const STYLE = 'link[rel="stylesheet"]';
  const RELOADED = "cadenza.reloadedForChunk";
  const lost = new Set();
  // A browser add-on may put a stylesheet or a script of its own into the page: only this address's files are the app's.
  const ours = (el) => el.matches(`${APP},${STYLE}`) && (el.src || el.href).startsWith(`${location.origin}/`);
  let page;
  let busy = false;
  let box;

  const get = (url, cache, ms) => fetch(url, { cache, redirect: "manual", signal: AbortSignal.timeout(ms) });
  // Not every browser gives an error for a web page sent as a stylesheet: it has no rules, or none that can be read.
  const works = (el) => {
    try {
      return !el.matches(STYLE) || el.sheet.cssRules.length > 0;
    } catch {
      return false;
    }
  };

  const mayReload = () => {
    try {
      if (sessionStorage.getItem(RELOADED) === "1") return false;
      sessionStorage.setItem(RELOADED, "1");
      return true;
    } catch {
      return false;
    }
  };

  /** Whether the server has this page's build ("here") or another ("old"); undefined when it doesn't answer. */
  const ask = async () => {
    try {
      const res = await get("/", "no-store", 10_000);
      if (!res.ok) return;
      const now = new DOMParser().parseFromString(await res.text(), "text/html");
      const entry = now.querySelector('script[src="/config.js"]') && now.querySelector(APP)?.getAttribute("src");
      if (entry) return entry === document.querySelector(APP).getAttribute("src") ? "here" : "old";
    } catch {
      // Away.
    }
  };

  /** True once the browser has the right files: a proxy's page kept under a file's address is replaced. */
  const fetched = async (el) => {
    const style = el.matches(STYLE);
    const urls = style ? [el.href] : [el.src, ...Array.from(document.querySelectorAll('link[rel="modulepreload"]'), (l) => l.href)];
    const one = async (url) => {
      const res = await get(url, "no-cache", 60_000);
      await res.arrayBuffer();
      return res.ok && (res.headers.get("content-type") || "").includes(style ? "css" : "javascript");
    };
    return (await Promise.all(urls.map(one)).catch(() => [false])).every(Boolean);
  };

  /** Puts the same file in once more. The address stays, so what other files import from it never runs twice. */
  const again = async (el) => {
    if (!(await fetched(el))) return;
    const next = document.createElement(el.localName);
    for (const { name, value } of el.attributes) next.setAttribute(name, value);
    lost.delete(el);
    const ok = await new Promise((done) => {
      next.onload = () => done(works(next));
      next.onerror = () => done(false);
      // Chromium says nothing at all of such a web page.
      if (next.matches(STYLE)) setTimeout(() => done(works(next)), 15_000);
      el.replaceWith(next);
    });
    if (ok) return;
    lost.add(next);
    // The file is there, but this browser remembers that it failed.
    return !next.matches(STYLE);
  };

  const say = (words) => {
    if (!box) {
      box = document.createElement("div");
      box.setAttribute("role", "alert");
      box.style.cssText =
        "color-scheme:light dark;inset:0;overflow:auto;padding:calc(1rem + env(safe-area-inset-top)) 1rem 1rem;background:Canvas;color:CanvasText;font:1rem/1.5 system-ui,sans-serif;overflow-wrap:anywhere";
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = "Reload";
      button.style.cssText =
        "display:block;margin-top:.75rem;padding:.5rem 1rem;min-height:2.75rem;border:1px solid;border-radius:.5rem;background:Canvas;color:CanvasText;font:inherit;cursor:pointer";
      button.onclick = () => location.reload();
      box.append(document.createElement("span"), button);
      document.body.prepend(box);
    }
    // Alone on the page it fills it: the app's stylesheet makes the page light until the app has the person's choice.
    box.style.position = document.getElementById("root").childElementCount ? "" : "fixed";
    if (box.firstChild.textContent !== words) box.firstChild.textContent = words;
  };

  const recover = async () => {
    for (let tries = 0; lost.size; tries++) {
      // At once, then after 1, 2, 4, 8 and every 15 seconds.
      if (tries) await new Promise((r) => setTimeout(r, Math.min(500 * 2 ** tries, 15_000)));
      const server = await ask();
      const stuck = server === "here" && (await Promise.all([...lost].map(again))).some(Boolean);
      // Only while nothing of the app runs: later somebody may have typed.
      const empty = [...lost].some((el) => el.matches(APP));
      if ((server === "old" || stuck) && empty && mayReload()) return location.reload();
      if (lost.size && server === "old") say("Part of Cadenza needs a reload. Copy any unsaved text first.");
      else if (lost.size && tries > 1)
        say(server === "here" ? "A part of the app didn't load." : "Can't reach the server. Cadenza keeps trying.");
    }
    box?.remove();
    box = undefined;
    busy = false;
  };

  const start = () => {
    if (busy || !page || !lost.size) return;
    busy = true;
    void recover();
  };
  const heard = (e) => {
    const el = e.target;
    if (el === document) {
      for (const link of page ?? []) if (link.isConnected && !works(link)) lost.add(link);
      return start();
    }
    // Only what the page itself names; the app adds stylesheets of its own later.
    if (!(el instanceof Element) || !ours(el) || (page && !page.includes(el))) return;
    if (e.type === "load" && works(el)) return;
    lost.add(el);
    start();
  };
  addEventListener("error", heard, true);
  addEventListener("load", heard, true);
  // The whole page is read, and none of its module scripts has run.
  document.addEventListener(
    "readystatechange",
    () => {
      page = [...document.querySelectorAll(`${APP},${STYLE}`)].filter(ours);
      start();
    },
    { once: true },
  );
})();
