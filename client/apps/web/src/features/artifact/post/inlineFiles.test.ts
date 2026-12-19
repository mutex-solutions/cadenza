import { describe, expect, it } from "vitest";
import { inlineNames, placeInlineFiles } from "./inlineFiles.ts";

describe("canvas files in the text", () => {
  it("shows a named image in place and turns another file into a download link", async () => {
    const html = '<p><img src="promo-after.png" alt="x"></p><p><img src="copy-deck.pdf" alt="y"></p><p><img src="https://e.com/a.png"></p>';
    expect([...inlineNames(html)]).toEqual(["promo-after.png", "copy-deck.pdf"]);
    const root = document.createElement("div");
    root.innerHTML = html;
    await placeInlineFiles(
      root,
      [
        { sha256: "a", name: "promo-after.png", type: "image/png", size: 1 },
        { sha256: "b", name: "copy-deck.pdf", type: "application/pdf", size: 1 },
      ],
      async (sha) => `/blob/${sha}`,
    );
    expect(root.querySelector("img")?.getAttribute("src")).toBe("/blob/a");
    expect(root.querySelector("a.cz-inline-file")?.getAttribute("href")).toBe("/blob/b");
  });
});
