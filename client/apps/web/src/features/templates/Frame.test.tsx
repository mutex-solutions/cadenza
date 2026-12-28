// A card uses the same closed page as the larger preview.
import { render } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { CardFrame } from "./Frame.tsx";

it("keeps a card's template without connection hints", () => {
  const html = '<template><link rel="dns-prefetch">Notes</template>';
  const { container } = render(<CardFrame html={html} title="Notes" />);
  const page = container.querySelector("iframe")?.srcdoc;
  expect(page).toContain("Notes");
  expect(page).not.toContain("dns-prefetch");
});

it("says so in the card of a template that reads differently each time", () => {
  const read = DOMParser.prototype.parseFromString;
  const parser = vi.spyOn(DOMParser.prototype, "parseFromString").mockImplementation(function (this: DOMParser, html, type) {
    const doc = read.call(this, html, type);
    doc.body.append(doc.createElement("noscript"));
    return doc;
  });
  try {
    const { container } = render(<CardFrame html="<p>Notes</p>" title="Notes" />);
    const page = container.querySelector("iframe")?.srcdoc;
    expect(page).toMatch(/^<!doctype html><meta http-equiv="Content-Security-Policy"/);
    expect(page).toMatch(/<p>Can't load this page.<\/p>$/);
  } finally {
    parser.mockRestore();
  }
});
