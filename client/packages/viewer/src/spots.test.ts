import { describe, expect, it, vi } from "vitest";
import { MarkerLayer, spotFor } from "./spots.ts";

function section(html: string, index = 0): HTMLElement {
  const s = document.createElement("section");
  s.className = "cz-attachment";
  s.dataset.index = String(index);
  s.innerHTML = html;
  document.body.replaceChildren(s);
  return s;
}

describe("spotFor", () => {
  it("is null outside an attachment", () => {
    const outside = document.createElement("div");
    expect(spotFor(document, outside, 0, 0, { x: 0, y: 0 })).toBeNull();
  });

  it("quotes the text of a part without a heading, not the pin that sits on it", () => {
    const s = section(
      `<div class="cz-slot" data-slot="intro"><button class="cz-marker">1</button><div class="cz-md"><p>Hello there</p></div></div>`,
    );
    expect(spotFor(document, s.querySelector("p") as Element, 0, 0, { x: 0, y: 0 })).toEqual({
      attachment: 0,
      block: "intro",
      quote: "Hello there",
    });
  });

  it("quotes what a chart shows, not the table for who hears it", () => {
    const s = section(
      `<div class="cz-slot" data-slot="sales"><h3>Sales</h3><div class="cz-chart"><div class="cz-chart-words"><table><td>DE</td></table></div><p>Drawn</p></div></div>`,
    );
    expect(spotFor(document, s.querySelector("p") as Element, 0, 0, { x: 0, y: 0 })?.quote).toBe("Drawn");
  });

  it("points at a code line with its text", () => {
    const s = section(
      `<div class="cz-slot" data-slot="diff"><div class="cz-line" data-line="7" data-side="old"><span class="cz-line-text">x = 1</span></div></div>`,
    );
    const target = s.querySelector(".cz-line-text");
    expect(target).not.toBeNull();
    expect(spotFor(document, target as Element, 0, 0, { x: 0, y: 0 })).toEqual({
      attachment: 0,
      block: "diff",
      line: 7,
      side: "old",
      quote: "x = 1",
    });
  });

  it("ends a long quote after a whole character", () => {
    const flags = "🇻🇳".repeat(600);
    const s = section(
      `<div class="cz-slot" data-slot="a"><p>a${flags}</p><div class="cz-line" data-line="1"><i class="cz-line-text">a${flags}</i></div></div>`,
    );
    for (const at of ["p", "i"]) {
      const { quote = "" } = spotFor(document, s.querySelector(at) as Element, 0, 0, { x: 0, y: 0 }) ?? {};
      expect(quote.length, at).toBeGreaterThan(100);
      expect(quote.slice(1).replaceAll("🇻🇳", ""), at).toBe("");
    }
  });

  it("quotes a block's first text when nothing more specific is picked", () => {
    const s = section(`<div class="cz-slot" data-slot="notes"><h3>Notes</h3><p>  Some   words </p></div>`, 2);
    expect(spotFor(document, s.querySelector("p") as Element, 0, 0, { x: 0, y: 0 })).toEqual({
      attachment: 2,
      block: "notes",
      quote: "Some words",
    });
  });
});

describe("MarkerLayer", () => {
  it("draws no pin at the first part for a comment on the version as a whole", () => {
    const s = section(`<div class="cz-slot" data-slot="notes"><h3>Notes</h3></div>`);
    new MarkerLayer(document, document.body, [s], vi.fn()).set([{ id: "a", label: "1", spot: { attachment: 0 } }]);
    expect(s.querySelector(".cz-marker")).toBeNull();
  });

  it("puts a marker on the block label, or on a file, and reports clicks", () => {
    const s = section(`<div class="cz-slot" data-slot="notes"><h3>Notes</h3></div>`);
    const file = section(`<div class="cz-file"></div>`);
    file.dataset.index = "1";
    const root = document.body;
    root.append(s);
    const onClick = vi.fn();
    const layer = new MarkerLayer(document, root, [s, file], onClick);
    layer.set([
      { id: "a", label: "1", spot: { attachment: 0, block: "notes" } },
      { id: "b", label: "2", spot: { attachment: 1 } },
      { id: "c", label: "3", spot: { attachment: 9 } },
    ]);
    const label = s.querySelector("h3 .cz-marker");
    expect(label?.textContent).toBe("1");
    expect(file.firstElementChild?.getAttribute("data-marker")).toBe("b");
    expect(root.querySelectorAll(".cz-marker")).toHaveLength(2);
    (label as HTMLElement).click();
    expect(onClick).toHaveBeenCalledWith("a");

    layer.set([]);
    expect(root.querySelectorAll(".cz-marker")).toHaveLength(0);
  });

  it("keeps a pin or area that says it lies beyond the picture at the picture's edge", () => {
    const s = section(`<div class="cz-slot" data-slot="shot"><div class="cz-pick-area cz-image"><img></div></div>`);
    const at = { attachment: 0, block: "shot" };
    new MarkerLayer(document, document.body, [s], undefined).set([
      { id: "a", label: "1", spot: { ...at, x: 1.855, y: -0.2 } },
      { id: "b", label: "2", spot: { ...at, x: 0.75, y: 0.5, w: 0.5, h: 0.25 } },
    ]);
    const style = (sel: string) => s.querySelector<HTMLElement>(sel)!.style;
    expect([style('[data-marker="a"]').left, style('[data-marker="a"]').top]).toEqual(["100%", "0%"]);
    const { left, top, width, height } = style(".cz-pin-rect");
    expect([left, top, width, height]).toEqual(["75%", "50%", "25%", "25%"]);
  });
});

it("matches a stored part name literally without putting it into a selector", () => {
  const s = section('<div class="cz-slot"><h3>Notes</h3></div>');
  const block = "Notes\ncontinued";
  s.firstElementChild!.setAttribute("data-slot", block);
  const queries = vi.spyOn(s, "querySelector");
  new MarkerLayer(document, s, [s], undefined).set([{ id: "a", label: "1", spot: { attachment: 0, block } }]);
  expect(queries.mock.calls.flat()).not.toContainEqual(expect.stringContaining(block));
  expect(s.querySelector(".cz-marker")).not.toBeNull();
});

it("looks for a pin's line by its number, whatever was stored as the line", () => {
  const s = section('<div class="cz-line" data-line="7"><span class="cz-line-text">x = 1</span></div>');
  const line = '7"], *\n' as unknown as number;
  const queries = vi.spyOn(s, "querySelector");
  new MarkerLayer(document, s, [s], undefined).set([{ id: "a", label: "1", spot: { attachment: 0, line } }]);
  expect(queries.mock.calls.flat()).not.toContainEqual(expect.stringContaining("*"));
  expect(s.querySelector(".cz-line .cz-marker")).toBeNull();
  expect(s.querySelector(".cz-marker")).not.toBeNull();
});
