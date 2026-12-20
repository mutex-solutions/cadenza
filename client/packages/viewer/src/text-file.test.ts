import { beforeEach, describe, expect, it } from "vitest";
import { renderAttachment, renderPost } from "./core.ts";
import { isTextName } from "./text-file.ts";
import { ref } from "./test/fixtures.ts";
import { flush, installIO, options } from "./test/setup.ts";

beforeEach(() => installIO(true));

describe("plain text files (phone QA F7)", () => {
  it("knows text files by name", () => {
    expect(["notes.txt", "README.md", "run.LOG", "a.markdown"].map(isTextName)).toEqual([true, true, true, true]);
    expect(["a.csv", "a.bin", "txt"].map(isTextName)).toEqual([false, false, false]);
  });

  it("shows a .txt or .md upload's text above its card, as text", async () => {
    const o = options({ fetchText: async () => "# Notes\n<b>not bold</b>" });
    const el = renderAttachment({ index: 0, file: ref("./notes.md", "application/octet-stream") }, o);
    document.body.append(el);
    await flush();
    await flush();
    expect(el.querySelector(".cz-text-file pre")?.textContent).toBe("# Notes\n<b>not bold</b>");
    expect(el.querySelector("pre b")).toBeNull();
    expect(el.querySelector(".cz-file button")?.textContent).toBe("Download");
  });
});

describe("photos uploaded as JPEG or PNG (phone QA F6, F8)", () => {
  it("draws them as images, not as a file card", async () => {
    for (const type of ["image/jpeg", "image/png"]) {
      const el = renderAttachment({ index: 0, file: { ...ref("./IMG_0003.jpeg", type), preview_sha256: undefined } }, options());
      document.body.append(el);
      await flush();
      expect(el.querySelector(".cz-image img")).not.toBeNull();
      expect(el.querySelector(".cz-file")).toBeNull();
    }
  });
});

describe("a post with no attachments (phone QA F8)", () => {
  it("has no pager counting 1 / 0", () => {
    const el = document.createElement("div");
    renderPost(el, [], options());
    expect(el.querySelector(".cz-counter")?.textContent).toBe("");
    expect(el.querySelector(".cz-post")?.getAttribute("data-count")).toBe("0");
  });
});
