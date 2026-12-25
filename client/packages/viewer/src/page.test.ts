import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderPost } from "./core.ts";
import { RECENT_KEY, parseRecent } from "@cadenza/app-state";
import { bootPage, rememberPage, watchPage } from "./page.ts";
import { setLazyLoaders } from "./lazy.ts";
import { openPages } from "./lazy/pages.ts";
import { pagedView } from "./test/fixtures.ts";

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

  it("shows a copy with pages as pages, on the page its address names", async () => {
    setLazyLoaders({ chart: () => Promise.reject(), diagram: () => Promise.reject(), pages: async () => ({ openPages }) });
    history.replaceState(null, "", "/p/abc#plan");
    page([{ index: 0, template: "@pages", data: pagedView }]);
    expect(bootPage(document, renderPost)).toBe(true);
    await new Promise((r) => setTimeout(r, 0));
    const open = () => [...document.querySelectorAll<HTMLElement>(".cz-page")].filter((p) => !p.hidden).map((p) => p.dataset.page);
    expect(open()).toEqual(["plan"]);
    document.querySelector<HTMLElement>('.cz-attachment button[aria-label="Next page"]')!.click();
    expect(location.hash).toBe("#sharing");
    history.replaceState(null, "", "/");
  });

  it("says when the page an address names is not in the copy", async () => {
    setLazyLoaders({ chart: () => Promise.reject(), diagram: () => Promise.reject(), pages: async () => ({ openPages }) });
    history.replaceState(null, "", "/p/abc#gone");
    page([{ index: 0, template: "@pages", data: pagedView }]);
    bootPage(document, renderPost);
    await new Promise((r) => setTimeout(r, 0));
    expect(document.querySelector(".cz-page-note:not([hidden])")?.textContent).toBe("Page not in this copy.");
    history.replaceState(null, "", "/");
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

/** A fake event stream the test pushes changes into. */
function fakeStream() {
  const listeners: ((e: MessageEvent) => void)[] = [];
  const s = {
    url: "",
    closed: false,
    addEventListener: (_: string, l: (e: MessageEvent) => void) => listeners.push(l),
    close: () => {
      s.closed = true;
    },
    push: (data: unknown) => listeners.forEach((l) => l({ data: JSON.stringify(data) } as MessageEvent)),
  };
  return s;
}

describe("watchPage", () => {
  beforeEach(() => {
    document.body.innerHTML =
      `<main><h1>Plan</h1><div id="cz-view" data-base="/s/abc" data-copy="c_1"></div>` +
      `<div id="cz-fallback"><p>secret plan</p></div></main>`;
  });

  it("drops the copy when its sender takes it back", () => {
    const s = fakeStream();
    watchPage(
      document,
      (url) => {
        s.url = url;
        return s;
      },
      vi.fn(),
    );
    expect(s.url).toBe("/api/v1/events/stream");
    s.push({ kind: "copy.taken_back", ref: "c_other" });
    s.push({ kind: "copy.shared", ref: "c_1" });
    expect(document.body.textContent).toContain("secret plan");
    s.push({ kind: "copy.taken_back", ref: "c_1" });
    expect(document.body.textContent).not.toContain("secret plan");
    expect(document.querySelector("h1")?.textContent).toBe("This was taken back");
    expect(s.closed).toBe(true);
  });

  it("drops the copy and loads the page again when an admin takes it down", () => {
    const s = fakeStream();
    const reload = vi.fn();
    watchPage(document, () => s, reload);
    s.push({ kind: "shared.changed", ref: "c_other" });
    expect(reload).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain("secret plan");
    s.push({ kind: "shared.changed", ref: "c_1" });
    expect(document.body.textContent).not.toContain("secret plan");
    expect(document.body.textContent).not.toContain("took it back");
    expect(reload).toHaveBeenCalledTimes(1);
    expect(s.closed).toBe(true);
  });

  it("follows nothing on a public page", () => {
    document.getElementById("cz-view")!.removeAttribute("data-copy");
    const open = vi.fn();
    expect(watchPage(document, open, vi.fn())).toBeNull();
    expect(open).not.toHaveBeenCalled();
  });
});

describe("rememberPage", () => {
  const store = () => {
    const m = new Map<string, string>();
    return { m, getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
  };
  it("keeps a public or shared page in Recently viewed, newest first", () => {
    document.body.innerHTML = "<main><header><h1> Release notes </h1></header></main>";
    const s = store();
    rememberPage(document, "https://c.example.com/s/xyz", s, 1);
    rememberPage(document, "https://c.example.com/p/abc?x=1", s, 2);
    expect(parseRecent(s.m.get(RECENT_KEY) ?? null)).toEqual([
      { url: "https://c.example.com/p/abc", kind: "public", title: "Release notes", where: "c.example.com", openedAt: 2 },
      { url: "https://c.example.com/s/xyz", kind: "shared", title: "Release notes", where: "c.example.com", openedAt: 1 },
    ]);
  });
  it("keeps nothing for other pages or when storage refuses", () => {
    const s = store();
    rememberPage(document, "https://c.example.com/invites/abc", s);
    expect(s.m.size).toBe(0);
    const full = {
      getItem: () => null,
      setItem: () => {
        throw new Error("full");
      },
    };
    expect(() => rememberPage(document, "https://c.example.com/p/abc", full)).not.toThrow();
  });
});
