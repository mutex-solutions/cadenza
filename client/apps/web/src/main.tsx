/** Web entry: loads the stylesheets, applies the saved look, and mounts the app with its services. */
import "./app/loadAgain.ts";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app/App.tsx";
import { ServerAway } from "./app/ServerAway.tsx";
import { createServices, ServicesProvider } from "./app/services.tsx";
import { applyTextSize } from "./app/prefs.ts";
import { applyLook, watchSystemLook } from "./theme/look.ts";
import { onKeysPage } from "./app/keysPage.ts";
import { watchStaleChunks } from "./app/staleChunks.ts";
import { watchBlockedPictures } from "./features/sources/blockedPictures.ts";
import "./theme/tokens.gen.css";
import "./theme/fonts.css";
import "./theme/shapes.css";
import "@cadenza/ui-web/ui.css";
import "./app/app.css";
import "./features/library/library.css";
import "./features/sources/sources.css";

// The saved look and text size go on <html> before the first render, so the page never flashes the default.
applyLook();
applyTextSize();
watchSystemLook();

const services = createServices();

const root = document.getElementById("root");
if (!root) throw new Error("index.html has no #root element");

watchStaleChunks();
watchBlockedPictures();
createRoot(root).render(
  <StrictMode>
    <ServicesProvider value={services}>
      <App />
      <div id="notices">
        <ServerAway />
      </div>
    </ServicesProvider>
  </StrictMode>,
);

// The service worker shows notifications and keeps the app shell for offline use. It has no part in a page for keys.
if ("serviceWorker" in navigator && import.meta.env.PROD && !onKeysPage()) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch(() => undefined);
  });
}
