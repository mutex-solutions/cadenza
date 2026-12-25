import { describe, expect, it } from "vitest";
import { safeHtml } from "./Html.tsx";
import { inlineNames, placeInlineFiles } from "./inlineFiles.ts";

describe("canvas files in the text", () => {
  it("shows a named image in place and turns another file into a download link", async () => {
    const html = '<p><img src="promo-after.png" alt="x"></p><p><img src="copy-deck.pdf" alt="y"></p><p><img src="https://e.com/a.png"></p>';
    expect([...inlineNames(html)]).toEqual(["promo-after.png", "copy-deck.pdf"]);
    expect([...inlineNames('<img src="cadenza-file:abc">')]).toEqual(["cadenza-file:abc"]);
    const root = document.createElement("div");
    root.innerHTML = safeHtml(html + '<p><img src="cadenza-file:a" alt="z"></p>');
    await placeInlineFiles(
      root,
      [
        { sha256: "a", name: "promo-after.png", type: "image/png", size: 1 },
        { sha256: "b", name: "copy-deck.pdf", type: "application/pdf", size: 1 },
      ],
      async (sha) => `/blob/${sha}`,
    );
    expect([...root.querySelectorAll("img.cz-inline-img")].map((i) => i.getAttribute("src"))).toEqual(["/blob/a", "/blob/a"]);
    expect(root.querySelector("a.cz-inline-file")?.getAttribute("href")).toBe("/blob/b");
  });

  it("plays a named video in place, with its download link after it", async () => {
    const root = document.createElement("div");
    root.innerHTML = safeHtml('<p><img src="cadenza-file:c" alt="demo"></p>');
    await placeInlineFiles(root, [{ sha256: "c", name: "demo.mp4", type: "video/mp4", size: 1 }], async (sha) => `/blob/${sha}`);
    const video = root.querySelector("video[controls]")!;
    expect(video.getAttribute("src")).toBe("/blob/c");
    expect(video.nextElementSibling?.matches('a[download="demo.mp4"][href="/blob/c"]')).toBe(true);
  });
});
