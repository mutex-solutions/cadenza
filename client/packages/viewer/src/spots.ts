import { clock } from "@cadenza/app-state";
import { clipChars } from "@cadenza/app-transport";
import type { CommentButtons } from "./comment-buttons.ts";
import { h, slotNamed } from "./dom.ts";
import type { Marker, MediaPlace, Spot } from "./types.ts";

/** A point where a pick started. */
export interface PickStart {
  x: number;
  y: number;
}

const round4 = (n: number) => Math.round(Math.min(1, Math.max(0, n)) * 10000) / 10000;

/** The minimum drag, in pixels, that picks an area rather than a point. */
const DRAG_PX = 8;

/** The longest quote kept with a spot. */
const QUOTE_MAX = 200;

const attachmentOf = (el: Element): number | undefined => {
  const a = el.closest<HTMLElement>(".cz-attachment");
  return a ? Number(a.dataset.index) : undefined;
};

/** Fills in a point or area on an image, or returns false when target is not on one. */
function pickArea(spot: Spot, target: Element, x: number, y: number, s: PickStart): boolean {
  const area = target.closest<HTMLElement>(".cz-pick-area");
  if (!area) return false;
  const r = area.getBoundingClientRect();
  if (r.width <= 0 || r.height <= 0) return false;
  const fx = (n: number) => (n - r.left) / r.width;
  const fy = (n: number) => (n - r.top) / r.height;
  if (Math.hypot(x - s.x, y - s.y) > DRAG_PX) {
    const x0 = round4(fx(Math.min(x, s.x)));
    const y0 = round4(fy(Math.min(y, s.y)));
    spot.x = x0;
    spot.y = y0;
    spot.w = round4(fx(Math.max(x, s.x)) - x0);
    spot.h = round4(fy(Math.max(y, s.y)) - y0);
  } else {
    spot.x = round4(fx(x));
    spot.y = round4(fy(y));
  }
  const item = area.closest<HTMLElement>(".cz-gallery-item");
  if (item) {
    const cap = item.querySelector("figcaption")?.textContent;
    spot.quote = `Image ${item.dataset.item}${cap ? `: ${cap}` : ""}`;
  }
  return true;
}

/** How big a picture is inside the area its spots count in: the same, except for a before and after pair. */
function frameOf(el: HTMLElement | undefined): { x: number; y: number; w: number; h: number } {
  const area = el?.closest<HTMLElement>(".cz-pick-area")?.getBoundingClientRect();
  const img = el?.querySelector("img")?.getBoundingClientRect();
  if (!area || !img || !(area.width * area.height * img.width * img.height)) return { x: 0, y: 0, w: 1, h: 1 };
  return {
    x: (img.left - area.left) / area.width,
    y: (img.top - area.top) / area.height,
    w: img.width / area.width,
    h: img.height / area.height,
  };
}

/** A place on the picture el shows, as a spot in its area on the page. */
export function fromPicture(el: HTMLElement | undefined, p: MediaPlace): MediaPlace {
  if (p.x === undefined || p.y === undefined) return p;
  const f = frameOf(el);
  const [x, y] = [round4(f.x + p.x * f.w), round4(f.y + p.y * f.h)];
  return p.w === undefined || p.h === undefined ? { x, y } : { x, y, w: round4(p.w * f.w), h: round4(p.h * f.h) };
}

/** The other way: where on the picture itself a spot of the page is. */
export function onPicture(el: HTMLElement | undefined, s: Spot): MediaPlace {
  if (s.time_ms !== undefined) return { time_ms: s.time_ms };
  if (s.x === undefined || s.y === undefined) return {};
  const f = frameOf(el);
  const [x, y] = [round4((s.x - f.x) / f.w), round4((s.y - f.y) / f.h)];
  return s.w === undefined || s.h === undefined ? { x, y } : { x, y, w: round4(s.w / f.w), h: round4(s.h / f.h) };
}

/** The words of an element as the author wrote them, without the pins, comment buttons and a chart's or diagram's words the viewer put among them. */
function ownWords(el: Element | null): string {
  const copy = el?.cloneNode(true) as Element | undefined;
  for (const added of Array.from(copy?.querySelectorAll(".cz-marker,.cz-comment,.cz-chart-words") ?? [])) added.remove();
  return copy?.textContent ?? "";
}

const lineQuote = (line: Element) => clipChars(ownWords(line.querySelector(".cz-line-text")), QUOTE_MAX);

/**
 * The spot a pick from `s` to (x, y) on `target` points at: a code line, an image point or area, a video moment,
 * or a block with its selected (or first) text. Null outside any attachment.
 */
export function spotFor(doc: Document, target: Element, x: number, y: number, s: PickStart): Spot | null {
  const attachment = attachmentOf(target);
  if (attachment === undefined) return null;
  const spot: Spot = { attachment };
  const slot = target.closest<HTMLElement>(".cz-slot");
  if (slot?.dataset.slot) spot.block = slot.dataset.slot;
  const scope = slot ?? target.closest(".cz-attachment");
  if (!scope) return null;

  const line = target.closest<HTMLElement>(".cz-line");
  if (line?.dataset.line && line.dataset.line !== "undefined") {
    spot.line = Number(line.dataset.line);
    spot.side = line.dataset.side ?? "new";
    if (line.dataset.file) spot.file = line.dataset.file;
    spot.quote = lineQuote(line);
    return spot;
  }
  if (pickArea(spot, target, x, y, s)) return spot;
  const v = scope.querySelector("video");
  if (v) {
    spot.time_ms = Math.round((v.currentTime || 0) * 1000);
    return spot;
  }
  if (slot) {
    const sel = doc.getSelection?.();
    const selected = sel && !sel.isCollapsed && sel.anchorNode && slot.contains(sel.anchorNode) ? sel.toString().trim() : "";
    const words = () => ownWords(slot.querySelector(":scope > :not(h3,.cz-marker,.cz-comment,.cz-comment-line)"));
    const text = selected || words().replace(/\s+/g, " ").trim();
    if (text) spot.quote = clipChars(text, QUOTE_MAX);
  }
  return spot;
}

/** Draws pinned-comment markers on a post's attachment sections. */
export class MarkerLayer {
  private readonly doc: Document;
  private readonly root: HTMLElement;
  private readonly sections: HTMLElement[];
  private readonly onClick: ((id: string) => void) | undefined;
  private readonly buttons: CommentButtons | undefined;

  /** buttons: a part's comment button, where it has one, stands for the comments on the part as a whole. */
  constructor(
    doc: Document,
    root: HTMLElement,
    sections: HTMLElement[],
    onClick: ((id: string) => void) | undefined,
    buttons?: CommentButtons,
  ) {
    this.doc = doc;
    this.root = root;
    this.sections = sections;
    this.onClick = onClick;
    this.buttons = buttons;
  }

  private button(m: Marker, extra = ""): HTMLButtonElement {
    const b = h(this.doc, "button", {
      class: `cz-marker ${extra}`.trim(),
      text: m.label,
      attrs: { lang: "en", type: "button", "aria-label": `Comment ${m.label}`, "data-marker": m.id },
    });
    b.addEventListener("click", (e) => {
      e.stopPropagation();
      this.onClick?.(m.id);
    });
    return b;
  }

  set(markers: Marker[]): void {
    for (const el of Array.from(this.root.querySelectorAll(".cz-marker, .cz-pin-rect, .cz-chips"))) el.remove();
    for (const m of markers) this.place(m);
    this.buttons?.count(markers);
  }

  private place(m: Marker): void {
    const s = m.spot;
    const section = this.sections.find((x) => Number(x.dataset.index) === s.attachment);
    if (!section) return;
    const slot = s.block ? slotNamed(section, s.block) : null;
    const scope: HTMLElement = slot ?? section;
    if (this.onLine(m, scope) || this.onImage(m, scope) || this.onVideo(m, scope) || this.buttons?.has(s)) return;
    // On the version as a whole: it is with the replies, and a pin at the first part would only seem to be about that.
    if (!slot && section.querySelector(".cz-slot")) return;
    const label = slot?.querySelector(":scope > h3");
    if (label) label.append(this.button(m));
    else scope.prepend(this.button(m));
  }

  private onLine(m: Marker, scope: HTMLElement): boolean {
    const s = m.spot;
    if (s.line === undefined) return false;
    // Another server may send anything as the line.
    const line = Number(s.line);
    // Every file of a diff has such a line. Without the file, the words say which it is where they fit only one.
    const rows = Array.from(
      scope.querySelectorAll<HTMLElement>(`.cz-line[data-line="${line}"][data-side="${s.side === "old" ? "old" : "new"}"]`),
    );
    const inFile = s.file ? rows.filter((r) => r.dataset.file === s.file) : rows;
    const said = inFile.length > 1 ? inFile.filter((r) => lineQuote(r) === s.quote) : inFile;
    const row = (s.file || said.length === 1 ? said[0] : undefined) ?? inFile[0] ?? scope.querySelector(`.cz-line[data-line="${line}"]`);
    const cell = row?.querySelector(".cz-line-text");
    if (!cell) return false;
    cell.append(this.button(m));
    return true;
  }

  private onImage(m: Marker, scope: HTMLElement): boolean {
    const s = m.spot;
    if (s.x === undefined || s.y === undefined) return false;
    let area = scope.querySelector<HTMLElement>(".cz-pick-area");
    const item = /^Image (\d+)/.exec(s.quote ?? "");
    if (item) area = scope.querySelector<HTMLElement>(`.cz-gallery-item[data-item="${item[1]}"] .cz-pick-area`) ?? area;
    if (!area) return false;
    // A spot that says it lies beyond the picture is shown at its edge.
    const [x, y] = [round4(s.x), round4(s.y)];
    const at = { left: `${x * 100}%`, top: `${y * 100}%` };
    if (s.w !== undefined && s.h !== undefined) {
      const rect = h(this.doc, "div", { class: "cz-pin-rect" });
      Object.assign(rect.style, { ...at, width: `${Math.min(s.w, 1 - x) * 100}%`, height: `${Math.min(s.h, 1 - y) * 100}%` });
      area.append(rect);
    }
    const pin = this.button(m, "cz-pin");
    Object.assign(pin.style, at);
    area.append(pin);
    return true;
  }

  private onVideo(m: Marker, scope: HTMLElement): boolean {
    const s = m.spot;
    if (s.time_ms === undefined) return false;
    const v = scope.querySelector("video");
    const wrap = v?.closest(".cz-video-wrap");
    if (!v || !wrap) return false;
    let chips = wrap.nextElementSibling;
    if (!chips?.classList.contains("cz-chips")) {
      chips = h(this.doc, "div", { class: "cz-chips" });
      wrap.after(chips);
    }
    const chip = this.button(m);
    chip.textContent = `${m.label} · ${clock(s.time_ms)}`;
    chip.addEventListener("click", () => {
      v.currentTime = (s.time_ms ?? 0) / 1000;
    });
    chips.append(chip);
    return true;
  }
}
