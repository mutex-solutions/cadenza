// Asks for what shows first, before the app has loaded: see src/app/early.ts.
(() => {
  try {
    const signedIn = localStorage.getItem("cadenza.signedIn");
    const path = location.pathname;
    if (path !== "/" && !path.startsWith("/a/")) return;
    const api = (window.cadenzaConfig?.apiUrl || "").trim().replace(/\/+$/, "");
    const asks = ["version", "me"];
    if (signedIn && path === "/" && !location.search) {
      const by = localStorage.getItem("cadenza.groupBy");
      asks.push(`library?${by === "author" || by === "none" ? "" : "sessions=true&"}limit=50`);
    }
    const answers = {};
    for (const ask of asks) {
      const url = `${api}/api/v1/${ask}`;
      answers[url] = fetch(url, { headers: { Accept: "application/json" }, credentials: api ? "include" : "same-origin" });
      answers[url].catch(() => {});
    }
    window.cadenzaEarly = { signedIn, cookies: document.cookie, at: performance.now(), answers };
  } catch {
    // The app asks by itself.
  }
})();
