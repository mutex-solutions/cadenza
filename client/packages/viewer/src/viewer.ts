import { renderBlock } from "./blocks/renderBlock.ts";
import { h } from "./dom.ts";
import { strip } from "./strip.ts";
import { plainFile } from "./media.ts";
import { PostOpener } from "./opener.ts";
import { isPaged, PagedSection, pageMoves } from "./paged.ts";
import { placeAfter } from "./place.ts";
import { MarkerLayer, spotFor } from "./spots.ts";
import { injectStyles } from "./styles.ts";
import { prepareMarkdownTables, watchTableScroll } from "./table-scroll.ts";
import type { AttachmentView, Ctx, PostViewer, Spot, View, ViewerOptions, ViewSlot } from "./types.ts";

export const VERSION = "0.1.0";

function isView(v: unknown): v is View {
  return typeof v === "object" && v !== null && Array.isArray((v as View).slots);
}

function drawAttachment(ctx: Ctx, att: AttachmentView, paged?: PagedSection[]): HTMLElement {
  const d = ctx.doc;
  const section = h(d, "section", { class: "cz-attachment", attrs: { "data-index": String(att.index ?? ctx.index) } });
  if (att.file) {
    section.dataset.file = att.file.type;
    section.append(plainFile(ctx, att.file));
    return section;
  }
  const view = att.data;
  if (!isView(view)) {
    section.append(h(d, "p", { class: "cz-unavailable", text: "This attachment can't be shown." }));
    return section;
  }
  section.dataset.template = view.template;
  for (const slot of view.slots as ViewSlot[]) {
    const el = h(d, "div", { class: "cz-slot", attrs: { "data-slot": slot.name, "data-block": String(slot.block) } });
    const label = slot.label || slot.name;
    el.append(h(d, "h3", { text: label }), renderBlock(ctx, slot));
    const cleanup = prepareMarkdownTables(el, label);
    if (cleanup) ctx.cleanups.push(cleanup);
    section.append(el);
  }
  if (paged && isPaged(ctx, view)) paged.push(new PagedSection(ctx, section, view));
  return section;
}

/** Draws one attachment on its own (no carousel, no spot picking). */
export function renderAttachment(att: AttachmentView, opts: ViewerOptions): HTMLElement {
  const doc = opts.document ?? document;
  const ctx: Ctx = { opts, doc, index: att.index ?? 0, cleanups: [] };
  const el = drawAttachment(ctx, att);
  el.classList.add("cz-root");
  return el;
}

/** What shows while you pick a spot: what to do, and Cancel. */
function pickBar(doc: Document, cancelBtn: HTMLElement): HTMLElement {
  return h(
    doc,
    "div",
    { class: "cz-pickbar", attrs: { role: "status" } },
    h(doc, "span", { text: "Tap the spot you want to comment on · Esc to cancel" }),
    cancelBtn,
  );
}

/** Draws every attachment into the track, and says which of them show as pages. */
function drawSections(track: HTMLElement, attachments: AttachmentView[], base: Omit<Ctx, "index">) {
  const paged: PagedSection[] = [];
  const sections = attachments.map((att, i) => {
    const s = drawAttachment({ ...base, index: att.index ?? i }, att, paged);
    s.setAttribute("aria-label", `Attachment ${i + 1} of ${attachments.length}`);
    track.append(s);
    return s;
  });
  if (sections.length > 1) base.cleanups.push(watchTableScroll(track, "Attachments"));
  return { sections, paged };
}

/** Shown on narrow screens only, by CSS. */
function navBar(doc: Document) {
  const prev = h(doc, "button", { text: "‹", attrs: { type: "button", "aria-label": "Previous attachment" } });
  const next = h(doc, "button", { text: "›", attrs: { type: "button", "aria-label": "Next attachment" } });
  const counter = h(doc, "span", { class: "cz-counter", attrs: { "aria-live": "polite" } });
  const nav = h(doc, "div", { class: "cz-nav" }, prev, counter, next);
  return { nav, prev, next, counter };
}

/** Draws a post's attachments into `container`, with spot picking and pinned-comment markers. */
export function renderPost(container: HTMLElement, attachments: AttachmentView[], opts: ViewerOptions): PostViewer {
  const doc = opts.document ?? container.ownerDocument;
  injectStyles(doc);
  const cleanups: (() => void)[] = [];
  const root = h(doc, "div", { class: "cz-root cz-post", attrs: { "data-count": String(attachments.length) } });

  const cancelBtn = h(doc, "button", { text: "Cancel", attrs: { type: "button" } });
  const pickbar = pickBar(doc, cancelBtn);

  const { nav, prev, next, counter } = navBar(doc);
  const track = h(doc, "div", { class: "cz-track" });
  root.append(pickbar, nav, track);

  const opener = opts.media && new PostOpener(doc, opts, opts.media);
  const { sections, paged } = drawSections(track, attachments, { opts, doc, cleanups, ...(opener ? { opener } : {}) });

  const files = strip(track, sections, (i) => {
    counter.textContent = sections.length ? `${i + 1} / ${sections.length}` : "";
    prev.disabled = i === 0;
    next.disabled = i >= sections.length - 1;
  });
  const show = files.show;
  prev.addEventListener("click", () => show(files.at() - 1));
  next.addEventListener("click", () => show(files.at() + 1));
  cleanups.push(files.stop);

  container.replaceChildren(root);

  let pending: ((s: Spot | null) => void) | null = null;
  let start: { x: number; y: number; target: Element } | null = null;
  // The click that follows the pointerup that finished a pick must not act (e.g. open the image).
  let swallowClick = false;

  const finish = (s: Spot | null) => {
    const p = pending;
    pending = null;
    start = null;
    root.classList.remove("cz-picking");
    p?.(s);
  };

  const point = (e: Event) => {
    const m = e as MouseEvent;
    return { x: m.clientX ?? 0, y: m.clientY ?? 0 };
  };
  const onDown = (e: Event) => {
    swallowClick = false;
    if (!pending || pickbar.contains(e.target as Node)) return;
    const p = point(e);
    start = { ...p, target: e.target as Element };
    e.preventDefault();
  };
  const onUp = (e: Event) => {
    if (!pending || !start || pickbar.contains(e.target as Node)) return;
    e.preventDefault();
    e.stopPropagation();
    const p = point(e);
    const spot = spotFor(doc, start.target, p.x, p.y, start);
    if (spot) {
      swallowClick = true;
      finish(spot);
    } else start = null;
  };
  const swallow = (e: Event) => {
    if ((pending || swallowClick) && !pickbar.contains(e.target as Node)) {
      swallowClick = false;
      e.preventDefault();
      e.stopPropagation();
    }
  };
  const onKey = (e: KeyboardEvent) => {
    if (pending && e.key === "Escape") finish(null);
  };
  root.addEventListener("pointerdown", onDown, true);
  root.addEventListener("pointerup", onUp, true);
  root.addEventListener("click", swallow, true);
  doc.addEventListener("keydown", onKey);
  cancelBtn.addEventListener("click", () => finish(null));

  const markers = new MarkerLayer(doc, root, sections, opts.onMarkerClick);
  return {
    element: root,
    placeAfter: (attachment, block) => placeAfter(doc, sections, attachment, block),
    pickSpot() {
      if (pending) finish(null);
      root.classList.add("cz-picking");
      return new Promise<Spot | null>((resolve) => {
        pending = resolve;
      });
    },
    cancelPick() {
      if (pending) finish(null);
    },
    setMarkers(list) {
      markers.set(list);
      opener?.setMarkers(list);
    },
    openFiles: (files, at, without) => opener?.openFiles(files, at, without),
    show,
    ...pageMoves(paged, sections, show),
    destroy() {
      if (pending) finish(null);
      opener?.destroy();
      for (const c of cleanups) c();
      cleanups.length = 0;
      root.removeEventListener("pointerdown", onDown, true);
      root.removeEventListener("pointerup", onUp, true);
      root.removeEventListener("click", swallow, true);
      doc.removeEventListener("keydown", onKey);
      container.replaceChildren();
    },
  };
}
