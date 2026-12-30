import { dropPictureSpace, fileKind, fileSize, keepPictureSpace, keepsPaper } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { PICTURES } from "@cadenza/strings";
import { h, openLink, viewerNote, whenVisible } from "./dom.ts";
import { readText } from "./read-text.ts";
import { loadInPage } from "./lazy.ts";
import { opensPicture, opensVideo } from "./opener.ts";
import { connectPage, onePage, sendPage } from "./page-port.ts";
import { sandboxSrcdoc } from "./sandbox.ts";
import { tableFile } from "./table-file.ts";
import { textFile } from "./text-file.ts";
import type { Ctx, InPage } from "./types.ts";

/** Resolves a file's signed URL once it's near the screen; shows "unavailable" if that fails. */
function resolveWhenVisible(ctx: Ctx, el: HTMLElement, f: FileRef, what: string, use: (url: string) => void | Promise<void>): void {
  whenVisible(ctx, el, () => {
    ctx.opts
      .resolveFile(f.sha256, f.name)
      .then(use)
      .catch(() => unavailable(ctx, el, what));
  });
}

function unavailable(ctx: Ctx, el: HTMLElement, what: string): void {
  el.replaceChildren(
    viewerNote(ctx.doc, `Can't load this ${what === "PDF" ? what : what.toLowerCase()} right now. Try again later.`, "cz-unavailable"),
  );
}

export function isFileRef(v: unknown): v is FileRef {
  return typeof v === "object" && v !== null && typeof (v as FileRef).sha256 === "string";
}

/** A picture's file; a drawing also has its words, and can say what is joined in it. */
type PictureFile = FileRef & { drawingAlt?: string; joins?: () => Promise<string> };

/** An image, preview first when there is one; a tap opens it over the page, or its link where the host has no place for that. One that can't be drawn shows as its file. */
export function image(ctx: Ctx, f: PictureFile, alt: string): HTMLElement {
  const area = h(ctx.doc, "div", { class: "cz-pick-area cz-image" });
  const img = h(ctx.doc, "img", { attrs: { alt: alt || f.name, loading: "lazy", decoding: "async" } });
  keepPictureSpace(img, f);
  area.appendChild(img);
  let full = "";
  const broken = () => {
    const note = viewerNote(ctx.doc, "This picture can't be shown. Its file may be damaged or not a picture.", "cz-unavailable");
    area.replaceChildren(note, fileCard(ctx, f));
  };
  // Only the full picture counts: it replaces a preview that fails.
  img.addEventListener("error", () => {
    if (full && img.getAttribute("src") === full) broken();
  });
  img.addEventListener("load", () => {
    // From here on something is drawn, and must not be stretched to what the post says.
    img.style.aspectRatio = "";
    if (!full || img.getAttribute("src") !== full) return;
    // What the post says of its size only kept its place: the picture itself knows.
    dropPictureSpace(img);
  });
  const openFull = () => full && openLink(ctx, full);
  const { opener } = ctx;
  const open = () => {
    if (area.closest(".cz-picking")) return;
    if (opener) opener.open(area, openFull);
    else openFull();
  };
  if (opener) {
    opener.add(area, f);
    opensPicture(img, alt || f.name, open);
  } else img.addEventListener("click", open);
  whenVisible(ctx, area, () => {
    opener?.prepare();
    // A drawing says itself what is wrong with it: the file store did answer.
    const fail = (e?: unknown) =>
      e instanceof Error && e.name === "DrawingError"
        ? area.replaceChildren(viewerNote(ctx.doc, e.message, "cz-unavailable"))
        : unavailable(ctx, area, "Image");
    if (f.preview_sha256) {
      ctx.opts
        .resolveFile(f.preview_sha256)
        .then((u) => {
          if (!full) img.src = u;
        })
        .catch(() => undefined);
    }
    f.joins?.().then(
      (joins) => {
        if (!joins) return;
        const said = PICTURES.joined(alt || f.name, joins);
        if (opener) img.setAttribute("aria-label", PICTURES.open(said));
        else img.alt = said;
      },
      () => undefined,
    );
    ctx.opts
      .resolveFile(f.sha256, f.name)
      .then((u) => {
        full = u;
        img.dataset.full = u;
        if (!f.preview_sha256 || !img.getAttribute("src")) {
          img.src = u;
          return;
        }
        // Swap to the full image once it has loaded, so the preview stays until then.
        const pre = new (ctx.doc.defaultView?.Image ?? Image)();
        pre.onload = () => {
          img.src = u;
        };
        pre.onerror = () => {
          if (!img.naturalWidth) broken();
        };
        pre.src = u;
      })
      .catch(fail);
  });
  return area;
}

/** Takes the player away until the video is opened, and gives it back where that can't be. */
function opens(ctx: Ctx, wrap: HTMLElement, v: HTMLVideoElement, f: FileRef): Node {
  const { opener } = ctx;
  if (!opener) return v;
  opener.add(wrap, f);
  whenVisible(ctx, wrap, () => opener.prepare());
  return opensVideo(v, f.name, (without) => {
    if (!wrap.closest(".cz-picking")) opener.open(wrap, without);
  });
}

/** A video's player, or its first frame that opens it, with a button under it that saves the file. */
export function video(ctx: Ctx, f: FileRef): HTMLElement {
  const wrap = h(ctx.doc, "div", { class: "cz-video-wrap" });
  const v = h(ctx.doc, "video", { attrs: { controls: "", playsinline: "", preload: "metadata" } });
  v.setAttribute("aria-label", f.name);
  // Never drawn larger than it is.
  v.addEventListener("loadedmetadata", () => {
    if (v.videoWidth) v.style.maxWidth = `${v.videoWidth}px`;
  });
  const { btn, status } = fileButton(ctx, f, "Download");
  btn.setAttribute("aria-label", `Download ${f.name}`);
  const size = h(ctx.doc, "span", { class: "cz-file-meta", text: fileSize(f.size) });
  wrap.append(opens(ctx, wrap, v, f), h(ctx.doc, "div", { class: "cz-video-bar" }, status, size, btn));
  resolveWhenVisible(ctx, wrap, f, "Video", (u) => {
    v.src = u;
  });
  return wrap;
}

export function downloadFile(doc: Document, url: string, name: string): void {
  const link = doc.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
}

/** A button that opens or downloads the file, and the place where it says that it couldn't. */
function fileButton(ctx: Ctx, f: FileRef, text: string): { btn: HTMLButtonElement; status: HTMLElement } {
  const btn = h(ctx.doc, "button", { class: "cz-button", text, attrs: { lang: "en", type: "button" } });
  const status = h(ctx.doc, "span", { class: "cz-file-status", attrs: { lang: "en", role: "status" } });
  btn.addEventListener("click", () => {
    status.textContent = "";
    ctx.opts.resolveFile(f.sha256, f.name).then(
      (u) => (ctx.opts.openLink ? openLink(ctx, u) : downloadFile(ctx.doc, u, f.name)),
      () => {
        status.textContent = "File unavailable. Try again later.";
      },
    );
  });
  return { btn, status };
}

/** A card with the file's name, kind and size and a button to open or download it. */
export function fileCard(ctx: Ctx, f: FileRef): HTMLElement {
  const isPdf = f.type === "application/pdf";
  // Where the app opens files itself (the phone) a PDF opens; in a browser every file downloads, and the button says so.
  const opens = isPdf && !!ctx.opts.openLink;
  const { btn, status } = fileButton(ctx, f, opens ? "Open PDF" : "Download");
  return h(
    ctx.doc,
    "div",
    { class: "cz-file" },
    h(ctx.doc, "span", { class: "cz-file-icon", text: isPdf ? "PDF" : "FILE", attrs: { "aria-hidden": "true" } }),
    h(
      ctx.doc,
      "span",
      { class: "cz-file-info" },
      h(ctx.doc, "strong", { class: "cz-file-name", text: f.name }),
      h(ctx.doc, "span", { class: "cz-file-meta", text: `${fileKind(f)} · ${fileSize(f.size)}` }),
    ),
    btn,
    status,
  );
}

/** Lets a web page fill the screen or puts it back. Its place in the post is held meanwhile, so leaving returns to where the reader was. */
function fillScreen(box: HTMLElement, on: boolean) {
  const hold = box.previousElementSibling;
  if (on) {
    const held = h(box.ownerDocument, "div", { class: "cz-page-hold" });
    held.style.height = `${box.getBoundingClientRect().height}px`;
    box.before(held);
  }
  box.classList.toggle("cz-fullscreen", on);
  if (!on && hold?.classList.contains("cz-page-hold")) hold.remove();
}

function setPageDocument(ctx: Ctx, frame: HTMLIFrameElement, title: string, srcdoc: string) {
  // Attributes are set before the frame is in the page or has content.
  frame.setAttribute("sandbox", "allow-scripts");
  frame.setAttribute("referrerpolicy", "no-referrer");
  frame.setAttribute("title", title);
  if (ctx.opts.pageFrame) {
    sendPage(ctx, frame, srcdoc);
    frame.setAttribute("src", ctx.opts.pageFrame);
  } else {
    onePage(frame);
    frame.setAttribute("srcdoc", srcdoc);
  }
}

function sendPictures(ctx: Ctx, f: FileRef, post: ReturnType<typeof connectPage>, closed: () => boolean) {
  const pictures = f.block?.pictures;
  if (pictures?.length) {
    const stop = new AbortController();
    ctx.cleanups.push(() => stop.abort());
    void Promise.all(
      pictures.slice(0, 10).map(async ({ sha256, name }) => {
        const own = ctx.opts.localFile?.(sha256);
        if (own) return { sha256, name, blob: own };
        try {
          const res = await fetch(await ctx.opts.resolveFile(sha256, name), { signal: stop.signal });
          if (res.ok) return { sha256, name, blob: await res.blob() };
        } catch {
          /* Missing pictures keep their alternative text. */
        }
        return null;
      }),
    ).then((items) => {
      if (!closed()) post({ pictures: items.filter(Boolean) });
    });
  }
}

/**
 * An agent's webpage, drawn in the page as its author made it and as tall as what it shows (lazy/inpage.ts).
 * It stays locked in: sandbox="allow-scripts" without allow-same-origin (no access to the app or its login), a CSP
 * that blocks all network use, and no referrer. The page's own inline scripts run under that CSP: in a srcdoc where
 * the host allows inline scripts, else in the host's empty frame document (pageFrame).
 */
export function webpage(ctx: Ctx, f: FileRef, title: string): HTMLElement {
  const wrap = h(ctx.doc, "div", { class: "cz-page cz-pick-area cz-measuring" });
  const loading = viewerNote(ctx.doc, "Loading page…", "cz-loading");
  const overlay = h(ctx.doc, "div", { class: "cz-overlay", attrs: { "aria-hidden": "true" } });
  wrap.append(loading, overlay);
  const full = h(ctx.doc, "button", {
    class: "cz-button cz-fullscreen-btn",
    text: "Full screen",
    attrs: { lang: "en", type: "button", "aria-pressed": "false" },
  });
  let page: InPage | undefined;
  const setFull = (on: boolean) => {
    fillScreen(box, on);
    full.textContent = on ? "Exit full screen" : "Full screen";
    full.setAttribute("aria-pressed", String(on));
    page?.full(on);
  };
  full.addEventListener("click", () => setFull(!box.classList.contains("cz-fullscreen")));
  // Esc only leaves full screen: caught first, so the host's own Esc (back) never sees it.
  const onKey = (e: KeyboardEvent) => {
    if (e.key !== "Escape" || !box.classList.contains("cz-fullscreen")) return;
    e.preventDefault();
    e.stopPropagation();
    setFull(false);
  };
  ctx.doc.addEventListener("keydown", onKey, true);
  ctx.cleanups.push(() => ctx.doc.removeEventListener("keydown", onKey, true));
  // The line under the page shows only where Full screen helps.
  const line = h(ctx.doc, "div", { class: "cz-page-line", attrs: { hidden: "" } }, full);
  const box = h(ctx.doc, "div", { class: "cz-webpage" }, wrap, line);
  if (f.block) line.remove();
  // A print dialog takes its snapshot without waiting for a fetch in beforeprint.
  const place = () => {
    const frame = ctx.doc.createElement("iframe");
    // Register cleanup before the fetch: the reader may leave while it is in flight.
    const post = connectPage(ctx, frame, (data) => page?.say(data));
    // Without the part that follows the page it keeps a fixed height and the browser's plain look.
    const part = loadInPage().catch(() => undefined);
    // A post closed while its page was on the way gets no page.
    let closed = false;
    ctx.cleanups.push(() => (closed = true));
    const inline = ctx.opts.inlineHtml?.[f.sha256];
    Promise.all([typeof inline === "string" ? inline : readText(ctx, f), part])
      .then(([html, mod]) => {
        if (closed) return;
        page = mod?.inPage({
          doc: ctx.doc,
          wrap,
          ...(f.block ? { maxHeight: ctx.opts.blockHeight ?? 4000, block: { paper: keepsPaper(html) } } : {}),
          frame,
          line,
          full,
          post,
          cleanups: ctx.cleanups,
          ...(ctx.opts.pages?.scroller ? { scroller: ctx.opts.pages.scroller } : {}),
        });
        const srcdoc = sandboxSrcdoc(html, page?.css(), !!f.block && ctx.opts.staticBlocks);
        setPageDocument(ctx, frame, title || f.name, srcdoc);
        wrap.append(frame);
        sendPictures(ctx, f, post, () => closed);
        if (page) page.placed();
        else {
          line.hidden = false;
          loading.remove();
          wrap.classList.remove("cz-measuring");
        }
        const note = ctx.opts.pageNote?.(html);
        if (note) box.append(viewerNote(ctx.doc, note));
      })
      .catch(() => {
        loading.className = "cz-unavailable";
        loading.textContent = "Can't load this page right now. Try again later.";
      });
  };
  if (f.block) place();
  else whenVisible(ctx, wrap, place);
  return box;
}

/** A plain file attachment, drawn by its type. */
export function plainFile(ctx: Ctx, f: PictureFile): HTMLElement {
  switch (f.type) {
    case "image/webp":
    case "image/jpeg":
    case "image/png":
      return image(ctx, f, f.drawingAlt || f.name);
    case "video/mp4":
      return video(ctx, f);
    case "text/html":
      return webpage(ctx, f, f.name);
    default:
      return textFile(ctx, f, tableFile(ctx, f, fileCard(ctx, f)));
  }
}
