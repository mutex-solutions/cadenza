/** The fixed parts of an opened picture's window: its buttons and lines. */
import { PICTURES } from "@cadenza/strings";
import { h } from "../dom.ts";
import type { MediaItem } from "../types.ts";
import { icon, type Sign } from "./media-icons.ts";

const button = (doc: Document, cls: string, text = "", name = "") =>
  h(doc, "button", { class: cls, text, attrs: { type: "button", ...(name ? { "aria-label": name } : {}) } });

function iconButton(doc: Document, cls: string, sign: Sign, name: string): HTMLButtonElement {
  const b = button(doc, cls, "", name);
  b.append(icon(doc, sign));
  return b;
}

/** Builds the window. Every part is made once, so that a change never takes the focus away. */
export function windowParts(doc: Document, acts: HTMLElement) {
  const p = {
    count: h(doc, "b"),
    about: h(doc, "span"),
    close: iconButton(doc, "cz-over-x", "close", PICTURES.close),
    barWhole: button(doc, "", PICTURES.wholePicture),
    barCancel: button(doc, "", PICTURES.cancel),
    stage: h(doc, "div", { class: "cz-over-stage" }),
    prev: iconButton(doc, "cz-over-nav cz-over-prev", "previous", PICTURES.previous),
    next: iconButton(doc, "cz-over-nav cz-over-next", "next", PICTURES.next),
    smaller: button(doc, "", "−", PICTURES.smaller),
    fit: button(doc, "cz-over-fit", PICTURES.fit),
    larger: button(doc, "", "+", PICTURES.larger),
    chip: button(doc, "cz-over-chip", PICTURES.fit),
    caption: h(doc, "div", { class: "cz-over-cap" }),
    say: h(doc, "p", { class: "cz-over-say", attrs: { role: "status" } }),
    /** Speaks which one it is after a change. */
    spoken: h(doc, "p", { class: "cz-visually-hidden", attrs: { role: "status" } }),
  };
  // In the place of the title, so that the picture stays where it is.
  const bar = h(
    doc,
    "div",
    { class: "cz-over-bar" },
    h(doc, "span", { text: PICTURES.tapSpot, attrs: { role: "status" } }),
    p.barWhole,
    p.barCancel,
  );
  const zoom = h(doc, "div", { class: "cz-over-zoom" }, p.smaller, p.fit, p.larger);
  const head = h(doc, "div", { class: "cz-over-head" }, p.count, p.about, zoom, p.close);
  const box = h(
    doc,
    "div",
    { class: "cz-over-box", attrs: { role: "dialog", "aria-modal": "true", tabindex: "-1" } },
    head,
    bar,
    p.stage,
    h(doc, "div", { class: "cz-over-mid" }, p.prev, p.next, p.chip),
    p.caption,
    p.say,
    acts,
    p.spoken,
  );
  return { ...p, head, bar, zoom, box, over: h(doc, "div", { class: "cz-root cz-over" }, box) };
}
export type WindowParts = ReturnType<typeof windowParts>;

/** A pin at a place of the picture, and the area it stands for. */
export function pinAt(
  doc: Document,
  label: string,
  at: { x: number; y: number; w?: number; h?: number },
  press?: () => void,
): HTMLElement[] {
  const cls = press ? "" : " cz-new";
  const place = { left: `${at.x * 100}%`, top: `${at.y * 100}%` };
  const pin = press
    ? button(doc, "cz-marker cz-pin", label, `Comment ${label}`)
    : h(doc, "span", { class: `cz-marker cz-pin${cls}`, text: label });
  // The styles keep it whole at the edges.
  pin.style.setProperty("--x", place.left);
  pin.style.setProperty("--y", place.top);
  if (press) pin.addEventListener("click", press);
  if (at.w === undefined || at.h === undefined) return [pin];
  const rect = h(doc, "div", { class: `cz-pin-rect${cls}` });
  Object.assign(rect.style, place, { width: `${at.w * 100}%`, height: `${at.h * 100}%` });
  return [rect, pin];
}

/** A comment on a moment of a video. */
export function momentChip(doc: Document, label: string, at: string, press: () => void): HTMLElement {
  const chip = button(doc, "cz-marker", `${label} · ${at}`, `Comment ${label}`);
  chip.addEventListener("click", press);
  return chip;
}

/** What stands where a picture or video would be that can't be loaded. */
export function goneNote(doc: Document, video: boolean, others: boolean, again: HTMLElement): HTMLElement {
  const title = h(doc, "b", { text: video ? PICTURES.goneVideo : PICTURES.gone });
  const why = `${PICTURES.goneWhy}${others ? ` ${PICTURES.othersOpen}` : ""}`;
  return h(doc, "div", { class: "cz-over-note", attrs: { role: "alert" } }, title, h(doc, "span", { text: why }), again);
}

/** The picture as the page shows it. It may have a description of its own there, for who can't see it. */
export const onPage = ({ el }: MediaItem): HTMLImageElement | null | undefined =>
  el instanceof HTMLImageElement ? el : el?.querySelector("img");
