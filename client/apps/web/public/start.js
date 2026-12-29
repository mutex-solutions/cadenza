// Keeps files dropped before the app listens, which the browser would open in the page's place: see
// src/features/artifact/upload/earlyFiles.ts.
(() => {
  const files = [];
  const has = (e) => e.dataTransfer?.types.includes("Files");
  const over = (e) => has(e) && e.preventDefault();
  const keep = (e) => {
    if (!has(e) || e.defaultPrevented) return;
    e.preventDefault();
    if (e.dataTransfer.files.length) files.push([...e.dataTransfer.files]);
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
