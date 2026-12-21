import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { jumpSection } from "./sections.ts";

// A page laid out by hand: each element says where it is, the header stays put while the page scrolls.
const PAGE = `<div class="page-h" data-top="0" data-h="48" data-fixed></div>
<div id="col">
  <h1 tabindex="-1" data-top="60">Title</h1>
  <section class="cz-ask" data-top="120" data-h="200"><h3 data-top="130">Claude asks</h3><button>Send</button></section>
  <div class="sr-only"><h2 data-top="350">Not shown</h2></div>
  <h2 data-top="400">Why</h2>
  <section class="cz-attachment" data-top="900" data-h="500"><h2 data-top="910">Plan</h2></section>
  <section class="cz-attachment" data-top="1500" data-h="400"><img alt="" /></section>
  <div role="dialog"><h2 data-top="1700">Share</h2></div>
  <h3 data-top="2000">End</h3>
</div>`;

let scrollY = 0;
const scrollTo = vi.fn((to: ScrollToOptions) => {
  scrollY = to.top ?? 0;
});
const col = () => document.querySelector<HTMLElement>("#col");
const at = () => (document.activeElement as HTMLElement).dataset.top;

beforeEach(() => {
  scrollY = 0;
  scrollTo.mockClear();
  document.body.innerHTML = PAGE;
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    const top = Number(this.dataset.top ?? 0) - ("fixed" in this.dataset ? 0 : scrollY);
    return { top, bottom: top + Number(this.dataset.h ?? 24) } as DOMRect;
  });
  vi.spyOn(window, "scrollY", "get").mockImplementation(() => scrollY);
  vi.stubGlobal("scrollTo", scrollTo);
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

describe("]] and [[", () => {
  it("goes from the title to the card where an agent asks, under the header, with focus on it", () => {
    document.querySelector<HTMLElement>("h1")?.focus();
    expect(jumpSection(col(), 1)).toBe(true);
    const card = document.querySelector<HTMLElement>(".cz-ask");
    expect(document.activeElement).toBe(card);
    expect(card?.tabIndex).toBe(-1);
    expect(card?.hasAttribute("data-keystop")).toBe(true);
    // The header ends at 48; the stop sits 16 under it.
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 120 - 64, behavior: "instant" });
  });

  it("stops at each heading and each file without one, and skips what isn't shown", () => {
    document.querySelector<HTMLElement>("h1")?.focus();
    const seen: (string | undefined)[] = [];
    for (let i = 0; i < 6; i++) {
      jumpSection(col(), 1);
      seen.push(at());
    }
    // The card, Why, Plan (the heading, not its file), the file with no heading, End; then it stays on the last.
    expect(seen).toEqual(["120", "400", "910", "1500", "2000", "2000"]);
    const back: (string | undefined)[] = [];
    for (let i = 0; i < 6; i++) {
      jumpSection(col(), -1);
      back.push(at());
    }
    expect(back).toEqual(["1500", "910", "400", "120", "60", "60"]);
  });

  it("starts from what is on screen when nothing has focus", () => {
    scrollY = 1000;
    expect(jumpSection(col(), 1)).toBe(true);
    expect(at()).toBe("1500");
    (document.activeElement as HTMLElement).blur();
    scrollY = 1000;
    jumpSection(col(), -1);
    expect(at()).toBe("910");
  });

  it("starts from what is on screen after the reader scrolled away from the stop that has focus", () => {
    document.querySelector<HTMLElement>("h1")?.focus();
    scrollY = 1450;
    jumpSection(col(), 1);
    expect(at()).toBe("2000");
  });

  it("says no when the artifact has no stops", () => {
    document.body.innerHTML = `<div id="col"><p>Text</p></div>`;
    expect(jumpSection(col(), 1)).toBe(false);
    expect(jumpSection(null, 1)).toBe(false);
    expect(scrollTo).not.toHaveBeenCalled();
  });
});
