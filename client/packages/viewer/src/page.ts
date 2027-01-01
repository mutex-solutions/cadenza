import { RECENT_KEY, dropPictureSpace, linkOpened, pagesOf, parseRecent, rememberOpened, serializeRecent } from "@cadenza/app-state";
import { readJson } from "@cadenza/app-transport";
import { pagesInAddress } from "./address.ts";
import { backCloses } from "./back.ts";
import { opensPicture, opensVideo } from "./opener.ts";
import type { AttachmentView, LooseFile, PostViewer, ViewerOptions } from "./types.ts";

type RenderPost = (container: HTMLElement, attachments: AttachmentView[], opts: ViewerOptions) => PostViewer;

const RUNS = /^(|module|(text|application)\/(x-)?(java|ecma)script)$/i;

/** Whether a webpage has scripts that run in the app, which loads none from elsewhere. */
function hasScripts(html: string): boolean {
  const doc = new DOMParser().parseFromString(html, "text/html");
  return (
    [...doc.querySelectorAll("script:not([src])")].some((s) => RUNS.test(s.getAttribute("type")?.trim() ?? "") && s.textContent?.trim()) ||
    [...doc.querySelectorAll("*")].some((el) => el.getAttributeNames().some((name) => name.startsWith("on") && name in el))
  );
}

/** The attachments the server wrote into the page; none without a list. */
function listOf(doc: Document, id: string): AttachmentView[] {
  const script = doc.getElementById(id);
  if (script?.localName !== "script" || script.getAttribute("type") !== "application/json") return [];
  const list = readJson(script.textContent || "[]");
  return Array.isArray(list) ? (list as AttachmentView[]) : [];
}

/** Has the pictures and videos in the page's text, which the server drew, open over the page. One in a link stays the link's. */
function openText(doc: Document, placed: AttachmentView[], base: string, viewer: PostViewer): void {
  const bySrc = new Map<string | null, LooseFile["file"]>(
    placed.flatMap(({ file }) => (file ? [[`${base}/files/${encodeURIComponent(file.sha256)}`, file] as const] : [])),
  );
  const files: LooseFile[] = [];
  for (const el of doc.querySelectorAll<HTMLImageElement | HTMLVideoElement>("main .summary img, main .summary video")) {
    const file = bySrc.get(el.getAttribute("src"));
    if (!file || el.closest("a")) continue;
    const at = files.length;
    if (el instanceof HTMLVideoElement)
      files.push({ file, el: opensVideo(el, file.name, (without) => viewer.openFiles(files, at, without)) });
    else {
      files.push({ file, el, caption: el.alt });
      opensPicture(el, el.alt || file.name, () => viewer.openFiles(files, at));
    }
  }
}

/** The viewer of the copy on the page. */
const drawn = new WeakMap<Document, PostViewer>();

/** Takes the copy off the page, and what is open over it. */
function clear(doc: Document): void {
  drawn.get(doc)?.destroy();
  drawn.delete(doc);
  doc.querySelector("main")?.replaceChildren();
}

/**
 * A copy's parts come right under its title, one level higher than in the app, where the post has a title of its own.
 * Parts on pages stay: they come under their page's title.
 */
function underTitle(box: HTMLElement, attachments: AttachmentView[]): void {
  box.querySelectorAll(".cz-attachment").forEach((section, i) => {
    if (pagesOf(attachments[i]?.data).length) return;
    for (const el of section.querySelectorAll(".cz-slot > h3")) el.setAttribute("aria-level", "2");
    for (const el of section.querySelectorAll(".cz-choice > h4")) el.setAttribute("aria-level", "3");
  });
}

/**
 * Draws a copy's page (/p/ and /s/) with the app's viewer and returns whether it drew. The server's script-free
 * drawing (#cz-fallback) is removed only once the viewer has drawn, so a failure leaves it in place.
 */
export function bootPage(doc: Document, renderPost: RenderPost): boolean {
  const box = doc.getElementById("cz-view");
  if (!box) return false;
  let attachments: AttachmentView[];
  try {
    attachments = listOf(doc, "cz-post");
    const placed = listOf(doc, "cz-placed");
    if (!attachments.length && !placed.length) return false;
    const base = box.dataset.base ?? "";
    const first = attachments.map((a) => pagesOf(a.data)[0]?.id).find(Boolean);
    // A copy holds every page; its address can name one of them.
    const pages = first ? pagesInAddress({ first, viewer: () => viewer, missing: "Page not in this copy." }) : undefined;
    const viewer: PostViewer = renderPost(box, attachments, {
      resolveFile: (sha) => Promise.resolve(`${base}/files/${encodeURIComponent(sha)}`),
      document: doc,
      followsLook: true,
      staticBlocks: true,
      blockRoot: doc.querySelector<HTMLElement>("main .summary"),
      // This page's policy keeps a webpage's scripts from running.
      pageNote: (html) => (hasScripts(html) ? "Parts of this page work only in Cadenza." : undefined),
      // Without a comment button: nobody would get what a reader of a copy says.
      media: { back: backCloses },
      ...(pages ? { pages: pages.host } : {}),
    });
    drawn.set(doc, viewer);
    openText(doc, placed, base, viewer);
    underTitle(box, attachments);
  } catch {
    box.replaceChildren();
    return false;
  }
  doc.getElementById("cz-fallback")?.remove();
  box.hidden = !attachments.length;
  return true;
}

/**
 * Lets the pictures the server drew have their own size once they are there: what the copy says of it only keeps
 * their place. Call it before the viewer draws, which does this for its own.
 */
export function ownSizes(doc: Document): void {
  for (const img of doc.querySelectorAll<HTMLImageElement>("main img[width]"))
    if (img.complete && img.naturalWidth) dropPictureSpace(img);
    else img.addEventListener("load", () => dropPictureSpace(img), { once: true });
}

/** The part of EventSource the page uses. */
interface Stream {
  readonly readyState: number;
  addEventListener(type: string, listener: (e: MessageEvent) => void): void;
  close(): void;
}

const CLOSED = 2; // EventSource.CLOSED
const RETRY_MS = 5_000;
const RETRY_MAX_MS = 60_000;

/**
 * Follows changes to a copy sent to the signed-in reader (/s/), so the page drops its content as soon as the
 * sender takes it back, and is loaded again when an admin takes it or one of its files down. It hears of changes
 * from the moment the server read the copy. A browser gives up for good when a new connection gets an error for an
 * answer (a server that restarts, too many connections): then the page connects again, and asks for what it missed.
 * Does nothing on a page with nothing to follow.
 */
export function watchPage(doc: Document, open: (url: string) => Stream, reload: () => void): void {
  const box = doc.getElementById("cz-view");
  const copy = box?.dataset.copy;
  if (!box || !copy) return;
  let { after } = box.dataset;
  let wait = RETRY_MS;
  const follow = () => {
    const stream = open("/api/v1/events/stream" + (after ? `?after=${after}` : ""));
    const heard = (e: MessageEvent) => {
      after = e.lastEventId || after;
    };
    stream.addEventListener("open", () => {
      wait = RETRY_MS;
    });
    stream.addEventListener("error", () => {
      if (stream.readyState !== CLOSED) return; // the browser connects again by itself
      setTimeout(follow, wait);
      wait = Math.min(wait * 2, RETRY_MAX_MS);
    });
    stream.addEventListener("ready", heard);
    // The server can't say what changed since: the page as it is now can.
    stream.addEventListener("reset", () => {
      stream.close();
      reload();
    });
    stream.addEventListener("change", (e) => {
      heard(e);
      let ev: { kind?: string; ref?: string };
      try {
        ev = JSON.parse(String(e.data)) as typeof ev;
      } catch {
        return;
      }
      if (ev.ref !== copy || (ev.kind !== "copy.taken_back" && ev.kind !== "shared.changed")) return;
      stream.close();
      if (ev.kind === "copy.taken_back") return takenBack(doc);
      // Not left on the screen while the page loads, or when it can't.
      clear(doc);
      reload();
    });
  };
  follow();
}

/** Replaces the copy on the page with a note that it was taken back. */
function takenBack(doc: Document): void {
  clear(doc);
  const h1 = doc.createElement("h1");
  h1.textContent = "This was taken back";
  const p = doc.createElement("p");
  p.textContent = "The person who shared this took it back. It's no longer available here.";
  doc.querySelector("main")?.append(h1, p);
  doc.title = "Taken back · Cadenza";
}

/**
 * Keeps the copy this page shows in the browser's Recently viewed, which the web app on this server lists. Storage
 * that is blocked or full keeps nothing.
 */
export function rememberPage(doc: Document, url: string, storage: Pick<Storage, "getItem" | "setItem">, now = Date.now()): void {
  const title = doc.querySelector("main h1")?.textContent?.trim() ?? "";
  const opened = linkOpened(url, title);
  if (!opened) return;
  try {
    const list = rememberOpened(parseRecent(storage.getItem(RECENT_KEY)), { ...opened, openedAt: now });
    storage.setItem(RECENT_KEY, serializeRecent(list));
  } catch {
    // Nothing kept.
  }
}
