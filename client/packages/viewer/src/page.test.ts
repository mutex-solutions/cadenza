import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderPost } from "./core.ts";
import { bootPage } from "./page.ts";

function page(post: unknown): void {
  document.body.innerHTML =
    `<div id="cz-view" data-base="/p/abc" hidden></div>` +
    `<script type="application/json" id="cz-post">${JSON.stringify(post)}</script>` +
    `<div id="cz-fallback"><p>fallback</p></div>`;
}

const metrics = {
  index: 0,
  template: "data-report",
  data: {
    template: "data-report",
    slots: [{ name: "numbers", block: "metrics", label: "Numbers", value: [{ label: "Signups", value: 1234, unit: "users" }] }],
  },
};

describe("bootPage", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
  });

  it("draws the page's attachments with the viewer and drops the fallback", () => {
    page([metrics]);
    expect(bootPage(document, renderPost)).toBe(true);
    const box = document.getElementById("cz-view")!;
    expect(box.hidden).toBe(false);
    expect(box.querySelector(".cz-metrics")?.textContent).toContain("1,234 users");
    expect(document.getElementById("cz-fallback")).toBeNull();
  });

  it("resolves files under the page's own path", async () => {
    page([{ index: 0, file: { sha256: "ab/c", name: "a.png", type: "image/png", size: 1 } }]);
    const spy = vi.fn(renderPost);
    bootPage(document, spy);
    const opts = spy.mock.calls[0]![2];
    await expect(opts.resolveFile("ab/c")).resolves.toBe("/p/abc/files/ab%2Fc");
  });

  it("keeps the fallback when the data can't be drawn", () => {
    page([metrics]);
    document.getElementById("cz-post")!.textContent = "{not json";
    expect(bootPage(document, renderPost)).toBe(false);
    expect(document.getElementById("cz-fallback")).not.toBeNull();
    expect(document.getElementById("cz-view")!.hidden).toBe(true);
  });

  it("does nothing on a page without a post", () => {
    document.body.innerHTML = "<p>Sign in</p>";
    expect(bootPage(document, renderPost)).toBe(false);
  });
});
