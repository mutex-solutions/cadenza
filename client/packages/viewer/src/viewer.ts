import { partName } from "@cadenza/app-state";
import { renderBlock } from "./blocks/renderBlock.ts";
import { commentButtons } from "./comment-buttons.ts";
import { h, viewerNote } from "./dom.ts";
import { strip } from "./strip.ts";
import { plainFile, webpage } from "./media.ts";
import { PostOpener } from "./opener.ts";
import { isPaged, PagedSection, pageMoves } from "./paged.ts";
import { placeAfter } from "./place.ts";
import { SpotPicker } from "./picker.ts";
import { MarkerLayer } from "./spots.ts";
import { injectStyles } from "./styles.ts";
import { prepareMarkdownTables, watchTableScroll } from "./table-scroll.ts";
import type { AttachmentView, Ctx, PostViewer, View, ViewerOptions, ViewSlot } from "./types.ts";

export const VERSION = "0.1.0";

function isView(v: unknown): v is View {
  return typeof v === "object" && v !== null && Array.isArray((v as View).slots);
}

/** The letter of the nth part, from 0: A to Z, then AA. */
function letter(n: number): string {
  return (n < 26 ? "" : letter(Math.floor(n / 26) - 1)) + String.fromCharCode(65 + (n % 26));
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
    section.append(viewerNote(d, "This attachment can't be shown.", "cz-unavailable"));
    return section;
  }
  section.dataset.template = view.template;
  for (const [n, slot] of (view.slots as ViewSlot[]).entries()) {
    const el = h(d, "div", { class: "cz-slot", attrs: { "data-slot": slot.name, "data-block": String(slot.block) } });
    const label = partName(slot);
    el.append(h(d, "h3", { text: label, attrs: { "data-letter": letter(n) } }), renderBlock(ctx, slot));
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

/** Draws every attachment into the track, and says which of them show as pages. */
function drawSections(track: HTMLElement, attachments: AttachmentView[], base: Omit<Ctx, "index">) {
  const paged: PagedSection[] = [];
  const sections = attachments.map((att, i) => {
    const s = drawAttachment({ ...base, index: att.index ?? i }, att, paged);
    s.setAttribute("aria-label", `Attachment ${i + 1} of ${attachments.length}`);
    track.append(s);
    return s;
  });
  // The phone counts through all of a post's attachments.
  track.querySelectorAll<HTMLElement>(".cz-slot > h3").forEach((el, n) => (el.dataset.postLetter = letter(n)));
  if (sections.length > 1) base.cleanups.push(watchTableScroll(track, "Attachments"));
  return { sections, paged };
}

/** Shown on narrow screens only, by CSS. */
function navBar(doc: Document) {
  const prev = h(doc, "button", { text: "‹", attrs: { type: "button", "aria-label": "Previous attachment" } });
  const next = h(doc, "button", { text: "›", attrs: { type: "button", "aria-label": "Next attachment" } });
  const counter = h(doc, "span", { class: "cz-counter", attrs: { "aria-live": "polite" } });
  const nav = h(doc, "div", { class: "cz-nav", attrs: { lang: "en" } }, prev, counter, next);
  return { nav, prev, next, counter };
}

// Use the same frame for a block in a note and one in a template. A redraw needs the original markers back.
function placeBlocks(attachments: AttachmentView[], ctx: Omit<Ctx, "index">): AttachmentView[] {
  const root = ctx.opts.blockRoot;
  if (!root || !attachments.some((a) => a.file?.block)) return attachments;
  const markers = [...root.querySelectorAll<HTMLElement>("[data-cz-block], img[data-file], img[src]")];
  return attachments.filter(({ file, index }) => {
    if (!file?.block) return true;
    const at = markers.findIndex((el) => {
      const ref = el.dataset.czBlock ?? el.dataset.file ?? el.getAttribute("src");
      return ref === file.sha256 || ref === `cadenza-file:${file.sha256}` || ref === file.name;
    });
    if (at < 0) return true;
    const [marker] = markers.splice(at, 1);
    if (!marker) return true;
    const frame = webpage({ ...ctx, index }, file, marker.getAttribute("alt") || file.block.title || file.block.name);
    frame.classList.add("cz-root");
    marker.replaceWith(frame);
    ctx.cleanups.push(() => frame.replaceWith(marker));
    return false;
  });
}

/** Draws a post's attachments into `container`, with spot picking and pinned-comment markers. */
export function renderPost(container: HTMLElement, attachments: AttachmentView[], opts: ViewerOptions): PostViewer {
  const doc = opts.document ?? container.ownerDocument;
  injectStyles(doc);
  const cleanups: (() => void)[] = [];
  attachments = placeBlocks(attachments, { opts, doc, cleanups });
  const root = h(doc, "div", { class: "cz-root cz-post", attrs: { "data-count": String(attachments.length) } });

  const { nav, prev, next, counter } = navBar(doc);
  const track = h(doc, "div", { class: "cz-track" });
  const picker = new SpotPicker(doc, root);
  root.append(picker.bar, nav, track);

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

  const buttons = commentButtons(doc, sections, attachments, opts.comments);
  const markers = new MarkerLayer(doc, root, sections, opts.onMarkerClick, buttons);
  return {
    element: root,
    placeAfter: (attachment, block, page) => placeAfter(doc, sections, attachment, block, page),
    countQuestions: (counts) => paged[0]?.countQuestions(counts),
    pickSpot: () => picker.pick(),
    cancelPick: () => picker.cancel(),
    setMarkers(list) {
      markers.set(list);
      opener?.setMarkers(list);
    },
    countHeadings: (counts) => buttons?.headings?.show(counts),
    openFiles: (files, at, without) => opener?.openFiles(files, at, without),
    show,
    ...pageMoves(paged, sections, show),
    destroy() {
      picker.stop();
      opener?.destroy();
      for (const c of cleanups) c();
      cleanups.length = 0;
      container.replaceChildren();
    },
  };
}
