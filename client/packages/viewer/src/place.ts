// One reusable question box per page, block or file.
import { h } from "./dom.ts";

export function placeAfter(
  doc: Document,
  sections: readonly HTMLElement[],
  attachment: number,
  block?: string,
  page?: string,
): HTMLElement | null {
  const section = sections.find((s) => Number(s.dataset.index) === attachment);
  if (!section) return null;
  // Compared as text: a slot's name comes from the agent and never goes into a selector.
  const child = (cls: string) =>
    [...section.querySelectorAll<HTMLElement>(`.${cls}`)].find(
      (el) => el.dataset.slot === block && (cls !== "cz-place" || el.dataset.forPage === page),
    );
  const part = block === undefined ? section : child("cz-slot");
  if (!part) return null;
  const have = child("cz-place");
  if (have) return have;
  const box = h(doc, "div", { class: "cz-place", attrs: { lang: "en" } });
  if (block === undefined) {
    if (section.dataset.file === "text/html") section.prepend(box);
    else section.append(box);
  } else {
    box.dataset.slot = block;
    if (page) {
      box.dataset.forPage = page;
      part.before(box);
    } else part.after(box);
  }
  return box;
}
