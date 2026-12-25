// Entry for dist/viewer-page.js: viewer.js plus the boot for a copy's page at /p/ and /s/.
import "./iife.ts";
import { renderPost } from "./core.ts";
import { bootPage, ownSizes, rememberPage, watchPage } from "./page.ts";
import { prepareMarkdownTables } from "./table-scroll.ts";

const summary = document.querySelector<HTMLElement>("main .summary");
if (summary) prepareMarkdownTables(summary, document.querySelector("main h1")?.textContent ?? "");
ownSizes(document);
bootPage(document, renderPost);
watchPage(
  document,
  (url) => new EventSource(url, { withCredentials: true }),
  () => location.reload(),
);
try {
  rememberPage(document, location.href, localStorage);
} catch {
  // localStorage itself can throw when storage is blocked.
}
