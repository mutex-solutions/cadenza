// Entry for dist/viewer-page.js: viewer.js plus the boot for a copy's page at /p/ and /s/.
import "./iife.ts";
import { notUploaded } from "@cadenza/strings";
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

// A copy takes no uploads. Keep the browser from opening a dropped file instead.
const notice = document.createElement("div");
notice.setAttribute("role", "status");
notice.style.cssText =
  "position:fixed;bottom:1rem;inset-inline:1rem;margin:auto;width:fit-content;max-width:calc(100% - 2rem);z-index:1000;pointer-events:none";
document.body.append(notice);
function take(e: DragEvent) {
  if (!e.dataTransfer?.types.includes("Files") || e.defaultPrevented) return;
  e.preventDefault();
  if (e.type !== "drop") return;
  const line = document.createElement("div");
  line.style.cssText = "padding:.75rem 1rem;border-radius:.5rem;background:var(--ink);color:var(--bg)";
  line.textContent = notUploaded(e.dataTransfer.files.length);
  notice.replaceChildren(line);
  window.setTimeout(() => line.remove(), 5000);
}
window.addEventListener("dragover", take);
window.addEventListener("drop", take);
