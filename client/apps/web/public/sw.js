/* Cadenza service worker: shows notifications, and keeps the app shell so the
   installed app opens offline. API calls (/api/v1/) and files (/blob/) are never cached. */
// A new name drops what older versions kept, such as a proxy's page saved under a script's address.
const SHELL = "cadenza-shell-v2";

/** The page opens this cache while a choice to show less in notifications waits for the server (notificationShows.ts). */
const LESS = "cadenza-shows-less";

/** Public copies and invite pages are rendered by the server, not the app shell. */
function isServerPage(pathname) {
  return (
    pathname.startsWith("/p/") ||
    pathname.startsWith("/s/") ||
    pathname.startsWith("/l/") ||
    pathname.startsWith("/invites/") ||
    pathname.startsWith("/notice/")
  );
}

/** The pages for keys, which have a policy and hashes of their own: only the server answers for them. */
function isKeysPage(pathname) {
  return pathname === "/settings/agent-keys" || pathname.startsWith("/settings/agent-keys/");
}

/** Whether such a page asks. A page that enters or leaves them is loaded anew, so its address when it was made says it. */
async function fromKeysPage(id) {
  const client = id && (await self.clients.get(id).catch(() => undefined));
  return !!client && isKeysPage(new URL(client.url).pathname);
}

/** Only app screens get the offline shell in place of a gateway error, never a server page or file. */
function gatewayAway(path, status) {
  if (!((status >= 502 && status <= 504) || (status >= 520 && status <= 530))) return false;
  return path === "/" || /^\/(a|t|new|settings|admin|sources|shared|connect|open|archived|machines)(\/|$)/.test(path);
}

/** True only for the built index.html app shell, not health checks, well-known files, server pages or the page for keys. */
async function isShellResponse(res) {
  if (!res.ok) return false;
  try {
    const page = await res.clone().text();
    return page.includes('<div id="root"') && !page.includes('name="cadenza-page"');
  } catch {
    return false;
  }
}

/** True for an answer that is a web page, whatever was asked for. */
function isWebPage(res) {
  return (res.headers.get("content-type") || "").toLowerCase().startsWith("text/html");
}

/** Clears the caches that can hold a signed-in app or a copy page. */
function clearPrivateCaches() {
  return caches.keys().then((keys) => Promise.all(keys.filter((k) => k.startsWith("cadenza-")).map((k) => caches.delete(k))));
}

self.addEventListener("install", (event) => {
  self.skipWaiting();
  event.waitUntil(
    caches
      .open(SHELL)
      .then((c) => c.addAll(["/", "/start.js", "/manifest.webmanifest", "/icon.svg", "/icon-192.png"]))
      .catch(() => undefined),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== SHELL && k !== LESS).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener("message", (event) => {
  if (!event.data || event.data.type !== "clear-private-caches") return;
  event.waitUntil(clearPrivateCaches());
});

self.addEventListener("fetch", (event) => {
  const req = event.request;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  if (req.method === "POST" && url.pathname === "/api/v1/auth/logout") {
    // Signing out drops the offline shell and anything cached while signed in.
    event.respondWith(
      clearPrivateCaches()
        .catch(() => undefined)
        .then(() => fetch(req)),
    );
    return;
  }
  if (req.method !== "GET") return;
  if (url.pathname.startsWith("/api/v1/") || url.pathname.startsWith("/blob/")) return;
  if (req.mode === "navigate") {
    if (isKeysPage(url.pathname)) return;
    if (isServerPage(url.pathname)) {
      // Never replace the app shell with a public or private copy page.
      event.respondWith(fetch(req));
      return;
    }
    // Network first, so a new version shows at once; the saved shell when offline.
    event.respondWith(
      fetch(req)
        .then(async (res) => {
          if (gatewayAway(url.pathname, res.status)) return (await caches.match("/").catch(() => undefined)) || res;
          if (await isShellResponse(res)) {
            const copy = res.clone();
            await caches
              .open(SHELL)
              .then((c) => c.put("/", copy))
              .catch(() => undefined);
          }
          return res;
        })
        .catch(() => caches.match("/").then((hit) => hit || Response.error())),
    );
    return;
  }
  // The pages for keys load their styles from addresses of their own, and only from the server.
  if (url.search === "?keys") return;
  if (url.pathname === "/start.js") {
    // The saved shell needs it to say that the rest of the app can't be had. Its name has no hash, so the server's first.
    const kept = () => caches.match("/start.js").catch(() => undefined);
    event.respondWith(
      fetch(req)
        .then(async (res) => {
          if (!res.ok || isWebPage(res)) return (await kept()) || res;
          // The page reads nothing else until it has this file, so it doesn't wait for the copy as well.
          const copy = res.clone();
          event.waitUntil(
            caches
              .open(SHELL)
              .then((c) => c.put("/start.js", copy))
              .catch(() => undefined),
          );
          return res;
        })
        .catch(async () => (await kept()) || Response.error()),
    );
    return;
  }
  if (url.pathname.startsWith("/assets/") || url.pathname.startsWith("/viewer/")) {
    // Built files have content hashes in their names, so a saved copy is always right.
    event.respondWith(
      Promise.all([caches.match(req), fromKeysPage(event.clientId)]).then(([hit, keys]) =>
        keys
          ? fetch(req)
          : hit ||
            fetch(req).then((res) => {
              // A web page here is a proxy's, answering in the server's place. Kept here it would hide the real file for
              // good, and WebKit keeps what the page gets under a script's address, also over a reload.
              if (url.pathname.startsWith("/assets/") && isWebPage(res)) return Response.error();
              if (res.ok && url.pathname.startsWith("/assets/")) {
                const copy = res.clone();
                caches
                  .open(SHELL)
                  .then((c) => c.put(req, copy))
                  .catch(() => undefined);
              }
              return res;
            }),
      ),
    );
  }
});

/** Reads the server's message: {kind, title, body, url, thread_id, badge}. */
function parsePush(data) {
  let msg;
  try {
    msg = data ? data.json() : {};
  } catch {
    msg = { body: data ? data.text() : "" };
  }
  return {
    title: typeof msg.title === "string" && msg.title ? msg.title : "Cadenza",
    body: typeof msg.body === "string" ? msg.body : "",
    url: typeof msg.url === "string" && msg.url.startsWith("/") ? msg.url : "/",
    tag: typeof msg.thread_id === "string" && msg.thread_id ? msg.thread_id : undefined,
    kind: typeof msg.kind === "string" ? msg.kind : undefined,
    badge: Number.isInteger(msg.badge) && msg.badge >= 0 ? msg.badge : undefined,
  };
}

/** Shows how many things need you on the installed app's icon, where the browser can. */
function setBadge(count) {
  const nav = self.navigator;
  if (count === undefined || !nav || typeof nav.setAppBadge !== "function") return Promise.resolve();
  return (count > 0 ? nav.setAppBadge(count) : nav.clearAppBadge()).catch(() => undefined);
}

/** Whether the server may still send more than the person wants shown; also when the browser can't say. */
const showsLess = () => caches.has(LESS).catch(() => true);

self.addEventListener("push", (event) => {
  const m = parsePush(event.data);
  const show = (less) =>
    self.registration.showNotification(less ? "Cadenza" : m.title, {
      body: less ? "Open Cadenza to see it." : m.body,
      tag: m.tag,
      // One stands there per artifact. Without this the browser swaps a new one in without a sound or a banner.
      renotify: !!m.tag,
      icon: "/icon-192.png",
      badge: "/icon-192.png",
      // The app closes a question's once it is answered (settledQuestions.ts).
      data: { url: m.url, kind: m.kind },
    });
  event.waitUntil(Promise.all([showsLess().then(show), setBadge(m.badge)]));
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const path = (event.notification.data && event.notification.data.url) || "/";
  const target = new URL(path, self.location.origin);
  if (target.origin !== self.location.origin) return;
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((wins) => {
      const win = wins.find((w) => new URL(w.url).origin === self.location.origin);
      if (win) {
        return win.focus().then((w) => (w || win).navigate(target.href));
      }
      return self.clients.openWindow(target.href);
    }),
  );
});
