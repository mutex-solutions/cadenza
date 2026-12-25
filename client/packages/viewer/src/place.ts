// The box after a part of a post, where the app puts a question the agent asks about that part.
import { h } from "./dom.ts";

export function placeAfter(doc: Document, sections: readonly HTMLElement[], attachment: number, block?: string): HTMLElement | null {
  const section = sections.find((s) => Number(s.dataset.index) === attachment);
  if (!section) return null;
  // Compared as text: a slot's name comes from the agent and never goes into a selector.
  const child = (cls: string) => [...section.querySelectorAll<HTMLElement>(`.${cls}`)].find((el) => el.dataset.slot === block);
  const part = block === undefined ? section : child("cz-slot");
  if (!part) return null;
  const have = child("cz-place");
  if (have) return have;
  const box = h(doc, "div", { class: "cz-place" });
  if (block === undefined) section.append(box);
  else {
    box.dataset.slot = block;
    part.after(box);
  }
  return box;
}
