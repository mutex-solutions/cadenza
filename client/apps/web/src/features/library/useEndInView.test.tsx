// Whether the last row counts as in sight, for each kind of row: they end with more or less room below their words.
import { cleanup, render } from "@testing-library/react";
import { useRef } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { useEndInView } from "./useEndInView.ts";

function List({ html, away }: { html: string; away: boolean }) {
  const list = useRef<HTMLDivElement>(null);
  useEndInView(list, false, away);
  return <div ref={list} dangerouslySetInnerHTML={{ __html: html }} />;
}

afterEach(() => {
  cleanup();
  document.documentElement.style.fontSize = "";
  vi.restoreAllMocks();
  Reflect.deleteProperty(Element.prototype, "scrollIntoView");
});

/** The row, its last line of words, and the room below that line in rem. */
const kinds = [
  ["a row of the page", '<div class="lrow"><i class="facts" data-last></i></div>', 0.75],
  ["a row of the page beside a picture", '<div class="lrow"><i class="facts" data-last></i></div>', 1.06],
  ["a row that waits", '<div class="lrow"><i class="facts"></i><i class="meta" data-last></i></div>', 0.75],
  ["a row of the sidebar", '<div class="lrow"><i class="facts" data-last></i></div>', 0.4375],
  ["an archived row", '<div class="lrow"><i class="facts"></i><div class="archby"><span data-last></span></div></div>', 0.875],
  ["the line of older sessions", '<button class="older-h"><span data-last></span></button>', 0.4],
  ["an old session", '<button class="sess-fold"><span class="sess-h" data-last></span></button>', 0.5],
  ["an old session with what waits", '<button class="sess-fold"><i class="sess-h"></i><i class="waits" data-last></i></button>', 0.5],
  ["a folded heading", '<button class="fold" data-last></button>', 0],
] as const;

for (const px of [14, 16, 32])
  it.each(kinds)(`%s is in sight as long as its words are, at ${px}px`, (_, html, room) => {
    document.documentElement.style.fontSize = `${px}px`;
    const back = vi.fn();
    Element.prototype.scrollIntoView = back;
    // How much of the last line of words is below the list's upper edge, in rem. Lines before it are out of sight.
    let shows = 0;
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
      const bottom = this.matches("[data-last]") ? shows : this.querySelector("[data-last]") ? shows + room : shows - 1;
      return { bottom: bottom * px } as DOMRect;
    });
    const goes = (part: number) => {
      shows = part;
      back.mockClear();
      const { unmount, rerender } = render(<List html={html} away />);
      rerender(<List html={html} away={false} />);
      unmount();
      return back.mock.calls.length > 0;
    };
    expect(goes(0.5), "half of the line").toBe(false);
    expect(goes(0.2), "the tails of its letters").toBe(true);
    expect(goes(-0.2), "only what is below the words").toBe(true);
  });
