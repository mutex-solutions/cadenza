// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { buildHostHtml } from "./hostHtml";

/** Whether the page says that something at a point goes sideways, with the element under the finger as given. */
function sideways(html: string, wide: string[] = []): boolean {
  const page = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  const script = [...page.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = `<main id="posts">${html}</main>`;
  for (const sel of wide) {
    const el = document.querySelector(sel)!;
    Object.defineProperty(el, "scrollWidth", { value: 1200 });
    Object.defineProperty(el, "clientWidth", { value: 360 });
  }
  document.elementFromPoint = vi.fn(() => document.querySelector("#finger"));
  new Function(script)();
  const cz = (window as unknown as { __cz: { sideways(x: number, y: number): boolean } }).__cz;
  return cz.sideways(200, 900);
}

describe("what is under a finger that comes down", () => {
  it("goes sideways inside a row of pictures, a wide table or code that has more to show", () => {
    expect(sideways('<div id="row" style="overflow-x:auto"><figure><img id="finger"></figure></div>', ["#row"])).toBe(true);
    expect(sideways('<div id="row" style="overflow-x:scroll"><table><tr><td id="finger">1</td></tr></table></div>', ["#row"])).toBe(true);
  });

  it("does not when everything already shows, or when what is cut off can't be scrolled", () => {
    expect(sideways('<div id="row" style="overflow-x:auto"><img id="finger"></div>')).toBe(false);
    expect(sideways('<div id="row" style="overflow-x:hidden"><img id="finger"></div>', ["#row"])).toBe(false);
    expect(sideways('<p id="finger">Text</p>')).toBe(false);
  });

  it("may on a sent web page, a video and the before and after slider, which use a finger themselves", () => {
    expect(sideways('<iframe id="finger"></iframe>')).toBe(true);
    expect(sideways('<video id="finger"></video>')).toBe(true);
    expect(sideways('<input id="finger" type="range">')).toBe(true);
    expect(sideways('<input id="finger" type="checkbox">')).toBe(false);
  });

  it("does on an opened picture, where a swipe goes to the next one", () => {
    expect(sideways('<div class="cz-over"><div><img id="finger"></div></div>')).toBe(true);
  });

  it("is looked for where the finger is on a page zoomed in", () => {
    vi.stubGlobal("visualViewport", { scale: 2, offsetLeft: 50, offsetTop: 100 });
    sideways('<p id="finger">Text</p>');
    expect(document.elementFromPoint).toHaveBeenCalledWith(150, 550);
    vi.unstubAllGlobals();
  });
});
