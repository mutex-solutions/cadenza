import { describe, expect, it, vi } from "vitest";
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

  it("takes a name with a stray % as it is written", async () => {
    const html = '<p><img src="%FF" alt=""><img src="100%.png" alt=""><img src="a%20b.png" alt=""></p>';
    expect([...inlineNames(html)]).toEqual(["%FF", "100%.png", "a b.png"]);
    const root = document.createElement("div");
    root.innerHTML = safeHtml(html);
    await placeInlineFiles(root, [{ sha256: "a", name: "100%.png", type: "image/png", size: 1 }], async (sha) => `/blob/${sha}`);
    expect([...root.querySelectorAll("img.cz-inline-img")].map((i) => i.getAttribute("src"))).toEqual(["/blob/a"]);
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

describe("a press on a picture of the text", () => {
  it("opens it among the others, and a picture in a link stays the link's", async () => {
    const files = ["a", "b", "c"].map((n) => ({ sha256: n, name: `${n}.png`, type: "image/png", size: 1 }));
    const root = document.createElement("div");
    root.innerHTML = safeHtml(
      '<p><img src="cadenza-file:a" alt="First"></p><p><a href="#b"><img src="cadenza-file:b" alt="Linked"></a></p><p><img src="cadenza-file:c" alt=""></p>',
    );
    const open = vi.fn();
    await placeInlineFiles(root, files, async (sha) => `/blob/${sha}`, open);
    const buttons = [...root.querySelectorAll<HTMLElement>("[role=button]")];
    expect(buttons.map((b) => b.getAttribute("aria-label"))).toEqual(["Open picture: First", "Open picture: c.png"]);
    root.querySelector<HTMLElement>("a img")!.click();
    expect(open).not.toHaveBeenCalled();
    buttons[1]!.click();
    expect(open).toHaveBeenCalledWith(
      [
        { file: files[0], el: buttons[0], caption: "First" },
        { file: files[2], el: buttons[1], caption: "" },
      ],
      1,
    );
  });
});

describe("a press on a video of the text", () => {
  const files = [
    { sha256: "a", name: "a.png", type: "image/png", size: 1 },
    { sha256: "v", name: "demo.mp4", type: "video/mp4", size: 1 },
  ];
  const text = async (html: string, open: Parameters<typeof placeInlineFiles>[3]) => {
    const root = document.createElement("div");
    root.innerHTML = safeHtml(html);
    await placeInlineFiles(root, files, async (sha) => `/blob/${sha}`, open);
    return root;
  };

  it("opens it among the pictures, in the text's order, and gives the player back where that can't be", async () => {
    const open = vi.fn();
    const root = await text('<p><img src="cadenza-file:v" alt="Demo"></p><p><img src="cadenza-file:a" alt="First"></p>', open);
    const video = root.querySelector("video")!;
    expect(video.controls).toBe(false);
    root.querySelector<HTMLElement>("[aria-label='Play video: demo.mp4']")!.click();
    const [all, at, without] = open.mock.calls[0]!;
    expect([all.map((p: { file: { name: string } }) => p.file.name), at]).toEqual([["demo.mp4", "a.png"], 0]);
    expect(all[0].el.contains(video)).toBe(true);
    const play = vi.spyOn(video, "play").mockResolvedValue(undefined);
    without();
    expect([video.controls, play.mock.calls.length, root.querySelector("button")]).toEqual([true, 1, null]);
    expect(root.querySelector("a[download='demo.mp4']")).toBeTruthy();
  });

  it("leaves one inside a link its player", async () => {
    const root = await text('<p><a href="#x"><img src="cadenza-file:v" alt="Demo"></a></p>', vi.fn());
    expect(root.querySelector("video")!.controls).toBe(true);
    expect(root.querySelector("button")).toBeNull();
  });
});

describe("the place of a picture in the text", () => {
  const file = { sha256: "a", name: "a.png", type: "image/png", size: 1, width: 300, height: 200 };
  const place = (resolve: () => Promise<string>) => {
    const root = document.createElement("div");
    root.innerHTML = safeHtml('<p><img src="cadenza-file:a" alt="z"></p>');
    return { img: root.querySelector("img")!, done: placeInlineFiles(root, [file], resolve) };
  };

  it("is kept before its link comes", () => {
    const { img } = place(() => new Promise(() => undefined));
    expect([img.getAttribute("width"), img.getAttribute("height"), img.className]).toEqual(["300", "200", "cz-inline-img"]);
    // Safari goes by the shape alone while a picture with words has no address.
    expect(img.style.aspectRatio).toBe("300 / 200");
  });

  it("is the picture's own once it is there, whatever the post said", async () => {
    const { img, done } = place(async () => "/blob/a");
    await done;
    expect(img.getAttribute("width")).toBe("300");
    img.dispatchEvent(new Event("load"));
    expect(img.hasAttribute("width") || img.hasAttribute("height")).toBe(false);
    expect(img.style.aspectRatio).toBe("");
  });

  it("keeps a drawing's room even when its picture can't be drawn", async () => {
    const root = document.createElement("div");
    root.innerHTML = safeHtml('<p><img src="cadenza-file:a" alt="z"></p>');
    const img = root.querySelector("img")!;
    await placeInlineFiles(root, [{ ...file, drawn: true }], () => Promise.reject(new Error("down")));
    expect(img.style.aspectRatio).toBe("300 / 200");
  });

  it("is given back when there is no link", async () => {
    const { img, done } = place(() => Promise.reject(new Error("down")));
    await done;
    expect(img.hasAttribute("width") || img.hasAttribute("height")).toBe(false);
  });
});
