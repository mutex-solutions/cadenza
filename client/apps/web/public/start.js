/* Asks for what the page shows first as it opens, before the app has loaded; src/app/early.ts gives the app the answers.
   The list only in a browser somebody signed in with. Runs after /config.js, which names the API. */
(() => {
  try {
    const signedIn = localStorage.getItem("cadenza.signedIn");
    const path = location.pathname;
    if (path !== "/" && !path.startsWith("/a/")) return;
    const api = String((window.cadenzaConfig && window.cadenzaConfig.apiUrl) || "")
      .trim()
      .replace(/\/+$/, "");
    const urls = [`${api}/api/v1/version`, `${api}/api/v1/me`];
    // A search in the address is another list: the app asks for that one.
    if (signedIn && path === "/" && !location.search) {
      const by = localStorage.getItem("cadenza.groupBy");
      urls.push(`${api}/api/v1/library?${by === "author" || by === "none" ? "" : "sessions=true&"}limit=50`);
    }
    const answers = {};
    for (const url of urls) {
      answers[url] = fetch(url, { headers: { Accept: "application/json" }, credentials: api ? "include" : "same-origin" });
      answers[url].catch(() => undefined); // out of reach: the app is told when it asks
    }
    window.cadenzaEarly = { signedIn, cookies: document.cookie, at: performance.now(), answers };
  } catch {
    /* storage blocked: the app asks by itself */
  }
})();
